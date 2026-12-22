package seller

import (
	"context"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"uuid"

	"connectrpc.com/connect"

	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1/sellerv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

const (
	delegatedRef   = "0196a2b0-0000-7000-8000-000000000009"
	delegatedStore = int64(5)
)

type delegatedSessions struct {
	caps   []moddelegation.Capability
	denied []string
}

func (s *delegatedSessions) TouchDelegation(context.Context, uuid.UUID) error { return nil }

func (s *delegatedSessions) OwnDelegationSession(_ context.Context, id uuid.UUID, adminID int64) (moddelegation.DelegationSession, error) {
	if id != uuid.MustParse(delegatedRef) || adminID != 31 {
		return moddelegation.DelegationSession{}, apperr.NotFound("找不到指定的代行工作階段")
	}
	return moddelegation.DelegationSession{
		ID: uuid.MustParse(delegatedRef), Status: moddelegation.DelegationActive, Capabilities: s.caps,
		Actor:  moddelegation.DelegationActor{AdminID: 31},
		Target: moddelegation.DelegationTarget{StoreID: delegatedStore},
	}, nil
}

func (s *delegatedSessions) AuthorizeDelegated(_ context.Context, c moddelegation.DelegatedCaller) error {
	if !slices.Contains(c.Session.Capabilities, c.Method.Capability) {
		s.denied = append(s.denied, string(c.Method.Action))
		return apperr.PermissionDenied("此工作階段未取得執行該操作的能力")
	}
	return nil
}

type delegatedRig struct {
	sessions *delegatedSessions
	runner   *delegationRunner
	acting   *actingFake
	client   sellerv1alpha1connect.SellerAppServiceClient
}

func newDelegatedRig(t *testing.T, caps ...moddelegation.Capability) *delegatedRig {
	t.Helper()
	logger := slog.New(slog.DiscardHandler)
	sessions := &delegatedSessions{caps: caps}
	runner := &delegationRunner{store: model.Store{Currency: "TWD"}}
	acting := &actingFake{}
	app, err := NewApp(&fakeModule{}, &paymentModule{}, nil, rpc.Images{}, Dashboard{}, testStats(fakeFollowerCounts{}, fakeRatings{}), fakeLinks{}, mustWebOrigin(t), unusedSources(), runner, logger)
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
	path, handler := sellerv1alpha1connect.NewSellerAppServiceHandler(app,
		connect.WithInterceptors(rpc.NewInterceptor(logger, DelegatedDeclaration.Procedures()...), delegated, owner))
	mux := http.NewServeMux()
	mux.Handle(path, handler)
	srv := httptest.NewServer(asAdmin(mux, 31))
	t.Cleanup(srv.Close)
	return &delegatedRig{sessions: sessions, runner: runner, acting: acting, client: sellerv1alpha1connect.NewSellerAppServiceClient(srv.Client(), srv.URL)}
}

func asAdmin(next http.Handler, adminID int64) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(httpdelegation.DelegationSessionHeader) != "" {
			r = r.WithContext(rpc.WithPrincipal(r.Context(), identity.Principal{Kind: identity.PrincipalAdmin, ID: adminID}))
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
	if got := resp.Msg.GetStore().GetId(); got != "5" {
		t.Fatalf("store id = %q, want the session's store", got)
	}
	if !slices.Equal(r.runner.readIDs, []string{"5"}) {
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
	if _, ok := DelegatedDeclaration.Methods[sellerv1alpha1connect.SellerAppServiceGetMyStoreProcedure]; !ok || len(DelegatedDeclaration.Methods) != 1 {
		t.Fatalf("only GetMyStore may be delegable: %v", DelegatedDeclaration.Procedures())
	}
	m := DelegatedDeclaration.Methods[sellerv1alpha1connect.SellerAppServiceGetMyStoreProcedure]
	if m.Capability != moddelegation.CapabilityStorefrontRead || m.Action != moddelegation.AuditStorefrontRead || m.Resource != moddelegation.ResourceStorefront {
		t.Fatalf("GetMyStore is declared as %+v", m)
	}
}

func TestNotDelegableSellerMethodsRejectADelegatedSession(t *testing.T) {
	t.Parallel()
	r := newDelegatedRig(t, moddelegation.CapabilityStorefrontRead, moddelegation.CapabilityProductsRead)
	ctx := t.Context()
	calls := map[string]func() error{
		"UpdateMyStore": func() error {
			_, err := r.client.UpdateMyStore(ctx, asDelegated(&pb.UpdateMyStoreRequest{}))
			return err
		},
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
	delete(decl.NotDelegable, sellerv1alpha1connect.SellerAppServiceCloseMyStoreProcedure)
	if _, err := httpdelegation.NewInterceptor(&delegatedSessions{}, slog.New(slog.DiscardHandler), decl); err == nil {
		t.Fatal("a seller method without a delegation declaration started")
	}
}
