package seller

import (
	"context"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1/sellerv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

const (
	delegatedRef = "0196a2b0-0000-7000-8000-000000000009"
)

var (
	delegatedStore = idfixture.Store(5)
)

type delegatedSessions struct {
	caps   []moddelegation.Capability
	denied []string
}

func (s *delegatedSessions) TouchDelegation(context.Context, ids.DelegationSessionID) error {
	return nil
}

func (s *delegatedSessions) OwnDelegationSession(_ context.Context, id ids.DelegationSessionID, adminID ids.AdminID) (moddelegation.DelegationSession, error) {
	if id != ids.MustParse[ids.DelegationSessionID](delegatedRef) || adminID != idfixture.Admin(31) {
		return moddelegation.DelegationSession{}, apperr.DeveloperOnly(apperr.KindNotFound, "delegation session not found")
	}
	return moddelegation.DelegationSession{
		ID: ids.MustParse[ids.DelegationSessionID](delegatedRef), Status: moddelegation.DelegationActive, Capabilities: s.caps,
		Actor:  moddelegation.DelegationActor{AdminID: idfixture.Admin(31)},
		Target: moddelegation.DelegationTarget{StoreID: delegatedStore},
	}, nil
}

func (s *delegatedSessions) AuthorizeDelegated(_ context.Context, c moddelegation.DelegatedCaller) error {
	if !slices.Contains(c.Session.Capabilities, c.Method.Capability) {
		s.denied = append(s.denied, string(c.Method.Action))
		return apperr.DeveloperOnly(apperr.KindPermissionDenied, "session lacks the capability")
	}
	return nil
}

type delegatedRig struct {
	sessions *delegatedSessions
	runner   *delegationRunner
	acting   *actingFake
	module   *fakeModule
	app      *App
	client   sellerv1connect.SellerAppServiceClient
}

func newDelegatedRig(t *testing.T, caps ...moddelegation.Capability) *delegatedRig {
	t.Helper()
	logger := slog.New(slog.DiscardHandler)
	sessions := &delegatedSessions{caps: caps}
	runner := &delegationRunner{store: contactStore()}
	acting := &actingFake{}
	module := &fakeModule{updated: contactStore()}
	app, err := NewApp(module, rpc.Caller{}, module, &fakeModule{}, noProfileProducts{}, &paymentModule{}, &closingOrders{}, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}), fakeLinks{}, mustWebOrigin(t), unusedSources(), runner, newMemIdem(), logger)
	if err != nil {
		t.Fatal(err)
	}
	delegated, err := httpdelegation.NewInterceptor(sessions, logger, DelegatedDeclaration)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := NewInterceptor(acting, &limiterFake{})
	if err != nil {
		t.Fatal(err)
	}
	path, handler := sellerv1connect.NewSellerAppServiceHandler(app,
		connect.WithInterceptors(rpc.NewInterceptor(logger, DelegatedDeclaration.Procedures()...), delegated, owner))
	mux := http.NewServeMux()
	mux.Handle(path, handler)
	srv := httptest.NewServer(asAdmin(mux, idfixture.Admin(31)))
	t.Cleanup(srv.Close)
	return &delegatedRig{sessions: sessions, runner: runner, acting: acting, module: module, app: app, client: sellerv1connect.NewSellerAppServiceClient(srv.Client(), srv.URL)}
}

func asAdmin(next http.Handler, adminID ids.AdminID) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(httpdelegation.DelegationSessionHeader) != "" {
			r = r.WithContext(rpc.WithPrincipal(r.Context(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: adminID}))
		}
		next.ServeHTTP(w, r)
	})
}

func asDelegated[T any](msg *T) *connect.Request[T] {
	req := connect.NewRequest(msg)
	req.Header().Set(httpdelegation.DelegationSessionHeader, delegatedRef)
	return req
}

