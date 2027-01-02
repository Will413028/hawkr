package httpapi

import (
	"context"

	"connectrpc.com/connect"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type buyerRestrictionRule int

const (
	restrictedBuyerBlocked buyerRestrictionRule = iota + 1

	restrictedBuyerAllowed

	restrictedBuyerCheckedByModule
)

func (r buyerRestrictionRule) valid() bool {
	return r == restrictedBuyerBlocked || r == restrictedBuyerAllowed || r == restrictedBuyerCheckedByModule
}

type buyerRestrictions interface {
	RequireAccountUnrestricted(ctx context.Context, accountID ids.AccountID) error
}

type buyerRestrictionInterceptor struct {
	buyers buyerRestrictions
}

func (i buyerRestrictionInterceptor) check(ctx context.Context, procedure string) error {
	if customerProcedures[procedure].restriction != restrictedBuyerBlocked {
		return nil
	}
	p, ok := rpc.PrincipalFrom(ctx)
	if !ok || p.Kind != identity.PrincipalAccount {
		return nil
	}
	return i.buyers.RequireAccountUnrestricted(ctx, p.AccountID)
}

func (i buyerRestrictionInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		if err := i.check(ctx, req.Spec().Procedure); err != nil {
			return nil, err
		}
		return next(ctx, req)
	}
}

func (i buyerRestrictionInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (i buyerRestrictionInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		if err := i.check(ctx, conn.Spec().Procedure); err != nil {
			return err
		}
		return next(ctx, conn)
	}
}
