package calleridentity

import "context"

type Identity struct {
	AccountID       int64
	IsAdmin         bool
	BuyerID         int64
	StoreID         int64
	SellerSuspended string
}

type key struct{}

func With(ctx context.Context, id Identity) context.Context { return context.WithValue(ctx, key{}, id) }

func From(ctx context.Context) (Identity, bool) { id, ok := ctx.Value(key{}).(Identity); return id, ok }
