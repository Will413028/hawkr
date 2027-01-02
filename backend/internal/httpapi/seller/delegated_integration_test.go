//go:build integration

package seller_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	"github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1/sellerv1connect"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type delegatedStorefront struct {
	f       *fixture
	storeID ids.StoreID
	adminID ids.AdminID
	session ids.DelegationSessionID
	client  sellerv1connect.SellerAppServiceClient
}

func (f *fixture) delegateStorefront(t *testing.T, store *pb.Store, caps ...delegation.Capability) delegatedStorefront {
	t.Helper()
	ctx := t.Context()
	storeID := ids.MustParse[ids.StoreID](store.GetId())
	characterize.GrantAdminOwner(t, f.id, f.adminTok)
	a, err := f.id.Authenticate(ctx, f.adminTok)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.delegation.GrantDelegationAuthorization(ctx, delegation.DelegationAuthorizationChange{
		AdminID: a.Principal.AdminID, StoreID: storeID, Source: delegation.AuthorizationContract, SourceReference: "CT-2026-1",
		Capabilities: caps, OperationReason: "合約簽署", RequestID: "grant-storefront",
	}); err != nil {
		t.Fatal(err)
	}
	started, err := f.delegation.StartDelegation(ctx, delegation.StartDelegationInput{
		AdminID: a.Principal.AdminID, StoreID: storeID, Reason: delegation.ReasonSellerRequest, CaseReference: "HK-2026-1",
		Capabilities: caps, TTLSeconds: 1800, RequestID: "start-storefront", CorrelationID: "corr", UserAgent: "integration-test",
	})
	if err != nil {
		t.Fatal(err)
	}
	session := started.Session.ID
	as := connect.UnaryInterceptorFunc(func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			req.Header().Set("Authorization", "Bearer "+f.adminTok)
			req.Header().Set(httpdelegation.DelegationSessionHeader, session.String())
			return next(ctx, req)
		}
	})
	return delegatedStorefront{
		f: f, storeID: storeID, adminID: a.Principal.AdminID, session: session,
		client: sellerv1connect.NewSellerAppServiceClient(f.http, f.base, connect.WithInterceptors(as)),
	}
}

func (d delegatedStorefront) rows(t *testing.T, result string) int64 {
	t.Helper()
	return d.f.dbCount(t, `SELECT count(*) FROM delegation.admin_operation_audit_logs WHERE session_id = '`+d.session.String()+`' AND action = 'STOREFRONT_UPDATE' AND result = '`+result+`'`)
}

func (d delegatedStorefront) failureReason(t *testing.T, reason string) {
	t.Helper()
	if n := d.f.dbCount(t, `SELECT count(*) FROM delegation.admin_operation_audit_logs WHERE session_id = '`+d.session.String()+`' AND result = 'FAILED' AND failure_reason = '`+reason+`'`); n != 1 {
		t.Fatalf("FAILED rows with %s = %d", reason, n)
	}
}

func (d delegatedStorefront) changedFields(t *testing.T, requestID string) []string {
	t.Helper()
	raw := d.f.dbText(t, `SELECT COALESCE(changed_fields, '[]'::jsonb)::text FROM delegation.admin_operation_audit_logs WHERE session_id = '`+d.session.String()+`' AND request_id = '`+requestID+`' AND result = 'SUCCEEDED'`)
	var changed []struct{ Field, Label, Before, After string }
	if err := json.Unmarshal([]byte(raw), &changed); err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, c := range changed {
		if c.Before != "" || c.After != "" || c.Label == "" {
			t.Fatalf("audit recorded values or no label: %+v", c)
		}
		out = append(out, c.Field)
	}
	return out
}

func storefrontUpdate(requestID, etag string, store *pb.Store, paths ...string) *connect.Request[pb.UpdateMyStoreRequest] {
	store.Etag = etag
	return connect.NewRequest(&pb.UpdateMyStoreRequest{RequestId: requestID, Store: store, UpdateMask: &fieldmaskpb.FieldMask{Paths: paths}})
}