func TestDelegatedSessionWithStorefrontReadGetsTheStoreWithItsCurrency(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, moddelegation.CapabilityStorefrontRead)
	resp, err := r.client.GetMyStore(t.Context(), asDelegated(&pb.GetMyStoreRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if got := resp.Msg.GetStore().GetCurrencyCode(); got != "TWD" {
		t.Fatalf("currency_code = %q", got)
	}
	if got := resp.Msg.GetStore().GetId(); got != idfixture.Store(5).String() {
		t.Fatalf("store id = %q, want the session's store", got)
	}
	if !slices.Equal(r.runner.readIDs, []string{idfixture.Store(5).String()}) {
		t.Fatalf("read ids = %v", r.runner.readIDs)
	}
	if len(r.acting.calls) != 0 {
		t.Fatalf("the owner interceptor resolved %d acting stores for a delegated call", len(r.acting.calls))
	}
}

func TestDelegatedSessionWithoutStorefrontReadIsDeniedAndAuditedAsStorefrontRead(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, moddelegation.CapabilityProductsRead)
	_, err := r.client.GetMyStore(t.Context(), asDelegated(&pb.GetMyStoreRequest{}))
	if connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("err = %v, want permission_denied", err)
	}
	if !slices.Equal(r.sessions.denied, []string{string(moddelegation.AuditStorefrontRead)}) {
		t.Fatalf("denied = %v", r.sessions.denied)
	}
	if len(r.runner.readIDs) != 0 {
		t.Fatal("the store was read for a denied session")
	}
}

func TestEveryOtherSellerMethodIsNotDelegable(t *testing.T) {
	t.Parallel()
	svc := serviceDescriptor()
	if svc.Methods().Len() != len(DelegatedDeclaration.Methods)+len(DelegatedDeclaration.NotDelegable) {
		t.Fatalf("methods=%d delegable=%d not delegable=%d", svc.Methods().Len(), len(DelegatedDeclaration.Methods), len(DelegatedDeclaration.NotDelegable))
	}
	want := map[string]moddelegation.DelegatedMethod{
		sellerv1connect.SellerAppServiceGetMyStoreProcedure: {
			Capability: moddelegation.CapabilityStorefrontRead, Action: moddelegation.AuditStorefrontRead, Resource: moddelegation.ResourceStorefront,
		},
		sellerv1connect.SellerAppServiceUpdateMyStoreProcedure: {
			Capability: moddelegation.CapabilityStorefrontWrite, Action: moddelegation.AuditStorefrontUpdate, Resource: moddelegation.ResourceStorefront,
		},
	}
	if !maps.Equal(DelegatedDeclaration.Methods, want) {
		t.Fatalf("delegable methods = %+v", DelegatedDeclaration.Methods)
	}
}

func contactStore() model.Store {
	name, mobile, email, phone := "王小明", "0912345678", "owner@example.com", "0223456789"
	return model.Store{
		StoreID: delegatedStore, Currency: "TWD", Status: model.Active, Sanctions: model.NoSanctions(),
		Profile: model.Profile{StoreName: "店", ContactName: &name, ContactMobile: &mobile, SupportEmail: &email, ContactPhone: &phone},
	}
}

func requireNoContacts(t *testing.T, s *pb.Store) {
	t.Helper()
	if s.GetContactName() != "" || s.GetContactMobile() != "" || s.GetSupportEmail() != "" {
		t.Fatalf("the delegate received owner contacts: %v", s)
	}
	if s.GetContactPhone() != "0223456789" {
		t.Fatalf("contact_phone = %q", s.GetContactPhone())
	}
}

const delegatedRequestID = "7f1c0d0e-1b2a-4c3d-9e8f-0123456789ab"

func nameUpdate(requestID string) *pb.UpdateMyStoreRequest {
	return &pb.UpdateMyStoreRequest{
		RequestId: requestID, Store: &pb.Store{StoreName: "新店名", Etag: "3"},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"store_name"}},
	}
}

func TestDelegatedGetMyStoreOmitsTheOwnerContacts(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, moddelegation.CapabilityStorefrontRead)
	resp, err := r.client.GetMyStore(t.Context(), asDelegated(&pb.GetMyStoreRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	requireNoContacts(t, resp.Msg.GetStore())
}

func TestDelegatedUpdatePassesTheActorAndOmitsTheOwnerContacts(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, moddelegation.CapabilityStorefrontWrite)
	for range 2 {
		resp, err := r.client.UpdateMyStore(t.Context(), asDelegated(nameUpdate(delegatedRequestID)))
		if err != nil {
			t.Fatal(err)
		}
		requireNoContacts(t, resp.Msg.GetStore())
	}
	if r.module.updates != 1 || r.runner.replays != 1 {
		t.Fatalf("writes=%d replays=%d, want one write and one replay", r.module.updates, r.runner.replays)
	}
	if a := r.module.actor; a == nil || a.AdminID != idfixture.Admin(31) || a.StoreID != delegatedStore {
		t.Fatalf("the module got actor %+v", a)
	}
	if in := r.module.update; in.StoreID != delegatedStore || in.ExpectedVersion != 3 || !in.UploaderID.IsZero() {
		t.Fatalf("input = %+v", in)
	}
	if w := r.runner.writes[0]; w.Version == nil || *w.Version != 3 || w.ResourceID != idfixture.Store(5).String() {
		t.Fatalf("audit = %+v", w)
	}
}

