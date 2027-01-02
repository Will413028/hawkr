package rpc

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type callerBuyers struct{ accounts []ids.AccountID }

func (b *callerBuyers) CurrentBuyerID(_ context.Context, accountID ids.AccountID) (ids.BuyerID, error) {
	b.accounts = append(b.accounts, accountID)
	return idfixture.Buyer(idfixture.Number(accountID.UUID()) + 100), nil
}

type callerStores struct {
	err    error
	acted  []seller.Capability
	looked int
}

func (s *callerStores) CurrentStore(_ context.Context, accountID ids.AccountID) (seller.Store, error) {
	s.looked++
	return seller.Store{StoreID: idfixture.Store(idfixture.Number(accountID.UUID()) + 200)}, s.err
}

func (s *callerStores) ActingStore(_ context.Context, accountID ids.AccountID, c seller.Capability) (seller.Store, error) {
	s.acted = append(s.acted, c)
	return seller.Store{StoreID: idfixture.Store(idfixture.Number(accountID.UUID()) + 300)}, s.err
}

func declaredCtx(access Access) context.Context {
	ctx := WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(9)})
	ctx = WithSession(ctx, Session{})
	return WithAccess(ctx, "/x.XAppService/Do", access)
}

func callerAsks(c Caller) map[CallerIdentity]func(context.Context) error {
	return map[CallerIdentity]func(context.Context) error{
		CallerAccount:       func(ctx context.Context) error { _, err := c.Account(ctx); return err },
		CallerSession:       func(ctx context.Context) error { _, err := c.Session(ctx); return err },
		CallerBuyer:         func(ctx context.Context) error { _, err := c.Buyer(ctx); return err },
		CallerStore:         func(ctx context.Context) error { _, err := c.Store(ctx); return err },
		CallerStoreOptional: func(ctx context.Context) error { _, _, err := c.OptionalStore(ctx); return err },
	}
}

func TestCallerRefusesAnIdentityThatWasNotDeclared(t *testing.T) {
	stores := &callerStores{}
	buyers := &callerBuyers{}
	for wanted, ask := range callerAsks(NewCaller(buyers, stores)) {
		if err := ask(declaredCtx(Access{Identities: wanted, Seller: Exempt("x")})); err != nil {
			t.Errorf("宣告了 %d 卻拿不到：%v", wanted, err)
		}
		before := len(buyers.accounts) + len(stores.acted) + stores.looked
		err := ask(declaredCtx(Access{Identities: AllCallerIdentities &^ wanted, Seller: Exempt("x")}))
		if err == nil || apperr.KindOf(err) != apperr.KindInternal || !strings.Contains(err.Error(), "要了宣告以外的身分") {
			t.Errorf("沒宣告 %d：%v，要回內部錯誤", wanted, err)
		}
		if after := len(buyers.accounts) + len(stores.acted) + stores.looked; after != before {
			t.Errorf("沒宣告 %d 卻查了模組", wanted)
		}
	}
}

func TestCallerRefusesAContextWithoutADeclaration(t *testing.T) {
	c := NewCaller(&callerBuyers{}, &callerStores{})
	ctx := WithSession(WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(9)}), Session{})
	asks := callerAsks(c)
	asks[0] = func(ctx context.Context) error { _, _, err := c.Viewer(ctx); return err }
	for wanted, ask := range asks {
		if err := ask(ctx); err == nil || apperr.KindOf(err) != apperr.KindInternal {
			t.Errorf("沒有宣告時要 %d：%v", wanted, err)
		}
	}
}

func TestCallerRefusesAStoreLookupWithoutASellerDeclaration(t *testing.T) {
	stores := &callerStores{}
	c := NewCaller(&callerBuyers{}, stores)
	ctx := WithPrincipal(declaredCtx(Access{Identities: CallerStore | CallerStoreOptional}), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(9)})
	asks := callerAsks(c)
	for _, wanted := range []CallerIdentity{CallerStore, CallerStoreOptional} {
		if err := asks[wanted](ctx); err == nil || apperr.KindOf(err) != apperr.KindInternal || !strings.Contains(err.Error(), "沒有賣家能力宣告或豁免") {
			t.Errorf("沒有賣家宣告時要 %d：%v", wanted, err)
		}
	}
	if stores.looked != 0 || len(stores.acted) != 0 {
		t.Errorf("沒有賣家宣告卻查了店家：looked=%d acted=%v", stores.looked, stores.acted)
	}
}