func requireNoOwnerContacts(t *testing.T, s *pb.Store) {
	t.Helper()
	if s.GetContactName() != "" || s.GetContactMobile() != "" || s.GetSupportEmail() != "" {
		t.Fatalf("the delegate received owner contacts: %v", s)
	}
}

func TestDelegatedStorefrontUpdatesAreAuditedByFieldName(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := t.Context()
	store := f.applyComplete(t, f.app)
	d := f.delegateStorefront(t, store, delegation.CapabilityStorefrontRead, delegation.CapabilityStorefrontWrite)

	read, err := d.client.GetMyStore(ctx, connect.NewRequest(&pb.GetMyStoreRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	requireNoOwnerContacts(t, read.Msg.GetStore())

	textID := uuid.New().String()
	request := func() *connect.Request[pb.UpdateMyStoreRequest] {
		return storefrontUpdate(textID, store.GetEtag(), &pb.Store{StoreName: "代行改名", ContactPhone: "0223456789"}, "store_name", "contact_phone")
	}
	first, err := d.client.UpdateMyStore(ctx, request())
	if err != nil {
		t.Fatal(err)
	}
	requireNoOwnerContacts(t, first.Msg.GetStore())
	if got := d.changedFields(t, textID); !slices.Equal(got, []string{"store_name", "contact_phone"}) {
		t.Fatalf("changed = %v", got)
	}

	replayed, err := d.client.UpdateMyStore(ctx, request())
	if err != nil {
		t.Fatal(err)
	}
	requireNoOwnerContacts(t, replayed.Msg.GetStore())
	if replayed.Msg.GetStore().GetEtag() != first.Msg.GetStore().GetEtag() || d.rows(t, "SUCCEEDED") != 1 || d.rows(t, "REPLAYED") != 1 {
		t.Fatalf("replay: etag %s/%s succeeded=%d replayed=%d", replayed.Msg.GetStore().GetEtag(), first.Msg.GetStore().GetEtag(), d.rows(t, "SUCCEEDED"), d.rows(t, "REPLAYED"))
	}

	want := media.Uploader{AdminID: d.adminID, Store: d.storeID}
	logoUpload := f.uploads.Public(t, want, "logo-token")
	logoID := uuid.New().String()
	logo, err := d.client.UpdateMyStore(ctx, storefrontUpdate(logoID, first.Msg.GetStore().GetEtag(), &pb.Store{LogoStagedToken: logoUpload.Token}, "logo_staged_token"))
	if err != nil {
		t.Fatal(err)
	}
	if got := d.changedFields(t, logoID); !slices.Equal(got, []string{"logo"}) {
		t.Fatalf("changed = %v", got)
	}
	claims := f.dbCount(t, `SELECT count(*) FROM media.upload_claims WHERE kind = 'CONFIRMED'`)
	byDelegate := f.dbCount(t, `SELECT count(*) FROM media.upload_claims c JOIN media.staged_uploads s ON s.id = c.upload_id
		WHERE c.kind = 'CONFIRMED' AND s.uploader_admin_id = '`+d.adminID.String()+`' AND s.delegated_store_id = '`+sid(d.storeID)+`'`)
	if claims != 1 || byDelegate != 1 {
		t.Fatalf("confirmed uploads = %d, by %+v = %d", claims, want, byDelegate)
	}

	sameID := uuid.New().String()
	same, err := d.client.UpdateMyStore(ctx, storefrontUpdate(sameID, logo.Msg.GetStore().GetEtag(), &pb.Store{StoreName: "代行改名"}, "store_name"))
	if err != nil {
		t.Fatal(err)
	}
	if same.Msg.GetStore().GetEtag() != logo.Msg.GetStore().GetEtag() || len(d.changedFields(t, sameID)) != 0 || d.rows(t, "SUCCEEDED") != 3 {
		t.Fatalf("no-op: etag %s succeeded=%d", same.Msg.GetStore().GetEtag(), d.rows(t, "SUCCEEDED"))
	}

	_, err = d.client.UpdateMyStore(ctx, storefrontUpdate(uuid.New().String(), store.GetEtag(), &pb.Store{StoreName: "過期"}, "store_name"))
	if connect.CodeOf(err) != connect.CodeAborted {
		t.Fatalf("stale etag: %v", err)
	}
	d.failureReason(t, "VERSION_CONFLICT")

	_, err = d.client.UpdateMyStore(ctx, storefrontUpdate(uuid.New().String(), same.Msg.GetStore().GetEtag(), &pb.Store{SupportEmail: "admin@example.com"}, "support_email"))
	if connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("contact field: %v", err)
	}
	d.failureReason(t, "PERMISSION_DENIED")

	f.suspendStore(t, d.storeID)
	_, err = d.client.UpdateMyStore(ctx, storefrontUpdate(uuid.New().String(), same.Msg.GetStore().GetEtag(), &pb.Store{StoreName: "停權中"}, "store_name"))
	if err == nil {
		t.Fatal("a suspended store was updated")
	}
	d.failureReason(t, "STORE_NOT_OPERABLE")
	if d.rows(t, "SUCCEEDED") != 3 {
		t.Fatalf("succeeded = %d", d.rows(t, "SUCCEEDED"))
	}
	got := f.get(t).GetStore()
	if got.GetStoreName() != "代行改名" || got.GetSupportEmail() != "owner@example.com" {
		t.Fatalf("store = %v", got)
	}
}

func TestDelegatedStorefrontUpdateWithoutTheCapabilityIsAudited(t *testing.T) {
	t.Parallel()
	f := setup(t)
	store := f.applyComplete(t, f.app)
	d := f.delegateStorefront(t, store, delegation.CapabilityStorefrontRead)
	_, err := d.client.UpdateMyStore(t.Context(), storefrontUpdate(uuid.New().String(), store.GetEtag(), &pb.Store{StoreName: "x"}, "store_name"))
	if connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("err = %v", err)
	}
	d.failureReason(t, "CAPABILITY_DENIED")
}

