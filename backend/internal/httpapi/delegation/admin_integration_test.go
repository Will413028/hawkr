//go:build integration

package delegation

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/delegation/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/delegation/v1alpha1/delegationv1alpha1connect"
	dpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/delegation/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

const testStore = int64(2685914682)

type liveSeller struct{}

func (liveSeller) Store(_ context.Context, id int64) (seller.Store, error) {
	var st seller.Store
	st.StoreID, st.AccountID, st.StoreName, st.Status, st.Sanctions = id, id+7, "Store", seller.Active, seller.NoSanctions()
	st.Conditions = seller.Conditions{
		Derived: true, Active: true, NotClosing: true, KYCApproved: true, TransfersActive: true,
		StoreName: true, Logo: true, Address: true,
	}
	return st, nil
}

type noSchedules struct{ moddelegation.SocialSchedules }

func (noSchedules) CancelScheduledBy(context.Context, social.ScheduleKind, []string, social.CancelReason) ([]uuid.UUID, error) {
	return nil, nil
}

func (noSchedules) CancelDelegatedSchedulesOfStore(context.Context, int64, social.CancelReason) ([]uuid.UUID, error) {
	return nil, nil
}

func (noSchedules) PendingSchedulerRefs(context.Context, social.ScheduleKind) ([]string, error) {
	return nil, nil
}

