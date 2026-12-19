package catalog

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1/catalogv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Public struct {
	m   PublicModule
	p   *Presenter
	now func() time.Time
}

var _ catalogv1alpha1connect.CatalogPublicServiceHandler = (*Public)(nil)

func NewPublic(m PublicModule, p *Presenter, now func() time.Time) (*Public, error) {
	switch {
	case m == nil:
		return nil, fmt.Errorf("httpapi/catalog：需要 catalog 模組")
	case p == nil:
		return nil, fmt.Errorf("httpapi/catalog：需要 Presenter")
	case now == nil:
		return nil, fmt.Errorf("httpapi/catalog：需要 clock")
	}
	return &Public{m: m, p: p, now: now}, nil
}

func (h *Public) ListProducts(ctx context.Context, req *connect.Request[pb.ListProductsRequest]) (*connect.Response[pb.ListProductsResponse], error) {
	msg := req.Msg
	if err := checkPageSize(msg.GetPageSize()); err != nil {
		return nil, err
	}
	if msg.GetSort() == pb.ProductSort_PRODUCT_SORT_RELEVANCE {
		return nil, fieldError("sort", "商品列表不接受相關度排序")
	}
	if msg.GetCollectionId() != "" {
		return h.listCollection(ctx, msg)
	}
	f, parts, err := publicFilter(msg.GetFilter())
	if err != nil {
		return nil, err
	}
	scope := rpc.FilterScope(catalogv1alpha1connect.CatalogPublicServiceListProductsProcedure, append(parts, msg.GetSort().String())...)
	after, err := decodeCursor(scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	sort := rpc.EnumFromProto[catalog.ProductSort](msg.GetSort())
	page, err := h.m.ListPublicProducts(ctx, h.now(), f, sort, after, msg.GetPageSize())
	if err != nil {
		return nil, failure(ctx, err, publicListPaths)
	}
	products, err := h.p.Summaries(ctx, page.Items)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.ListProductsResponse{Products: products, NextPageToken: nextToken(scope, page.Next), PriceFilterCurrencyCode: buyerCurrency()}), nil
}

func (h *Public) SearchProducts(ctx context.Context, req *connect.Request[pb.SearchProductsRequest]) (*connect.Response[pb.SearchProductsResponse], error) {
	msg := req.Msg
	if err := checkPageSize(msg.GetPageSize()); err != nil {
		return nil, err
	}
	query := normalizeQuery(msg.GetQuery())
	if query == "" {
		return nil, fieldError("query", "請輸入搜尋關鍵字")
	}
	if err := tooLong("query", query, maxSearchRunes); err != nil {
		return nil, err
	}
	f, parts, err := publicFilter(msg.GetFilter())
	if err != nil {
		return nil, err
	}
	f.Query = query
	scope := rpc.FilterScope(catalogv1alpha1connect.CatalogPublicServiceSearchProductsProcedure, append(parts, query, msg.GetSort().String())...)
	after, err := decodeCursor(scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	sort := rpc.EnumFromProto[catalog.ProductSort](msg.GetSort())
	if sort == "" {
		sort = catalog.SortRelevance
	}
	at := h.now()
	page, err := h.m.ListPublicProducts(ctx, at, f, sort, after, msg.GetPageSize())
	if err != nil {
		return nil, failure(ctx, err, publicListPaths)
	}
	total, err := h.m.CountPublicProducts(ctx, at, f, searchTotalCap)
	if err != nil {
		return nil, failure(ctx, err, publicListPaths)
	}
	products, err := h.p.Summaries(ctx, page.Items)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.SearchProductsResponse{
		Products:                products,
		NextPageToken:           nextToken(scope, page.Next),
		TotalSize:               total.Size,
		TotalSizeIsLowerBound:   total.LowerBound,
		PriceFilterCurrencyCode: buyerCurrency(),
	}), nil
}

func (h *Public) SuggestProductNames(ctx context.Context, req *connect.Request[pb.SuggestProductNamesRequest]) (*connect.Response[pb.SuggestProductNamesResponse], error) {
	msg := req.Msg
	if err := checkMaxResults(msg.GetMaxResults()); err != nil {
		return nil, err
	}
	query := normalizeQuery(msg.GetQuery())
	if err := tooLong("query", query, maxSuggestRunes); err != nil {
		return nil, err
	}
	names, err := h.m.SuggestProductNames(ctx, h.now(), query, msg.GetMaxResults())
	if err != nil {
		return nil, failure(ctx, err, noPaths)
	}
	return connect.NewResponse(&pb.SuggestProductNamesResponse{Names: names}), nil
}

func (h *Public) GetProduct(ctx context.Context, req *connect.Request[pb.GetProductRequest]) (*connect.Response[pb.GetProductResponse], error) {
	id, err := rpc.ParseUUID("product_id", req.Msg.GetProductId())
	if err != nil {
		return nil, err
	}
	p, err := h.m.PublicProduct(ctx, id, h.now())
	if err != nil {
		return nil, failure(ctx, err, noPaths)
	}
	out, err := h.p.Product(ctx, p)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.GetProductResponse{Product: out}), nil
}

