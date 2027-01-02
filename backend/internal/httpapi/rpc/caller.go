package rpc

import (
	"context"
	"fmt"

	"connectrpc.com/connect"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type CallerIdentity uint8

const (
	CallerAccount CallerIdentity = 1 << iota
	CallerSession
	CallerBuyer
	CallerStore
	CallerStoreOptional
)

const AllCallerIdentities = CallerAccount | CallerSession | CallerBuyer | CallerStore | CallerStoreOptional

type Access struct {
	Identities     CallerIdentity
	ViewerReadable bool
	Seller         SellerAccess
}

type accessKey struct{}

type declaredAccess struct {
	procedure string
	access    Access
}

func WithAccess(ctx context.Context, procedure string, access Access) context.Context {
	return context.WithValue(ctx, accessKey{}, declaredAccess{procedure: procedure, access: access})
}

func accessFrom(ctx context.Context) (declaredAccess, error) {
	d, ok := ctx.Value(accessKey{}).(declaredAccess)
	if !ok {
		return declaredAccess{}, fmt.Errorf("httpapi/rpc：ctx 裡沒有呼叫者宣告，放宣告的 interceptor 沒有掛上")
	}
	return d, nil
}

func requireDeclared(ctx context.Context, want CallerIdentity, name string) (declaredAccess, error) {
	d, err := accessFrom(ctx)
	if err != nil {
		return d, err
	}
	if d.access.Identities&want == 0 {
		return d, fmt.Errorf("httpapi/rpc：%s 要了宣告以外的身分：%s", d.procedure, name)
	}
	return d, nil
}

type CallerStores interface {
	CurrentStore(ctx context.Context, accountID ids.AccountID) (seller.Store, error)
	ActingStore(ctx context.Context, accountID ids.AccountID, c seller.Capability) (seller.Store, error)
}

type Caller struct {
	buyers BuyerLookup
	stores CallerStores
}

func NewCaller(buyers BuyerLookup, stores CallerStores) Caller {
	return Caller{buyers: buyers, stores: stores}
}

func (c Caller) Account(ctx context.Context) (identity.Principal, error) {
	if _, err := requireDeclared(ctx, CallerAccount, "帳號"); err != nil {
		return identity.Principal{}, err
	}
	return RequireAccount(ctx)
}

func (c Caller) Viewer(ctx context.Context) (identity.Principal, bool, error) {
	d, err := accessFrom(ctx)
	if err != nil {
		return identity.Principal{}, false, err
	}
	if !d.access.ViewerReadable {
		return identity.Principal{}, false, fmt.Errorf("httpapi/rpc：%s 沒有宣告可讀登入者", d.procedure)
	}
	p, ok := PrincipalFrom(ctx)
	if !ok || p.Kind != identity.PrincipalAccount {
		return identity.Principal{}, false, nil
	}
	return p, true, nil
}

func (c Caller) Session(ctx context.Context) (Session, error) {
	d, err := requireDeclared(ctx, CallerSession, "session")
	if err != nil {
		return Session{}, err
	}
	s, ok := SessionFrom(ctx)
	if !ok {
		return Session{}, fmt.Errorf("httpapi/rpc：%s 沒有 session，入口的中介層沒有掛上", d.procedure)
	}
	return s, nil
}

func (c Caller) Buyer(ctx context.Context) (ids.BuyerID, error) {
	if _, err := requireDeclared(ctx, CallerBuyer, "買家"); err != nil {
		return ids.BuyerID{}, err
	}
	p, err := RequireAccount(ctx)
	if err != nil {
		return ids.BuyerID{}, err
	}
	return c.BuyerOf(ctx, p.AccountID)
}

func (c Caller) BuyerOf(ctx context.Context, accountID ids.AccountID) (ids.BuyerID, error) {
	if _, err := requireDeclared(ctx, CallerBuyer, "買家"); err != nil {
		return ids.BuyerID{}, err
	}
	id, err := c.buyers.CurrentBuyerID(ctx, accountID)
	if err != nil {
		return ids.BuyerID{}, BuyerInvariant(accountID, err)
	}
	return id, nil
}

func (c Caller) Store(ctx context.Context) (seller.Store, error) {
	if _, err := requireDeclared(ctx, CallerStore, "店家"); err != nil {
		return seller.Store{}, err
	}
	p, err := RequireAccount(ctx)
	if err != nil {
		return seller.Store{}, err
	}
	return c.StoreOf(ctx, p.AccountID)
}

func (c Caller) StoreOf(ctx context.Context, accountID ids.AccountID) (seller.Store, error) {
	d, err := requireDeclared(ctx, CallerStore, "店家")
	if err != nil {
		return seller.Store{}, err
	}
	return c.lookupStore(ctx, accountID, d)
}

func (c Caller) OptionalStore(ctx context.Context) (seller.Store, bool, error) {
	if _, err := requireDeclared(ctx, CallerStoreOptional, "可以沒有的店家"); err != nil {
		return seller.Store{}, false, err
	}
	p, err := RequireAccount(ctx)
	if err != nil {
		return seller.Store{}, false, err
	}
	return c.OptionalStoreOf(ctx, p.AccountID)
}

func (c Caller) OptionalStoreOf(ctx context.Context, accountID ids.AccountID) (seller.Store, bool, error) {
	d, err := requireDeclared(ctx, CallerStoreOptional, "可以沒有的店家")
	if err != nil {
		return seller.Store{}, false, err
	}
	st, err := c.lookupStore(ctx, accountID, d)
	if apperr.KindOf(err) == apperr.KindNotFound {
		return seller.Store{}, false, nil
	}
	if err != nil {
		return seller.Store{}, false, err
	}
	return st, true, nil
}

func (c Caller) lookupStore(ctx context.Context, accountID ids.AccountID, d declaredAccess) (seller.Store, error) {
	a := d.access.Seller
	if !a.Declared() {
		return seller.Store{}, fmt.Errorf("httpapi/rpc：%s 查了店家，卻沒有賣家能力宣告或豁免", d.procedure)
	}
	if a.Exemption != "" || a.Site == CheckedByModule {
		return c.stores.CurrentStore(ctx, accountID)
	}
	return c.stores.ActingStore(ctx, accountID, a.Capability)
}

func NewAccessInterceptor(table map[string]Access) connect.Interceptor {
	return accessInterceptor{table: table}
}

type accessInterceptor struct {
	table map[string]Access
}

func (i accessInterceptor) declare(ctx context.Context, procedure string) (context.Context, error) {
	if audience, ok := AudienceOf(procedure); ok && audience == AudienceAdmin {
		return ctx, nil
	}
	access, ok := i.table[procedure]
	if !ok {
		return ctx, DeveloperError(connect.CodePermissionDenied, "this method has no access declaration")
	}
	return WithAccess(ctx, procedure, access), nil
}

func (i accessInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		ctx, err := i.declare(ctx, req.Spec().Procedure)
		if err != nil {
			return nil, err
		}
		return next(ctx, req)
	}
}

func (i accessInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (i accessInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		ctx, err := i.declare(ctx, conn.Spec().Procedure)
		if err != nil {
			return err
		}
		return next(ctx, conn)
	}
}