type env struct {
	d       *db.DB
	m       *moddelegation.Module
	h       *Admin
	audit   *adminaudit.Log
	adminID int64
	ctx     context.Context
	now     time.Time
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{now: time.Date(2026, 12, 13, 3, 0, 0, 0, time.UTC)}
	d := pg.NewDB(t, testdb.Migrations(
		migrate.Module{Name: "identity", Dir: identity.Migrations()},
		migrate.Module{Name: "adminaudit", Dir: adminaudit.Migrations()},
		migrate.Module{Name: idempotency.Schema, Dir: idempotency.Migrations()},
		migrate.Module{Name: "delegation", Dir: moddelegation.Migrations()},
	))
	e.d = d
	now := func() time.Time { return e.now }
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	id := identity.New(identity.Deps{DB: d, Events: events.NewBus(), Now: now, Logger: log})
	ports := moddelegation.PortsOf(moddelegation.Deps{DB: d, Events: events.NewBus(), Identity: id, NewID: uuid.NewV7, Now: now, Logger: log})
	ports.Seller, ports.Social = liveSeller{}, noSchedules{}
	e.m = moddelegation.NewWithPorts(ports)
	e.h = NewAdmin(e.m, d, idempotency.NewStore(idempotency.Deps{DB: d, Now: now}))
	e.audit = adminaudit.New(d, now)
	ctx := context.Background()
	err := d.Pool().QueryRow(ctx, `INSERT INTO identity.admins (access_subject, email) VALUES ($1, $2) RETURNING id`, uuid.NewV7().String(), "ops@hawkr.example").Scan(&e.adminID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := id.GrantAdminRole(ctx, identity.AdminRoleChangeInput{AdminID: e.adminID, Role: adminperm.RoleOwner, Reason: "test admin", Source: identity.AdminRoleSourceCLI}); err != nil {
		t.Fatal(err)
	}
	e.ctx = rpc.WithPrincipal(ctx, identity.Principal{Kind: identity.PrincipalAdmin, ID: e.adminID})
	return e
}

func req[T any](m *T) *connect.Request[T] {
	r := connect.NewRequest(m)
	r.Header().Set("User-Agent", "integration-test")
	return r
}

func (e *env) grant(t *testing.T, store int64, caps ...dpb.Capability) *adminpb.Authorization {
	t.Helper()
	res, err := e.h.GrantAuthorization(e.ctx, req(&adminpb.GrantAuthorizationRequest{
		RequestId: uuid.New().String(), StoreId: rpc.FormatID(store),
		Source: adminpb.AuthorizationSource_AUTHORIZATION_SOURCE_CONTRACT, SourceReference: "CT-1", Capabilities: caps, OperationReason: "signed",
	}))
	if err != nil {
		t.Fatal(err)
	}
	return res.Msg.GetAuthorization()
}

func (e *env) start(t *testing.T, store int64, caps ...dpb.Capability) *adminpb.Session {
	t.Helper()
	return e.startWith(t, uuid.New().String(), store, caps...).GetSession()
}

func (e *env) startWith(t *testing.T, requestID string, store int64, caps ...dpb.Capability) *adminpb.StartDelegationResponse {
	t.Helper()
	res, err := e.h.StartDelegation(e.ctx, req(&adminpb.StartDelegationRequest{
		RequestId: requestID, StoreId: rpc.FormatID(store), Reason: dpb.DelegationReason_DELEGATION_REASON_SELLER_REQUEST,
		CaseReference: "HK-1", Capabilities: caps,
	}))
	if err != nil {
		t.Fatal(err)
	}
	return res.Msg
}

func (e *env) auditRow(t *testing.T, sessionID uuid.UUID, action moddelegation.AuditAction, capability moddelegation.Capability, resource moddelegation.AuditResourceType) {
	t.Helper()
	if _, err := e.d.Pool().Exec(e.ctx, `INSERT INTO delegation.admin_operation_audit_logs
		(id, session_id, actor_admin_id, actor_display_name, target_store_id, target_seller_account_id, target_store_name,
		 origin, capability, action, resource_type, resource_id, resource_name, result, request_id, correlation_id, risk_level, created_at)
		SELECT $1, id, actor_admin_id, actor_display_name, target_store_id, target_seller_account_id, target_store_name,
		 'INTERACTIVE', $3, $4, $5, '1', 'x', 'SUCCEEDED', $6, 'c', $7, $8::timestamptz
		FROM delegation.delegated_operation_sessions WHERE id = $2`,
		uuid.NewV7(), sessionID, string(capability), string(action), string(resource), uuid.NewV7().String(), string(action.RiskLevel()), e.now); err != nil {
		t.Fatal(err)
	}
	e.now = e.now.Add(time.Second)
}

func TestGrantingProductsDeleteRoundTripsThroughTheContract(t *testing.T) {
	e := newEnv(t)
	a := e.grant(t, testStore, dpb.Capability_CAPABILITY_PRODUCTS_DELETE)
	if len(a.GetCapabilities()) != 1 || a.GetCapabilities()[0] != dpb.Capability_CAPABILITY_PRODUCTS_DELETE || !a.GetEffective() {
		t.Fatalf("authorization = %+v", a)
	}
	got, err := e.h.GetAuthorization(e.ctx, req(&adminpb.GetAuthorizationRequest{StoreId: rpc.FormatID(testStore)}))
	if err != nil || got.Msg.GetAuthorization().GetCapabilities()[0] != dpb.Capability_CAPABILITY_PRODUCTS_DELETE {
		t.Fatalf("get = %+v, %v", got, err)
	}
	var stored []string
	if err := e.d.Pool().QueryRow(e.ctx, `SELECT granted_capabilities FROM delegation.seller_delegation_authorizations WHERE target_store_id = $1`, testStore).Scan(&stored); err != nil || len(stored) != 1 || stored[0] != "PRODUCTS_DELETE" {
		t.Fatalf("stored = %v, %v", stored, err)
	}
	recs, err := e.audit.List(e.ctx, adminaudit.Filter{Action: delegationv1alpha1connect.DelegationAdminServiceGrantAuthorizationProcedure})
	if err != nil || len(recs) != 1 || recs[0].AdminID != e.adminID || recs[0].TargetType != "store" || recs[0].TargetID != rpc.FormatID(testStore) {
		t.Fatalf("admin audit = %+v, %v", recs, err)
	}
	s := e.start(t, testStore, dpb.Capability_CAPABILITY_PRODUCTS_DELETE)
	if s.GetCapabilities()[0] != dpb.Capability_CAPABILITY_PRODUCTS_DELETE || s.GetStatus() != dpb.DelegationStatus_DELEGATION_STATUS_ACTIVE {
		t.Fatalf("session = %+v", s)
	}
	caps, err := e.h.ListCapabilities(e.ctx, req(&adminpb.ListCapabilitiesRequest{}))
	if err != nil || len(caps.Msg.GetCapabilities()) != len(moddelegation.Capabilities()) {
		t.Fatalf("capabilities = %+v, %v", caps, err)
	}
	for _, c := range caps.Msg.GetCapabilities() {
		if c.GetCapability() == dpb.Capability_CAPABILITY_PRODUCTS_DELETE && c.GetRiskLevel() != dpb.RiskLevel_RISK_LEVEL_HIGH {
			t.Errorf("products.delete risk = %v", c.GetRiskLevel())
		}
	}
}

func TestListAuditLogsFiltersByActionAndPages(t *testing.T) {
	e := newEnv(t)
	e.grant(t, testStore, dpb.Capability_CAPABILITY_PRODUCTS_READ, dpb.Capability_CAPABILITY_PRODUCTS_WRITE, dpb.Capability_CAPABILITY_PRODUCTS_PUBLISH)
	s := e.start(t, testStore, dpb.Capability_CAPABILITY_PRODUCTS_READ, dpb.Capability_CAPABILITY_PRODUCTS_WRITE, dpb.Capability_CAPABILITY_PRODUCTS_PUBLISH)
	sid := s.GetId()
	id := uuid.MustParse(sid)
	e.auditRow(t, id, moddelegation.AuditProductUpdate, moddelegation.CapabilityProductsWrite, moddelegation.ResourceProduct)
	e.auditRow(t, id, moddelegation.AuditProductPublish, moddelegation.CapabilityProductsPublish, moddelegation.ResourceProduct)
	e.auditRow(t, id, moddelegation.AuditProductUpdate, moddelegation.CapabilityProductsWrite, moddelegation.ResourceProduct)

	all, err := e.h.ListAuditLogs(e.ctx, req(&adminpb.ListAuditLogsRequest{SessionId: sid}))
	if err != nil || all.Msg.GetTotalSize() != 3 || len(all.Msg.GetAuditLogs()) != 3 {
		t.Fatalf("all = %+v, %v", all, err)
	}
	only, err := e.h.ListAuditLogs(e.ctx, req(&adminpb.ListAuditLogsRequest{SessionId: sid, Action: dpb.AuditAction_AUDIT_ACTION_PRODUCT_PUBLISH}))
	if err != nil || only.Msg.GetTotalSize() != 1 || len(only.Msg.GetAuditLogs()) != 1 || only.Msg.GetAuditLogs()[0].GetAction() != dpb.AuditAction_AUDIT_ACTION_PRODUCT_PUBLISH {
		t.Fatalf("only publish = %+v, %v", only, err)
	}
	none, err := e.h.ListAuditLogs(e.ctx, req(&adminpb.ListAuditLogsRequest{SessionId: sid, Action: dpb.AuditAction_AUDIT_ACTION_PRODUCT_DELETE}))
	if err != nil || none.Msg.GetTotalSize() != 0 {
		t.Fatalf("only delete = %+v, %v", none, err)
	}

	first, err := e.h.ListAuditLogs(e.ctx, req(&adminpb.ListAuditLogsRequest{SessionId: sid, PageSize: 2}))
	if err != nil || len(first.Msg.GetAuditLogs()) != 2 || first.Msg.GetNextPageToken() == "" {
		t.Fatalf("first = %+v, %v", first, err)
	}
	second, err := e.h.ListAuditLogs(e.ctx, req(&adminpb.ListAuditLogsRequest{SessionId: sid, PageSize: 2, PageToken: first.Msg.GetNextPageToken()}))
	if err != nil || len(second.Msg.GetAuditLogs()) != 1 || second.Msg.GetNextPageToken() != "" {
		t.Fatalf("second = %+v, %v", second, err)
	}
	seen := map[string]bool{}
	for _, l := range append(first.Msg.GetAuditLogs(), second.Msg.GetAuditLogs()...) {
		if seen[l.GetId()] {
			t.Errorf("log %s appeared twice", l.GetId())
		}
		seen[l.GetId()] = true
	}
	if _, err := e.h.ListAuditLogs(e.ctx, req(&adminpb.ListAuditLogsRequest{SessionId: sid, PageSize: 2, PageToken: first.Msg.GetNextPageToken(), Action: dpb.AuditAction_AUDIT_ACTION_PRODUCT_UPDATE})); connect.CodeOf(rpc.ConnectError(e.ctx, err)) != connect.CodeInvalidArgument {
		t.Fatalf("a token reused with another filter: %v", err)
	}
}

func TestCheckStoredCodesAgainstTheRealConstraintsAndAfterTheyDrift(t *testing.T) {
	e := newEnv(t)
	if err := CheckStoredCodes(e.ctx, e.m); err != nil {
		t.Fatal(err)
	}
	var def string
	if err := e.d.Pool().QueryRow(e.ctx, `SELECT pg_get_constraintdef(c.oid) FROM pg_constraint c JOIN pg_namespace n ON n.oid = c.connamespace WHERE n.nspname = 'delegation' AND c.conname = 'admin_operation_audit_logs_action_check'`).Scan(&def); err != nil {
		t.Fatal(err)
	}
	drifted := strings.ReplaceAll(def, "'PRODUCT_DELETE'::text, ", "")
	if drifted == def {
		t.Fatalf("constraint definition has an unexpected shape: %s", def)
	}
	for _, q := range []string{
		`ALTER TABLE delegation.admin_operation_audit_logs DROP CONSTRAINT admin_operation_audit_logs_action_check`,
		`ALTER TABLE delegation.admin_operation_audit_logs ADD CONSTRAINT admin_operation_audit_logs_action_check ` + drifted,
	} {
		if _, err := e.d.Pool().Exec(e.ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	err := CheckStoredCodes(e.ctx, e.m)
	if err == nil || !strings.Contains(err.Error(), "admin_operation_audit_logs_action_check") || !strings.Contains(err.Error(), "PRODUCT_DELETE") {
		t.Fatalf("err = %v", err)
	}
}

func (e *env) otherAdmin(t *testing.T) context.Context {
	t.Helper()
	var id int64
	if err := e.d.Pool().QueryRow(context.Background(), `INSERT INTO identity.admins (access_subject, email) VALUES ($1, $2) RETURNING id`, uuid.NewV7().String(), "other@hawkr.example").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAdmin, ID: id})
}

func TestStartDelegationReplaysTheSessionByRequestIDAndCarriesNoSecret(t *testing.T) {
	e := newEnv(t)
	e.grant(t, testStore, dpb.Capability_CAPABILITY_PRODUCTS_READ)
	id := uuid.New().String()
	first := e.startWith(t, id, testStore, dpb.Capability_CAPABILITY_PRODUCTS_READ)
	second := e.startWith(t, id, testStore, dpb.Capability_CAPABILITY_PRODUCTS_READ)
	if second.GetSession().GetId() != first.GetSession().GetId() || first.GetSession().GetStatus() != dpb.DelegationStatus_DELEGATION_STATUS_ACTIVE {
		t.Fatalf("replay = %+v, first = %+v", second, first)
	}
	var sessions, audits int
	if err := e.d.Pool().QueryRow(e.ctx, `SELECT count(*) FROM delegation.delegated_operation_sessions`).Scan(&sessions); err != nil || sessions != 1 {
		t.Fatalf("sessions = %d, %v", sessions, err)
	}
	if err := e.d.Pool().QueryRow(e.ctx, `SELECT count(*) FROM adminaudit.records WHERE action = $1`, delegationv1alpha1connect.DelegationAdminServiceStartDelegationProcedure).Scan(&audits); err != nil || audits != 1 {
		t.Fatalf("admin audit rows = %d, %v", audits, err)
	}
	_, err := e.h.StartDelegation(e.ctx, req(&adminpb.StartDelegationRequest{
		RequestId: id, StoreId: rpc.FormatID(testStore), Reason: dpb.DelegationReason_DELEGATION_REASON_PLATFORM_MAINTENANCE,
		CaseReference: "HK-2", Capabilities: []dpb.Capability{dpb.Capability_CAPABILITY_PRODUCTS_READ},
	}))
	if connect.CodeOf(rpc.ConnectError(e.ctx, err)) != connect.CodeInvalidArgument {
		t.Fatalf("same request_id with other content: %v", err)
	}
}

func TestIdempotencyIsScopedToTheCallingAdmin(t *testing.T) {
	e := newEnv(t)
	e.grant(t, testStore, dpb.Capability_CAPABILITY_PRODUCTS_READ)
	other := e.otherAdmin(t)
	id := uuid.New().String()
	first := e.startWith(t, id, testStore, dpb.Capability_CAPABILITY_PRODUCTS_READ)
	_, err := e.h.StartDelegation(other, req(&adminpb.StartDelegationRequest{
		RequestId: id, StoreId: rpc.FormatID(testStore), Reason: dpb.DelegationReason_DELEGATION_REASON_SELLER_REQUEST,
		CaseReference: "HK-1", Capabilities: []dpb.Capability{dpb.Capability_CAPABILITY_PRODUCTS_READ},
	}))
	if err == nil {
		t.Fatal("the second admin must not receive the first admin's session from the idempotency cache")
	}
	var n int
	if err := e.d.Pool().QueryRow(e.ctx, `SELECT count(*) FROM idempotency.store_requests WHERE method LIKE $1`, delegationv1alpha1connect.DelegationAdminServiceStartDelegationProcedure+"#admin=%").Scan(&n); err != nil || n != 2 {
		t.Fatalf("cache rows per admin = %d, %v (first session %s)", n, err, first.GetSession().GetId())
	}
}

func TestADelegatedCallIsServedOnlyToTheOwnerOfALiveSession(t *testing.T) {
	e := newEnv(t)
	e.grant(t, testStore, dpb.Capability_CAPABILITY_PRODUCTS_READ)
	s := e.start(t, testStore, dpb.Capability_CAPABILITY_PRODUCTS_READ)
	other := e.otherAdmin(t)
	method := moddelegation.DelegatedMethod{Capability: moddelegation.CapabilityProductsRead, Action: moddelegation.AuditProductRead, Resource: moddelegation.ResourceProduct}
	codeFor := func(ctx context.Context, session string) connect.Code {
		header := http.Header{}
		header.Set(DelegationSessionHeader, session)
		_, err := Authorize(ctx, e.m, method, header)
		if err == nil {
			return 0
		}
		return connect.CodeOf(rpc.ConnectError(ctx, err))
	}
	account := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, ID: 5})
	for name, c := range map[string]struct {
		ctx     context.Context
		session string
		want    connect.Code
	}{
		"owner":           {e.ctx, s.GetId(), 0},
		"other admin":     {other, s.GetId(), connect.CodeNotFound},
		"missing session": {e.ctx, uuid.NewV7().String(), connect.CodeNotFound},
		"store owner":     {account, s.GetId(), connect.CodePermissionDenied},
	} {
		if got := codeFor(c.ctx, c.session); got != c.want {
			t.Errorf("%s: code = %v, want %v", name, got, c.want)
		}
	}
	if _, err := e.h.EndSession(e.ctx, req(&adminpb.EndSessionRequest{SessionId: s.GetId()})); err != nil {
		t.Fatal(err)
	}
	if got := codeFor(e.ctx, s.GetId()); got != connect.CodeFailedPrecondition {
		t.Errorf("ended session: code = %v", got)
	}
}

