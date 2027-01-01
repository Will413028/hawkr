package buyer

import (
	"context"
	"time"
	"uuid"

	"connectrpc.com/connect"

	httpcatalog "github.com/Will413028/hawkr/backend/internal/httpapi/catalog"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/buyer/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/buyer/v1/buyerv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type FollowedProducts struct {
	Follows interface {
		FollowedStoreIDs(ctx context.Context, buyerID ids.BuyerID) ([]uuid.UUID, error)
	}
	Catalog interface {
		ListPublicProductsOfStores(ctx context.Context, at time.Time, storeIDs []uuid.UUID, after *catalog.ListCursor, size int32) (catalog.ProductPage, error)
	}
	Cards *httpcatalog.Presenter

	Now func() time.Time
}

func (f FollowedProducts) Complete() bool {
	return f.Follows != nil && f.Catalog != nil && f.Cards != nil && f.Now != nil
}

var errFollowedNotWired = rpc.ConnectError(context.Background(), rpc.DeveloperError(connect.CodeUnimplemented, "buyer: ListFollowedStoreProducts is not wired yet"))

func (a *App) ListFollowedStoreProducts(ctx context.Context, req *connect.Request[pb.ListFollowedStoreProductsRequest]) (*connect.Response[pb.ListFollowedStoreProductsResponse], error) {
	f := a.ports.Followed
	if !f.Complete() {
		return nil, errFollowedNotWired
	}
	buyerID, err := a.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	if msg.GetPageSize() < 0 {
		return nil, rpc.WithFieldPaths(apperr.DeveloperOnly(apperr.KindInvalidInput, "page_size must not be negative").On("page_size"), rpc.FieldPaths{"page_size": "page_size"})
	}
	scope := rpc.PageScope(buyerv1connect.BuyerAppServiceListFollowedStoreProductsProcedure, buyerID)
	after, err := httpcatalog.DecodeCursor(scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	stores, err := f.Follows.FollowedStoreIDs(ctx, buyerID)
	if err != nil {
		return nil, err
	}
	page, err := f.Catalog.ListPublicProductsOfStores(ctx, f.Now(), stores, after, msg.GetPageSize())
	if err != nil {
		return nil, err
	}
	products, err := f.Cards.Summaries(ctx, page.Items)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.ListFollowedStoreProductsResponse{Products: products, NextPageToken: httpcatalog.NextToken(scope, page.Next)}), nil
}