func TestCallerChecksTheCapabilityOnlyWhereTheDeclarationSaysSo(t *testing.T) {
	for name, c := range map[string]struct {
		access SellerAccess
		acted  int
	}{
		"解析器": {AtResolver(seller.CapMarketing), 1},
		"攔截器": {AtInterceptor(seller.CapMarketing), 1},
		"模組":  {InModule(seller.CapMarketing), 0},
		"豁免":  {Exempt("x"), 0},
	} {
		stores := &callerStores{}
		ctx := declaredCtx(Access{Identities: CallerStore, Seller: c.access})
		if _, err := NewCaller(&callerBuyers{}, stores).StoreOf(ctx, idfixture.Account(1)); err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		if len(stores.acted) != c.acted || stores.looked != 1-c.acted {
			t.Errorf("%s：looked=%d acted=%v", name, stores.looked, stores.acted)
		}
	}
}

func TestCallerResolvesTheGivenAccount(t *testing.T) {
	stores := &callerStores{}
	c := NewCaller(&callerBuyers{}, stores)
	ctx := declaredCtx(Access{Identities: CallerBuyer | CallerStore, Seller: Exempt("x")})
	if id, err := c.BuyerOf(ctx, idfixture.Account(1)); err != nil || id != idfixture.Buyer(101) {
		t.Errorf("BuyerOf = %s %v", id, err)
	}
	if st, err := c.StoreOf(ctx, idfixture.Account(1)); err != nil || st.StoreID != idfixture.Store(201) || len(stores.acted) != 0 {
		t.Errorf("StoreOf = %+v %v %v", st, err, stores.acted)
	}
	acting := declaredCtx(Access{Identities: CallerStore, Seller: AtResolver(seller.CapMarketing)})
	if st, err := c.Store(acting); err != nil || st.StoreID != idfixture.Store(309) || len(stores.acted) != 1 || stores.acted[0] != seller.CapMarketing {
		t.Errorf("宣告了能力的 Store = %+v %v %v", st, err, stores.acted)
	}
}

func TestOptionalStoreOnlyForgivesAMissingStore(t *testing.T) {
	ctx := declaredCtx(Access{Identities: CallerStoreOptional, Seller: Exempt("x")})
	missing := apperr.DeveloperOnly(apperr.KindNotFound, "no store")
	if _, ok, err := NewCaller(nil, &callerStores{err: missing}).OptionalStore(ctx); ok || err != nil {
		t.Errorf("沒有店：%v %v", ok, err)
	}
	broken := errors.New("database down")
	if _, ok, err := NewCaller(nil, &callerStores{err: broken}).OptionalStore(ctx); ok || !errors.Is(err, broken) {
		t.Errorf("查店失敗：%v %v", ok, err)
	}
	must := declaredCtx(Access{Identities: CallerStore, Seller: Exempt("x")})
	if _, err := NewCaller(nil, &callerStores{err: missing}).Store(must); !errors.Is(err, missing) {
		t.Errorf("必須有店：%v", err)
	}
}

func TestViewerIsOnlyAnAccount(t *testing.T) {
	c := NewCaller(nil, nil)
	readable := Access{ViewerReadable: true}
	for name, tc := range map[string]struct {
		ctx  context.Context
		want bool
	}{
		"訪客":  {WithAccess(context.Background(), "p", readable), false},
		"管理員": {WithAccess(WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(1)}), "p", readable), false},
		"帳號":  {declaredCtx(readable), true},
	} {
		if _, ok, err := c.Viewer(tc.ctx); err != nil || ok != tc.want {
			t.Errorf("%s：%v %v", name, ok, err)
		}
	}
	if _, _, err := c.Viewer(declaredCtx(Access{Identities: AllCallerIdentities})); err == nil {
		t.Error("沒有宣告可讀登入者卻讀得到")
	}
}

func TestAccessInterceptorPutsOnlyTheCalledDeclarationInTheContext(t *testing.T) {
	const declared, undeclared = "/x.v1.XPublicService/Declared", "/x.v1.XPublicService/Undeclared"
	var got []Access
	handle := func(ctx context.Context, _ *connect.Request[emptypb.Empty]) (*connect.Response[emptypb.Empty], error) {
		d, err := accessFrom(ctx)
		if err != nil {
			return nil, err
		}
		got = append(got, d.access)
		return connect.NewResponse(&emptypb.Empty{}), nil
	}
	interceptor := connect.WithInterceptors(NewInterceptor(slog.New(slog.DiscardHandler)), NewAccessInterceptor(map[string]Access{declared: {Identities: CallerBuyer}}))
	mux := http.NewServeMux()
	for _, p := range []string{declared, undeclared} {
		mux.Handle(p, connect.NewUnaryHandler(p, handle, interceptor))
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	call := func(p string) error {
		_, err := connect.NewClient[emptypb.Empty, emptypb.Empty](srv.Client(), srv.URL+p).CallUnary(t.Context(), connect.NewRequest(&emptypb.Empty{}))
		return err
	}
	if err := call(declared); err != nil {
		t.Fatal(err)
	}
	if err := call(undeclared); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("沒有宣告的方法：%v", err)
	}
	if len(got) != 1 || got[0].Identities != CallerBuyer {
		t.Errorf("handler 看到的宣告 = %+v", got)
	}
}
