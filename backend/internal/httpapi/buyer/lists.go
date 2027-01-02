package buyer

import (
	"context"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/buyer/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/buyer/v1/buyerv1connect"
	catalogpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	model "github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Ports struct {
	Products Products

	Skus     Skus
	Restocks Restocks
	Stores   Stores
	Orders   Orders
	CRM      CRM

	Followed FollowedProducts
}

type listModule interface {
	ListFavorites(context.Context, model.ProductListInput) (model.ProductPage, error)
	FavoriteCount(context.Context, ids.BuyerID) (int64, error)
	CheckFavorite(context.Context, ids.BuyerID, ids.ProductID) (bool, error)
	BatchCheckFavorites(context.Context, ids.BuyerID, []ids.ProductID) (map[ids.ProductID]bool, error)
	AddFavorite(context.Context, ids.BuyerID, ids.ProductID) error
	RemoveFavorite(context.Context, ids.BuyerID, ids.ProductID) error
	ListFollows(context.Context, model.ListInput) (model.Page, error)
	FollowCount(context.Context, ids.BuyerID) (int64, error)
	CheckFollow(context.Context, ids.BuyerID, ids.StoreID) (bool, error)
	BatchCheckFollows(context.Context, ids.BuyerID, []ids.StoreID) (map[ids.StoreID]bool, error)
	Follow(context.Context, ids.BuyerID, ids.StoreID) error
	Unfollow(context.Context, ids.BuyerID, ids.StoreID) error
	ListVisits(context.Context, model.ProductListInput) (model.ProductPage, error)
	RecordVisit(context.Context, ids.BuyerID, ids.ProductID) error
	ClearVisits(context.Context, ids.BuyerID) error
}

func (h *App) lists() listModule { return h.m }

func encodeCursor[C any](scope string, c *C) string {
	if c == nil {
		return ""
	}
	return rpc.TokenFor(scope, c)
}

func (h *App) storeCards(ctx context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]*commonpb.StoreCard, error) {
	cards, err := h.ports.Stores.StoreCards(ctx, storeIDs)
	if err != nil {
		return nil, apperr.WithCause(apperr.ForUser(apperr.KindUnavailable, text.CommonStoreUnavailable(uitext.LocaleFrom(ctx))), err)
	}
	out := make(map[ids.StoreID]*commonpb.StoreCard, len(cards))
	cardIDs := make([]ids.StoreID, len(cards))
	rated := make([]*commonpb.StoreCard, len(cards))
	for i, c := range cards {
		if rated[i], err = httpseller.ToStoreCard(h.images, c); err != nil {
			return nil, err
		}
		out[c.StoreID], cardIDs[i] = rated[i], c.StoreID
	}
	h.stats.RateCards(ctx, cardIDs, rated)
	return out, nil
}

func itemIDs(items []model.Item) []ids.StoreID {
	out := make([]ids.StoreID, len(items))
	for i, item := range items {
		out[i] = item.ID
	}
	return out
}

func productIDs(items []model.ProductItem) []ids.ProductID {
	out := make([]ids.ProductID, len(items))
	for i, item := range items {
		out[i] = item.ID
	}
	return out
}

func (h *App) productCards(ctx context.Context, buyerID ids.BuyerID, items []model.ProductItem, includeInactive bool) (map[ids.ProductID]*pb.ProductCard, error) {
	productIDs := productIDs(items)
	products, err := h.ports.Products.Cards(ctx, productIDs, includeInactive)
	if err != nil {
		return nil, apperr.ForUser(apperr.KindUnavailable, text.CommonProductsUnavailable(uitext.LocaleFrom(ctx)))
	}
	storeSet := map[ids.StoreID]bool{}
	for _, p := range products {
		if !p.Visible {
			continue
		}
		if p.StoreID.IsZero() {
			return nil, apperr.DeveloperOnly(apperr.KindUnavailable, "the store data of a product is incomplete")
		}
		storeSet[p.StoreID] = true
	}
	storeIDs := make([]ids.StoreID, 0, len(storeSet))
	for id := range storeSet {
		storeIDs = append(storeIDs, id)
	}
	stores, err := h.storeCards(ctx, storeIDs)
	if err != nil {
		return nil, err
	}
	restock, err := h.ports.Restocks.BatchCheckRestock(ctx, buyerID, productIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[ids.ProductID]*pb.ProductCard, len(productIDs))
	for _, id := range productIDs {
		card := &pb.ProductCard{Id: id.String()}
		p, exists := products[id]
		if !exists {
			card.Deleted = true
			out[id] = card
			continue
		}
		if !p.Visible {
			out[id] = card
			continue
		}
		card.Visible = true
		store := stores[p.StoreID]
		if err := rpc.ObjectKey(p.ImageKey); err != nil {
			return nil, err
		}
		card.Name, card.Image, card.StoreId, card.Store = p.Name, h.images.Image(p.ImageKey), p.StoreID.String(), store
		amounts := rpc.NewAmounts(p.Currency)
		card.MinPrice, card.MaxPrice, card.Rating = amounts.Of(p.MinPrice), amounts.Of(p.MaxPrice), p.Rating
		if err := amounts.Err(); err != nil {
			return nil, err
		}
		card.Availability = rpc.EnumToProto[catalogpb.ProductAvailability](p.Availability)
		card.RestockSubscribed = restock[id]
		out[id] = card
	}
	return out, nil
}

