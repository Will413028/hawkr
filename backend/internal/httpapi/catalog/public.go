package catalog

import (
	"context"
	"fmt"
	"time"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1/catalogv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Public struct {
	m   PublicModule
	p   *Presenter
	now func() time.Time
}

var _ catalogv1connect.CatalogPublicServiceHandler = (*Public)(nil)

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

func (h *Public) SearchProducts(ctx context.Context, req *connect.Request[pb.SearchProductsRequest]) (*connect.Response[pb.SearchProductsResponse], error) {
	msg := req.Msg
	if err := checkPageSize(msg.GetPageSize()); err != nil {
		return nil, err
	}
	f, parts, err := searchInput(uitext.LocaleFrom(ctx), msg.GetQuery(), msg.GetFilter())
	if err != nil {
		return nil, err
	}
	sort := rpc.EnumFromProto[catalog.ProductSort](msg.GetSort())
	switch {
	case f.Query == "" && sort == catalog.SortRelevance:
		return nil, rpc.DeveloperFieldError("sort", "relevance sorting needs a query")
	case f.Query == "" && sort == "":
		sort = catalog.SortLatest
	case sort == "":
		sort = catalog.SortRelevance
	}
	scope := rpc.FilterScope(catalogv1connect.CatalogPublicServiceSearchProductsProcedure, append(parts, f.Query, msg.GetSort().String())...)
	after, err := decodeCursor(scope, msg.GetPageToken())
	if err != nil {
		return nil, err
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

func (h *Public) GetProductFilterOptions(ctx context.Context, req *connect.Request[pb.GetProductFilterOptionsRequest]) (*connect.Response[pb.GetProductFilterOptionsResponse], error) {
	f, _, err := searchInput(uitext.LocaleFrom(ctx), req.Msg.GetQuery(), req.Msg.GetFilter())
	if err != nil {
		return nil, err
	}
	options, err := h.m.PublicFilterOptions(ctx, h.now(), f, buyerCurrency(), searchTotalCap)
	if err != nil {
		return nil, failure(ctx, err, filterOptionsPaths)
	}
	out := &pb.GetProductFilterOptionsResponse{
		Categories:            make([]*pb.CategoryFilterOption, len(options.Categories)),
		OnSaleProductCount:    options.OnSaleCount,
		TotalSize:             options.Total.Size,
		TotalSizeIsLowerBound: options.Total.LowerBound,
	}
	for i, c := range options.Categories {
		out.Categories[i] = &pb.CategoryFilterOption{CategoryId: c.CategoryID.String(), ProductCount: c.Count}
	}
	if p := options.Price; p != nil {
		amounts := rpc.NewAmounts(p.Currency)
		out.MinPrice, out.MaxPrice = amounts.Of(p.Min), amounts.Of(p.Max)
		if err := amounts.Err(); err != nil {
			return nil, err
		}
	}
	return connect.NewResponse(out), nil
}

func (h *Public) ListCollectionProducts(ctx context.Context, req *connect.Request[pb.ListCollectionProductsRequest]) (*connect.Response[pb.ListCollectionProductsResponse], error) {
	msg := req.Msg
	if err := checkPageSize(msg.GetPageSize()); err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.CollectionID]("collection_id", msg.GetCollectionId())
	if err != nil {
		return nil, err
	}
	scope := collectionScope(id)
	after, err := decodeCollectionCursor(scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, version, total, err := h.m.ListCollectionProductsWithTotal(ctx, h.now(), id, after, msg.GetPageSize(), searchTotalCap)
	if err != nil {
		return nil, failure(ctx, err, noPaths)
	}
	products, token, err := h.collectionSummaries(ctx, scope, page, version)
	if err != nil {
		return nil, failure(ctx, err, noPaths)
	}
	return connect.NewResponse(&pb.ListCollectionProductsResponse{Products: products, NextPageToken: token, TotalSize: total.Size, TotalSizeIsLowerBound: total.LowerBound}), nil
}

func (h *Public) SuggestProductNames(ctx context.Context, req *connect.Request[pb.SuggestProductNamesRequest]) (*connect.Response[pb.SuggestProductNamesResponse], error) {
	msg := req.Msg
	if err := checkMaxResults(msg.GetMaxResults()); err != nil {
		return nil, err
	}
	query := normalizeQuery(msg.GetQuery())
	if err := tooLong(uitext.LocaleFrom(ctx), "query", query, maxSuggestRunes); err != nil {
		return nil, err
	}
	names, err := h.m.SuggestProductNames(ctx, h.now(), query, msg.GetMaxResults())
	if err != nil {
		return nil, failure(ctx, err, noPaths)
	}
	return connect.NewResponse(&pb.SuggestProductNamesResponse{Names: names}), nil
}

func (h *Public) GetProduct(ctx context.Context, req *connect.Request[pb.GetProductRequest]) (*connect.Response[pb.GetProductResponse], error) {
	id, err := rpc.ParseEntityUUID[ids.ProductID]("product_id", req.Msg.GetProductId())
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

func (h *Public) CollectionFirstPage(ctx context.Context, id ids.CollectionID, size int32) ([]*pb.ProductSummary, string, error) {
	if size < 0 {
		return nil, "", fmt.Errorf("negative collection page size: %d", size)
	}
	page, version, err := h.m.ListCollectionProducts(ctx, h.now(), id, nil, size)
	if err != nil {
		return nil, "", err
	}
	return h.collectionSummaries(ctx, collectionScope(id), page, version)
}

func collectionScope(id ids.CollectionID) string {
	return rpc.FilterScope(catalogv1connect.CatalogPublicServiceListCollectionProductsProcedure, id.String())
}

func (h *Public) collectionSummaries(ctx context.Context, scope string, page catalog.ProductPage, version int64) ([]*pb.ProductSummary, string, error) {
	products, err := h.p.Summaries(ctx, page.Items)
	if err != nil {
		return nil, "", err
	}
	return products, collectionToken(scope, version, page.Next), nil
}