func TestGetAndEndSessionServeOnlyTheCallingAdmin(t *testing.T) {
	e := newEnv(t)
	e.grant(t, testStore, dpb.Capability_CAPABILITY_PRODUCTS_READ)
	s := e.start(t, testStore, dpb.Capability_CAPABILITY_PRODUCTS_READ)
	other := e.otherAdmin(t)
	audits := func() int {
		t.Helper()
		var n int
		if err := e.d.Pool().QueryRow(e.ctx, `SELECT count(*) FROM adminaudit.records WHERE action = $1`, delegationv1alpha1connect.DelegationAdminServiceEndSessionProcedure).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	_, otherGet := e.h.GetSession(other, req(&adminpb.GetSessionRequest{SessionId: s.GetId()}))
	_, otherEnd := e.h.EndSession(other, req(&adminpb.EndSessionRequest{SessionId: s.GetId()}))
	_, missingGet := e.h.GetSession(other, req(&adminpb.GetSessionRequest{SessionId: uuid.NewV7().String()}))
	for name, err := range map[string]error{"get": otherGet, "end": otherEnd} {
		if connect.CodeOf(rpc.ConnectError(other, err)) != connect.CodeNotFound || err.Error() != missingGet.Error() || errsentence.Of(err) != errsentence.Of(missingGet) {
			t.Fatalf("%s another admin's session = %v, missing = %v", name, err, missingGet)
		}
	}
	if n := audits(); n != 0 {
		t.Fatalf("a refused end wrote %d audit records", n)
	}

	got, err := e.h.GetSession(e.ctx, req(&adminpb.GetSessionRequest{SessionId: s.GetId()}))
	if err != nil || got.Msg.GetSession().GetStatus() != dpb.DelegationStatus_DELEGATION_STATUS_ACTIVE || len(got.Msg.GetSession().GetCapabilities()) != 1 {
		t.Fatalf("own session = %+v, %v", got, err)
	}
	ended, err := e.h.EndSession(e.ctx, req(&adminpb.EndSessionRequest{SessionId: s.GetId()}))
	if err != nil || ended.Msg.GetSession().GetEndTime() == nil || ended.Msg.GetSession().GetStatus() == dpb.DelegationStatus_DELEGATION_STATUS_ACTIVE {
		t.Fatalf("end = %+v, %v", ended, err)
	}
	if n := audits(); n != 1 {
		t.Fatalf("admin audit rows = %d", n)
	}
}

func TestIncompleteCapabilitiesAreRejectedByTheModuleThroughTheHandler(t *testing.T) {
	e := newEnv(t)
	_, err := e.h.GrantAuthorization(e.ctx, req(&adminpb.GrantAuthorizationRequest{
		RequestId: uuid.New().String(), StoreId: rpc.FormatID(testStore),
		Source: adminpb.AuthorizationSource_AUTHORIZATION_SOURCE_CONTRACT, SourceReference: "CT-1",
		Capabilities: []dpb.Capability{dpb.Capability_CAPABILITY_PRODUCTS_PUBLISH}, OperationReason: "signed",
	}))
	label, _ := uitext.Staff().DelegationCapability("PRODUCTS_READ")
	if err == nil || !strings.Contains(errsentence.Of(err), label.String()) {
		t.Fatalf("err = %v", err)
	}
}

func TestAFailedAdminAuditRollsBackTheAction(t *testing.T) {
	e := newEnv(t)
	if _, err := e.d.Pool().Exec(e.ctx, `ALTER TABLE adminaudit.records ADD CONSTRAINT records_refused CHECK (false) NOT VALID`); err != nil {
		t.Fatal(err)
	}
	_, err := e.h.GrantAuthorization(e.ctx, req(&adminpb.GrantAuthorizationRequest{
		RequestId: uuid.New().String(), StoreId: rpc.FormatID(testStore),
		Source: adminpb.AuthorizationSource_AUTHORIZATION_SOURCE_CONTRACT, SourceReference: "CT-1",
		Capabilities: []dpb.Capability{dpb.Capability_CAPABILITY_PRODUCTS_READ}, OperationReason: "signed",
	}))
	if err == nil || !strings.Contains(err.Error(), "records_refused") {
		t.Fatalf("err = %v，預期後台稽核寫不進去", err)
	}
	var n int
	if err := e.d.Pool().QueryRow(e.ctx, `SELECT count(*) FROM delegation.seller_delegation_authorizations`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("authorizations = %d, %v，預期稽核失敗時授權一起回滾", n, err)
	}
}

func TestAFailedAdminAuditKeepsTheSessionActive(t *testing.T) {
	e := newEnv(t)
	e.grant(t, testStore, dpb.Capability_CAPABILITY_PRODUCTS_READ)
	s := e.start(t, testStore, dpb.Capability_CAPABILITY_PRODUCTS_READ)
	if _, err := e.d.Pool().Exec(e.ctx, `ALTER TABLE adminaudit.records ADD CONSTRAINT records_refused CHECK (false) NOT VALID`); err != nil {
		t.Fatal(err)
	}
	_, err := e.h.RevokeSession(e.ctx, req(&adminpb.RevokeSessionRequest{SessionId: s.GetId(), Reason: "governance"}))
	if err == nil || !strings.Contains(err.Error(), "records_refused") {
		t.Errorf("err = %v，預期後台稽核寫不進去", err)
	}
	var status string
	if err := e.d.Pool().QueryRow(e.ctx, `SELECT status FROM delegation.delegated_operation_sessions WHERE id = $1`, s.GetId()).Scan(&status); err != nil || status != "ACTIVE" {
		t.Fatalf("status = %q, %v，預期稽核失敗時撤銷一起回滾", status, err)
	}
}