func size32(n int64) (int32, error) {
	if n < 0 || n > int64(^uint32(0)>>1) {
		return 0, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the list total exceeds the range of the API contract")
	}
	return int32(n), nil
}

func (h *App) ListFavorites(ctx context.Context, req *connect.Request[pb.ListFavoritesRequest]) (*connect.Response[pb.ListFavoritesResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	s := rpc.PageScope(buyerv1connect.BuyerAppServiceListFavoritesProcedure, buyerID)
	after, err := rpc.ValidCursor[model.ProductCursor](s, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.lists().ListFavorites(ctx, model.ProductListInput{BuyerID: buyerID, PageSize: req.Msg.GetPageSize(), After: after})
	if err != nil {
		return nil, err
	}
	cards, err := h.productCards(ctx, buyerID, page.Items, true)
	if err != nil {
		return nil, err
	}
	count, err := h.lists().FavoriteCount(ctx, buyerID)
	if err != nil {
		return nil, err
	}
	total, err := size32(count)
	if err != nil {
		return nil, err
	}
	out := &pb.ListFavoritesResponse{Favorites: make([]*pb.Favorite, len(page.Items)), NextPageToken: encodeCursor(s, page.Next), TotalSize: total}
	for i, item := range page.Items {
		out.Favorites[i] = &pb.Favorite{Product: cards[item.ID], CreateTime: timestamppb.New(item.Time)}
	}
	return connect.NewResponse(out), nil
}

func (h *App) CheckFavorite(ctx context.Context, req *connect.Request[pb.CheckFavoriteRequest]) (*connect.Response[pb.CheckFavoriteResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.ProductID]("product_id", req.Msg.GetProductId())
	if err != nil {
		return nil, err
	}
	yes, err := h.lists().CheckFavorite(ctx, buyerID, id)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.CheckFavoriteResponse{Favorited: yes}), nil
}

func batchIDs(values []string, field string) ([]ids.StoreID, error) {
	out := make([]ids.StoreID, len(values))
	for i, value := range values {
		id, err := rpc.ParseEntityID[ids.StoreID](field, value)
		if err != nil {
			return nil, err
		}
		out[i] = id
	}
	return out, nil
}

func batchUUIDs(values []string, field string) ([]ids.ProductID, error) {
	productIDs := make([]ids.ProductID, len(values))
	for i, value := range values {
		id, err := rpc.ParseEntityUUID[ids.ProductID](field, value)
		if err != nil {
			return nil, err
		}
		productIDs[i] = id
	}
	return productIDs, nil
}

func (h *App) BatchCheckFavorites(ctx context.Context, req *connect.Request[pb.BatchCheckFavoritesRequest]) (*connect.Response[pb.BatchCheckFavoritesResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	productIDs, err := batchUUIDs(req.Msg.GetProductIds(), "product_ids")
	if err != nil {
		return nil, err
	}
	checked, err := h.lists().BatchCheckFavorites(ctx, buyerID, productIDs)
	if err != nil {
		return nil, err
	}
	out := &pb.BatchCheckFavoritesResponse{}
	for i, id := range productIDs {
		if checked[id] {
			out.FavoritedProductIds = append(out.FavoritedProductIds, req.Msg.ProductIds[i])
		}
	}
	return connect.NewResponse(out), nil
}

func (h *App) AddFavorite(ctx context.Context, req *connect.Request[pb.AddFavoriteRequest]) (*connect.Response[pb.AddFavoriteResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.ProductID]("product_id", req.Msg.GetProductId())
	if err != nil {
		return nil, err
	}
	if err := h.lists().AddFavorite(ctx, buyerID, id); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.AddFavoriteResponse{}), nil
}

func (h *App) RemoveFavorite(ctx context.Context, req *connect.Request[pb.RemoveFavoriteRequest]) (*connect.Response[pb.RemoveFavoriteResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.ProductID]("product_id", req.Msg.GetProductId())
	if err != nil {
		return nil, err
	}
	if err := h.lists().RemoveFavorite(ctx, buyerID, id); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.RemoveFavoriteResponse{}), nil
}

