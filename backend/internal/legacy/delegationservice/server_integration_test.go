//go:build integration

package delegationservice

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/legacy/gen/account"
	"github.com/Will413028/hawkr/backend/internal/legacy/gen/account/accountconnect"
	"github.com/Will413028/hawkr/backend/internal/legacy/grpcclient"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

const storeID = int64(2685914682)

func newStore(id int64) seller.Store {
	var s seller.Store
	s.StoreID, s.AccountID, s.StoreName, s.Status, s.Sanctions = id, id+7, "梨山盛花園", seller.Active, seller.NoSanctions()
	s.Conditions = seller.Conditions{
		Derived: true, Active: true, NotPendingDeletion: true, KYCApproved: true, TransfersActive: true,
		StoreName: true, Logo: true, TownCode: true,
	}
	return s
}

type fakeStores struct {
	stores map[int64]seller.Store
}

func (f *fakeStores) Store(_ context.Context, id int64) (seller.Store, error) {
	s, ok := f.stores[id]
	if !ok {
		return seller.Store{}, apperr.NotFound("店家不存在")
	}
	return s, nil
}

type fixture struct {
	db       *db.DB
	m        *delegation.Module
	identity *identity.Module
	dev      *identity.DevAuth
	stores   *fakeStores
	client   accountconnect.DelegationServiceClient
}

func setup(t *testing.T) *fixture {
	t.Helper()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(
		migrate.Module{Name: "identity", Dir: identity.Migrations()},
		migrate.Module{Name: "delegation", Dir: delegation.Migrations()},
	))
	dev, err := identity.NewDevAuth(nil)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{db: d, dev: dev, stores: &fakeStores{stores: map[int64]seller.Store{storeID: newStore(storeID)}}}
	bus := events.NewBus()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	f.identity = identity.New(identity.Deps{
		DB: d, Events: bus, Providers: identity.Providers{Admin: dev.Admins()},
		Now: time.Now, Logger: log,
	})
	f.m = delegation.New(delegation.Deps{
		DB: d, Events: bus, Identity: f.identity, Seller: f.stores, Social: noSchedules{},
		NewID: uuid.NewV7, Now: time.Now, Logger: log,
	})
	mux := http.NewServeMux()
	mux.Handle(accountconnect.NewDelegationServiceHandler(New(f.m, log)))
	srv := httptest.NewUnstartedServer(mux)
	srv.Config.Protocols = new(http.Protocols)
	srv.Config.Protocols.SetUnencryptedHTTP2(true)
	srv.Start()
	t.Cleanup(srv.Close)
	f.client = accountconnect.NewDelegationServiceClient(grpcclient.HTTPClient(), srv.URL, connect.WithGRPC(),
		connect.WithInterceptors(grpcclient.Signer("secret", nil)))
	return f
}