func TestDelegatedUpdateRefusesOwnerContactFieldsBeforeWriting(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"contact_name", "contact_mobile", "support_email", "*"} {
		r := newDelegatedRig(t, moddelegation.CapabilityStorefrontWrite)
		req := nameUpdate(delegatedRequestID)
		req.UpdateMask.Paths = []string{path}
		if path != "*" {
			req.UpdateMask.Paths = []string{"store_name", path}
		}
		_, err := r.client.UpdateMyStore(t.Context(), asDelegated(req))
		if connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Errorf("%s: err = %v, want permission_denied", path, err)
		}
		if r.module.updates != 0 || len(r.runner.failures) != 1 {
			t.Errorf("%s: writes=%d failures=%d", path, r.module.updates, len(r.runner.failures))
		}
	}
}

func TestAnOwnerResponseReplayedToADelegateOmitsTheOwnerContacts(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, moddelegation.CapabilityStorefrontWrite)
	owner := currentStore()
	owner.StoreID = delegatedStore
	for range 2 {
		resp, err := r.app.UpdateMyStore(ctxWithStore(owner), connect.NewRequest(nameUpdate(delegatedRequestID)))
		if err != nil {
			t.Fatal(err)
		}
		if resp.Msg.GetStore().GetSupportEmail() != "owner@example.com" {
			t.Fatalf("the owner lost the contacts: %v", resp.Msg.GetStore())
		}
	}
	if r.module.updates != 1 || r.module.actor != nil {
		t.Fatalf("owner writes=%d actor=%v", r.module.updates, r.module.actor)
	}
	resp, err := r.client.UpdateMyStore(t.Context(), asDelegated(nameUpdate(delegatedRequestID)))
	if err != nil {
		t.Fatal(err)
	}
	requireNoContacts(t, resp.Msg.GetStore())
	if r.module.updates != 1 {
		t.Fatalf("the same request id wrote again: writes=%d", r.module.updates)
	}
}

func TestNotDelegableSellerMethodsRejectADelegatedSession(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, moddelegation.CapabilityStorefrontRead, moddelegation.CapabilityProductsRead)
	ctx := t.Context()
	calls := map[string]func() error{
		"SubmitKYC": func() error {
			_, err := r.client.SubmitKYC(ctx, asDelegated(&pb.SubmitKYCRequest{}))
			return err
		},
		"GetMyOnboarding": func() error {
			_, err := r.client.GetMyOnboarding(ctx, asDelegated(&pb.GetMyOnboardingRequest{}))
			return err
		},
		"CloseMyStore": func() error {
			_, err := r.client.CloseMyStore(ctx, asDelegated(&pb.CloseMyStoreRequest{}))
			return err
		},
	}
	for name, call := range calls {
		if err := call(); connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Errorf("%s: err = %v, want permission_denied", name, err)
		}
	}
	if len(r.runner.readIDs) != 0 || len(r.acting.calls) != 0 {
		t.Fatalf("a not-delegable method reached the handler (reads=%v acting=%d)", r.runner.readIDs, len(r.acting.calls))
	}
}

func TestDelegationInterceptorRefusesToStartWhenAMethodIsUndeclared(t *testing.T) {
	t.Parallel()
	decl := DelegatedDeclaration
	decl.NotDelegable = map[string]string{}
	for p, reason := range DelegatedDeclaration.NotDelegable {
		decl.NotDelegable[p] = reason
	}
	delete(decl.NotDelegable, sellerv1connect.SellerAppServiceCloseMyStoreProcedure)
	if _, err := httpdelegation.NewInterceptor(&delegatedSessions{}, slog.New(slog.DiscardHandler), decl); err == nil {
		t.Fatal("a seller method without a delegation declaration started")
	}
}