func (h *App) ListFollows(ctx context.Context, req *connect.Request[pb.ListFollowsRequest]) (*connect.Response[pb.ListFollowsResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	s := rpc.PageScope(buyerv1connect.BuyerAppServiceListFollowsProcedure, buyerID)
	after, err := rpc.ValidCursor[model.Cursor](s, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.lists().ListFollows(ctx, model.ListInput{BuyerID: buyerID, PageSize: req.Msg.GetPageSize(), After: after})
	if err != nil {
		return nil, err
	}
	stores, err := h.storeCards(ctx, itemIDs(page.Items))
	if err != nil {
		return nil, err
	}
	count, err := h.lists().FollowCount(ctx, buyerID)
	if err != nil {
		return nil, err
	}
	total, err := size32(count)
	if err != nil {
		return nil, err
	}
	out := &pb.ListFollowsResponse{Follows: make([]*pb.Follow, len(page.Items)), NextPageToken: encodeCursor(s, page.Next), TotalSize: total}
	for i, item := range page.Items {
		out.Follows[i] = &pb.Follow{StoreId: item.ID.String(), Store: stores[item.ID], CreateTime: timestamppb.New(item.Time)}
	}
	return connect.NewResponse(out), nil
}

func (h *App) CheckFollow(ctx context.Context, req *connect.Request[pb.CheckFollowRequest]) (*connect.Response[pb.CheckFollowResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityID[ids.StoreID]("store_id", req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	yes, err := h.lists().CheckFollow(ctx, buyerID, id)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.CheckFollowResponse{Following: yes}), nil
}

func (h *App) BatchCheckFollows(ctx context.Context, req *connect.Request[pb.BatchCheckFollowsRequest]) (*connect.Response[pb.BatchCheckFollowsResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	ids, err := batchIDs(req.Msg.GetStoreIds(), "store_ids")
	if err != nil {
		return nil, err
	}
	checked, err := h.lists().BatchCheckFollows(ctx, buyerID, ids)
	if err != nil {
		return nil, err
	}
	out := &pb.BatchCheckFollowsResponse{}
	for i, id := range ids {
		if checked[id] {
			out.FollowedStoreIds = append(out.FollowedStoreIds, req.Msg.StoreIds[i])
		}
	}
	return connect.NewResponse(out), nil
}

func (h *App) FollowStore(ctx context.Context, req *connect.Request[pb.FollowStoreRequest]) (*connect.Response[pb.FollowStoreResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityID[ids.StoreID]("store_id", req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	public, err := h.ports.Stores.PublicStores(ctx, []ids.StoreID{id})
	if err != nil {
		return nil, apperr.ForUser(apperr.KindUnavailable, text.BuyerStoreLookupUnavailable(uitext.LocaleFrom(ctx)))
	}
	if len(public) == 0 {
		return nil, apperr.ForUser(apperr.KindNotFound, text.BuyerPublicStoreNotFound(uitext.LocaleFrom(ctx)))
	}
	account, err := h.callers.Account(ctx)
	if err != nil {
		return nil, err
	}
	if public[0].AccountID == account.AccountID {
		return nil, apperr.ForUser(apperr.KindInvalidInput, text.BuyerFollowOwnStore(uitext.LocaleFrom(ctx)))
	}
	if err := h.lists().Follow(ctx, buyerID, id); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.FollowStoreResponse{}), nil
}

func (h *App) UnfollowStore(ctx context.Context, req *connect.Request[pb.UnfollowStoreRequest]) (*connect.Response[pb.UnfollowStoreResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityID[ids.StoreID]("store_id", req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	if err := h.lists().Unfollow(ctx, buyerID, id); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.UnfollowStoreResponse{}), nil
}

func (h *App) ListVisits(ctx context.Context, req *connect.Request[pb.ListVisitsRequest]) (*connect.Response[pb.ListVisitsResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	s := rpc.PageScope(buyerv1connect.BuyerAppServiceListVisitsProcedure, buyerID)
	after, err := rpc.ValidCursor[model.ProductCursor](s, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.lists().ListVisits(ctx, model.ProductListInput{BuyerID: buyerID, PageSize: req.Msg.GetPageSize(), After: after})
	if err != nil {
		return nil, err
	}
	cards, err := h.productCards(ctx, buyerID, page.Items, true)
	if err != nil {
		return nil, err
	}
	out := &pb.ListVisitsResponse{Visits: make([]*pb.Visit, len(page.Items)), NextPageToken: encodeCursor(s, page.Next)}
	for i, item := range page.Items {
		out.Visits[i] = &pb.Visit{Product: cards[item.ID], VisitTime: timestamppb.New(item.Time)}
	}
	return connect.NewResponse(out), nil
}

func (h *App) RecordVisit(ctx context.Context, req *connect.Request[pb.RecordVisitRequest]) (*connect.Response[pb.RecordVisitResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.ProductID]("product_id", req.Msg.GetProductId())
	if err != nil {
		return nil, err
	}
	if err := h.lists().RecordVisit(ctx, buyerID, id); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.RecordVisitResponse{}), nil
}

func (h *App) ClearVisits(ctx context.Context, _ *connect.Request[pb.ClearVisitsRequest]) (*connect.Response[pb.ClearVisitsResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.lists().ClearVisits(ctx, buyerID); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.ClearVisitsResponse{}), nil
}

func (h *App) ListRestockSubscriptions(ctx context.Context, req *connect.Request[pb.ListRestockSubscriptionsRequest]) (*connect.Response[pb.ListRestockSubscriptionsResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	s := rpc.PageScope(buyerv1connect.BuyerAppServiceListRestockSubscriptionsProcedure, buyerID)
	after, err := rpc.ValidCursor[catalog.RestockCursor](s, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.ports.Restocks.ListRestock(ctx, catalog.RestockListInput{BuyerID: buyerID, PageSize: req.Msg.GetPageSize(), After: after})
	if err != nil {
		return nil, err
	}
	items := make([]model.ProductItem, len(page.Items))
	for i, item := range page.Items {
		items[i] = model.ProductItem{ID: item.ProductID, Time: item.CreatedAt}
	}
	cards, err := h.productCards(ctx, buyerID, items, true)
	if err != nil {
		return nil, err
	}
	out := &pb.ListRestockSubscriptionsResponse{RestockSubscriptions: make([]*pb.RestockSubscription, len(items)), NextPageToken: encodeCursor(s, page.Next)}
	for i, item := range page.Items {
		out.RestockSubscriptions[i] = &pb.RestockSubscription{Product: cards[item.ProductID], CreateTime: timestamppb.New(item.CreatedAt), SkuId: item.SKUID.String()}
	}
	return connect.NewResponse(out), nil
}

func (h *App) SubscribeRestock(ctx context.Context, req *connect.Request[pb.SubscribeRestockRequest]) (*connect.Response[pb.SubscribeRestockResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	productID, err := rpc.ParseEntityUUID[ids.ProductID]("product_id", req.Msg.GetProductId())
	if err != nil {
		return nil, err
	}
	skuID, err := rpc.ParseEntityUUID[ids.SkuID]("sku_id", req.Msg.GetSkuId())
	if err != nil {
		return nil, err
	}
	sku, found, err := h.ports.Skus.RestockSku(ctx, skuID)
	if err != nil {
		return nil, apperr.ForUser(apperr.KindUnavailable, text.CommonProductsUnavailable(uitext.LocaleFrom(ctx)))
	}
	if !found || sku.ProductID != productID {
		return nil, apperr.ForUser(apperr.KindNotFound, text.BuyerSkuNotFound(uitext.LocaleFrom(ctx)))
	}
	if sku.Availability == catalog.AvailabilityDiscontinued {
		return nil, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "restock notifications are not accepted for a discontinued product").WithReason(apperr.ReasonRestockProductDiscontinued)
	}
	if sku.Availability == catalog.AvailabilityInStock {
		return nil, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the sku is in stock, so a restock notification is not needed").WithReason(apperr.ReasonRestockSKUInStock)
	}
	if err := h.ports.Restocks.SubscribeRestock(ctx, buyerID, productID, skuID); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.SubscribeRestockResponse{}), nil
}

func (h *App) UnsubscribeRestock(ctx context.Context, req *connect.Request[pb.UnsubscribeRestockRequest]) (*connect.Response[pb.UnsubscribeRestockResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	skuID, err := rpc.ParseEntityUUID[ids.SkuID]("sku_id", req.Msg.GetSkuId())
	if err != nil {
		return nil, err
	}
	if err := h.ports.Restocks.UnsubscribeRestock(ctx, buyerID, skuID); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.UnsubscribeRestockResponse{}), nil
}