func TestOwnerStorefrontWritesReplayOnceAndLeaveNoDelegationAudit(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := t.Context()
	store := f.applyComplete(t, f.app)
	d := f.delegateStorefront(t, store, delegation.CapabilityStorefrontRead, delegation.CapabilityStorefrontWrite)
	id := uuid.New().String()
	request := func() *connect.Request[pb.UpdateMyStoreRequest] {
		return storefrontUpdate(id, store.GetEtag(), &pb.Store{StoreName: "店主改名"}, "store_name")
	}
	first, err := f.app.UpdateMyStore(ctx, request())
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := f.app.UpdateMyStore(ctx, request())
	if err != nil {
		t.Fatal(err)
	}
	if replayed.Msg.GetStore().GetEtag() != first.Msg.GetStore().GetEtag() || replayed.Msg.GetStore().GetSupportEmail() != "owner@example.com" {
		t.Fatalf("replay = %v", replayed.Msg.GetStore())
	}
	if n := f.dbCount(t, `SELECT count(*) FROM delegation.admin_operation_audit_logs`); n != 0 {
		t.Fatalf("an owner write left %d delegation audit rows", n)
	}
	delegated, err := d.client.UpdateMyStore(ctx, request())
	if err != nil {
		t.Fatal(err)
	}
	got := delegated.Msg.GetStore()
	if got.GetEtag() != first.Msg.GetStore().GetEtag() || got.GetContactName() != "" || got.GetContactMobile() != "" || got.GetSupportEmail() != "" {
		t.Fatalf("delegated replay = %v", got)
	}
	if n := f.dbCount(t, `SELECT count(*) FROM delegation.admin_operation_audit_logs WHERE action = 'STOREFRONT_UPDATE' AND result = 'REPLAYED'`); n != 1 {
		t.Fatalf("replayed audit rows = %d", n)
	}
}