func (f *fixture) admin(t *testing.T, email string, enabled bool) string {
	t.Helper()
	ctx := context.Background()
	local, _, _ := strings.Cut(email, "@")
	tok, err := f.dev.AdminToken("dev_" + local)
	if err != nil {
		t.Fatal(err)
	}
	a, err := f.identity.Authenticate(ctx, tok)
	if err != nil {
		t.Fatal(err)
	}
	id := a.Principal.ID
	if enabled {
		if _, err := f.identity.GrantAdminRole(ctx, identity.AdminRoleChangeInput{AdminID: id, Role: adminperm.RoleOwner, Reason: "測試的管理員", Source: identity.AdminRoleSourceCLI}); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.m.SetAdminEligibility(ctx, delegation.AdminEligibilityChange{AdminID: id, OperatorAdminID: id, Enabled: enabled}); err != nil {
		t.Fatal(err)
	}
	return formatID(id)
}

func caseRef() string { return "HK-2026-0927" }

func (f *fixture) startSession(t *testing.T, admin string) delegation.StartedDelegation {
	t.Helper()
	ctx := context.Background()
	adminID, _ := parseID(admin)
	if _, err := f.m.GrantDelegationAuthorization(ctx, delegation.DelegationAuthorizationChange{
		AdminID: adminID, StoreID: storeID, Source: delegation.AuthorizationContract, SourceReference: "CT-2026-0927",
		Capabilities:    []delegation.Capability{delegation.CapabilityProductsRead, delegation.CapabilityProductsWrite},
		OperationReason: "合約簽署",
	}); err != nil {
		t.Fatal(err)
	}
	started, err := f.m.StartDelegation(ctx, delegation.StartDelegationInput{
		AdminID: adminID, AdminDisplayName: "營運 A", StoreID: storeID, Reason: delegation.ReasonSellerRequest, CaseReference: caseRef(),
		Capabilities: []delegation.Capability{delegation.CapabilityProductsRead, delegation.CapabilityProductsWrite}, TTLSeconds: 1800,
		RequestID: "req-1", CorrelationID: "corr-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	return started
}

func TestTheWorkspaceFromHandoffToRevoke(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	admin := f.admin(t, "ops@hawkr.example", true)
	started := f.startSession(t, admin)

	r, err := f.client.RedeemHandoff(ctx, connect.NewRequest(&pb.RedeemHandoffRequest{HandoffCode: started.HandoffCode}))
	if err != nil || len(r.Msg.GetData().GetOperationCredential()) != 48 {
		t.Fatalf("兌換 = %v, %v", r, err)
	}
	summary := r.Msg.GetData().GetSession()
	if !regexp.MustCompile(`^\d{1,19}$`).MatchString(summary.GetSessionId()) || summary.GetStatus() != "active" || summary.GetRevision() != 0 ||
		summary.GetActor().GetDisplayName() != "營運 A" || summary.GetReason().GetLabel() != "賣家請求（管理員記錄）" ||
		summary.GetCaseReference() != "HK-2026-0927" || len(started.HandoffCode) != 48 ||
		!slices.Equal(summary.GetCapabilities(), []string{"products.read", "products.write"}) {
		t.Fatalf("摘要 = %v", summary)
	}
	credential := r.Msg.GetData().GetOperationCredential()
	r, err = f.client.RedeemHandoff(ctx, connect.NewRequest(&pb.RedeemHandoffRequest{HandoffCode: started.HandoffCode}))
	if err != nil || r.Msg.GetCode() != 9282 {
		t.Fatalf("第二次兌換 = %v, %v", r, err)
	}
	cur, err := f.client.GetCurrentSession(ctx, connect.NewRequest(&pb.GetCurrentSessionRequest{OperationCredential: credential, CountsAsActivity: true}))
	if err != nil || cur.Msg.GetData().GetDisplayCode() != summary.GetDisplayCode() || cur.Msg.GetData().GetIssuedAt() != summary.GetIssuedAt() ||
		!slices.Equal(cur.Msg.GetData().GetCapabilities(), []string{"products.read", "products.write"}) {
		t.Fatalf("current = %v, %v", cur, err)
	}
	cur, _ = f.client.GetCurrentSession(ctx, connect.NewRequest(&pb.GetCurrentSessionRequest{OperationCredential: "dops_x"}))
	if cur.Msg.GetCode() != 9274 {
		t.Fatalf("對不到的 credential = %v", cur)
	}

	intent, err := f.client.RecordAuditIntent(ctx, connect.NewRequest(&pb.RecordAuditIntentRequest{
		SessionId: summary.GetSessionId(), Capability: "products.write", Action: "PRODUCT_UPDATE", ResourceType: "product",
		ResourceId: "2701445588392017", ResourceName: "梨山水蜜桃",
		ResourceVersionBefore: "12", BeforeSnapshotJson: `{"title":"舊的"}`, IdempotencyKey: "ik-a", RequestId: "req-a",
		CorrelationId: "corr-a", Origin: "interactive",
	}))
	if err != nil || intent.Msg.GetCode() != 0 || intent.Msg.GetData().GetResult() != "PENDING" {
		t.Fatalf("intent = %v, %v", intent, err)
	}
	conf, err := f.client.ConfirmAuditResult(ctx, connect.NewRequest(&pb.ConfirmAuditResultRequest{
		AuditLogId: intent.Msg.GetData().GetAuditLogId(), Result: "SUCCEEDED", ResourceVersionAfter: "13",
		ChangedFields: []*pb.ChangedField{{Field: "title", Label: "標題", Before: "", After: "新的"}},
	}))
	if err != nil || conf.Msg.GetData().GetResult() != "SUCCEEDED" {
		t.Fatalf("confirm = %v, %v", conf, err)
	}
	for _, capability := range []string{"PRODUCTS_WRITE", "products_write", "Products.Write", "products"} {
		bad, err := f.client.RecordAuditIntent(ctx, connect.NewRequest(&pb.RecordAuditIntentRequest{
			SessionId: summary.GetSessionId(), Capability: capability, Action: "PRODUCT_UPDATE", ResourceType: "product",
			ResourceId: "2701445588392017", RequestId: "req-b", CorrelationId: "corr-b", Origin: "interactive",
		}))
		if err != nil || bad.Msg.GetCode() != 9260 {
			t.Fatalf("capability %q 只收小寫的舊格式：%v, %v", capability, bad, err)
		}
	}
	sum, err := f.client.GetSessionSummary(ctx, connect.NewRequest(&pb.GetSessionSummaryRequest{SessionId: summary.GetSessionId()}))
	if err != nil || sum.Msg.GetData().GetOperationCount() != "1" ||
		sum.Msg.GetData().GetAuditRetentionDays() != "730" || sum.Msg.GetData().GetFulfillmentActionCount() != "0" || sum.Msg.GetData().RevokedAt != nil ||
		sum.Msg.GetData().GetSession().GetSessionId() != summary.GetSessionId() || sum.Msg.GetData().GetSession().GetReason().GetCode() != summary.GetReason().GetCode() {
		t.Fatalf("摘要 = %v, %v", sum, err)
	}

	rv, err := f.client.RevokeSession(ctx, connect.NewRequest(&pb.RevokeSessionRequest{
		SessionId: summary.GetSessionId(), ActorAdminId: admin, RevokeReason: "賣家要求中止", IdempotencyKey: "rv-1",
	}))
	if err != nil || rv.Msg.GetData().GetStatus() != "revoked" || rv.Msg.GetData().GetRevision() != 1 || rv.Msg.GetData().GetRevokedAt() == "" {
		t.Fatalf("撤銷 = %v, %v", rv, err)
	}
}

func TestErrorsKeepTheLegacyWireBehavior(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	admin := f.admin(t, "ops@hawkr.example", true)

	for _, id := range []string{"7494590778405027840", "not-a-session", uuid.NewV7().String()} {
		s, err := f.client.GetSessionSummary(ctx, connect.NewRequest(&pb.GetSessionSummaryRequest{SessionId: id}))
		if err != nil || s.Msg.GetCode() != 9277 {
			t.Fatalf("%s = %v, %v", id, s, err)
		}
	}
	intent, err := f.client.RecordAuditIntent(ctx, connect.NewRequest(&pb.RecordAuditIntentRequest{SessionId: "abc"}))
	if err != nil || intent.Msg.GetCode() != 9260 {
		t.Fatalf("= %v, %v", intent, err)
	}
	_, err = f.client.RevokeSessionsByActor(ctx, connect.NewRequest(&pb.RevokeSessionsByActorRequest{ActorAdminId: admin}))
	if connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Fatalf("= %v", err)
	}
	b, err := f.client.RecordAuditIntentBatch(ctx, connect.NewRequest(&pb.RecordAuditIntentBatchRequest{}))
	if err != nil || b.Msg.GetCode() != 9260 {
		t.Fatalf("= %v, %v", b, err)
	}
	b, err = f.client.RecordAuditIntentBatch(ctx, connect.NewRequest(&pb.RecordAuditIntentBatchRequest{Items: []*pb.RecordAuditIntentRequest{
		{SessionId: "bad", ResourceId: "1"}, {SessionId: "999999999", ResourceId: "2"},
	}}))
	if err != nil || b.Msg.GetCode() != 0 || len(b.Msg.GetResults()) != 2 || b.Msg.GetResults()[0].GetBizCode() != 9260 ||
		b.Msg.GetResults()[1].GetBizCode() != 9277 || b.Msg.GetResults()[1].GetResourceId() != "2" {
		t.Fatalf("逐項 = %v, %v", b, err)
	}
}

type noSchedules struct{}

func (noSchedules) CancelScheduledBy(context.Context, social.ScheduleKind, []string, social.CancelReason) ([]uuid.UUID, error) {
	return nil, nil
}

func (noSchedules) CancelDelegatedSchedulesOfStore(context.Context, int64, social.CancelReason) ([]uuid.UUID, error) {
	return nil, nil
}

func (noSchedules) PendingSchedulerRefs(context.Context, social.ScheduleKind) ([]string, error) {
	return nil, nil
}