func (h *Public) ListCategories(ctx context.Context, _ *connect.Request[pb.ListCategoriesRequest]) (*connect.Response[pb.ListCategoriesResponse], error) {
	cats, err := h.m.Categories(ctx)
	if err != nil {
		return nil, failure(ctx, err, noPaths)
	}
	return connect.NewResponse(&pb.ListCategoriesResponse{Categories: categoryTree(cats, uitext.LocaleFrom(ctx))}), nil
}

func categoryTree(cats []catalog.Category, loc uitext.Locale) []*pb.Category {
	byParent := map[string][]*pb.Category{}
	var top []*pb.Category
	for _, c := range cats {
		name := c.NameZhTW
		if loc == uitext.EN && c.NameEn != "" {
			name = c.NameEn
		}
		node := &pb.Category{Id: c.ID.String(), Name: name}
		if c.ParentID == nil {
			top = append(top, node)
			continue
		}
		byParent[c.ParentID.String()] = append(byParent[c.ParentID.String()], node)
	}
	for _, t := range top {
		t.Children = byParent[t.Id]
	}
	return top
}

func (h *Public) SuggestHashtags(ctx context.Context, req *connect.Request[pb.SuggestHashtagsRequest]) (*connect.Response[pb.SuggestHashtagsResponse], error) {
	msg := req.Msg
	if err := checkMaxResults(msg.GetMaxResults()); err != nil {
		return nil, err
	}
	tags, err := h.m.SuggestHashtags(ctx, h.now(), msg.GetQuery(), msg.GetContains(), msg.GetMaxResults())
	if err != nil {
		return nil, failure(ctx, err, noPaths)
	}
	return connect.NewResponse(&pb.SuggestHashtagsResponse{Hashtags: hashtagCounts(tags)}), nil
}

func (h *Public) SuggestTrendingHashtags(ctx context.Context, req *connect.Request[pb.SuggestTrendingHashtagsRequest]) (*connect.Response[pb.SuggestTrendingHashtagsResponse], error) {
	if err := checkMaxResults(req.Msg.GetMaxResults()); err != nil {
		return nil, err
	}
	tags, err := h.m.TrendingHashtags(ctx, h.now(), req.Msg.GetMaxResults())
	if err != nil {
		return nil, failure(ctx, err, noPaths)
	}
	return connect.NewResponse(&pb.SuggestTrendingHashtagsResponse{Hashtags: hashtagCounts(tags)}), nil
}

func hashtagCounts(in []catalog.HashtagCount) []*pb.HashtagCount {
	out := make([]*pb.HashtagCount, len(in))
	for i, t := range in {
		out[i] = &pb.HashtagCount{Name: t.Name, Display: t.Display, ProductCount: t.ProductCount}
	}
	return out
}

func (h *Public) listCollection(ctx context.Context, msg *pb.ListProductsRequest) (*connect.Response[pb.ListProductsResponse], error) {
	if msg.GetFilter() != nil || msg.GetSort() != pb.ProductSort_PRODUCT_SORT_UNSPECIFIED {
		return nil, fieldError("collection_id", "指定商品集合時不能另帶 filter 或 sort")
	}
	id, err := rpc.ParseUUID("collection_id", msg.GetCollectionId())
	if err != nil {
		return nil, err
	}
	scope := collectionScope(id)
	after, err := decodeCollectionCursor(scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	products, token, err := h.collectionPage(ctx, id, scope, after, msg.GetPageSize())
	if err != nil {
		return nil, failure(ctx, err, noPaths)
	}
	return connect.NewResponse(&pb.ListProductsResponse{Products: products, NextPageToken: token, PriceFilterCurrencyCode: buyerCurrency()}), nil
}

func (h *Public) CollectionFirstPage(ctx context.Context, id uuid.UUID, size int32) ([]*pb.ProductSummary, string, error) {
	if size < 0 {
		return nil, "", fmt.Errorf("negative collection page size: %d", size)
	}
	return h.collectionPage(ctx, id, collectionScope(id), nil, size)
}

func collectionScope(id uuid.UUID) string {
	return rpc.FilterScope(catalogv1alpha1connect.CatalogPublicServiceListProductsProcedure, "collection", id.String())
}

func (h *Public) collectionPage(ctx context.Context, id uuid.UUID, scope string, after *catalog.CollectionCursor, size int32) ([]*pb.ProductSummary, string, error) {
	page, version, err := h.m.ListCollectionProducts(ctx, h.now(), id, after, size)
	if err != nil {
		return nil, "", err
	}
	products, err := h.p.Summaries(ctx, page.Items)
	if err != nil {
		return nil, "", err
	}
	return products, collectionToken(scope, version, page.Next), nil
}
