package product

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/description"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/hashtag"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
)

type head struct {
	ID                ids.ProductID
	StoreID           ids.StoreID
	CategoryID        ids.CategoryID
	Title             string
	Description       []byte
	Status            string
	FirstPublishedAt  *time.Time
	MinPrice          int64
	MaxPrice          int64
	Currency          string
	SalesCount        int32
	FavoriteCount     int32
	RatingAverage     float64
	ReviewCount       int32
	LowStockThreshold *int32
	ShippingProfileID *ids.ShippingProfileID
	ContentVersion    int64
	CreatedAt         time.Time
	UpdatedAt         time.Time
	Images            []byte
	Axes              []byte
	Skus              []byte
	Hashtags          []byte
}

type scope struct {
	storeID        ids.StoreID
	public         *time.Time
	admin          bool
	includeDeleted bool
}

type imageJSON struct {
	Kind      string      `json:"kind"`
	AssetID   ids.AssetID `json:"asset_id"`
	ObjectKey string      `json:"object_key"`
	Alt       string      `json:"alt"`
}

type axisJSON struct {
	Name   string   `json:"name"`
	Values []string `json:"values"`
}

type skuJSON struct {
	ID             ids.SkuID `json:"id"`
	Option1        *string   `json:"option1"`
	Option2        *string   `json:"option2"`
	Price          int64     `json:"price"`
	CompareAtPrice *int64    `json:"compare_at_price"`
	Currency       string    `json:"currency"`
	StockQty       int32     `json:"stock_qty"`
}

type hashtagJSON struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
}

func (s *Service) Get(ctx context.Context, storeID ids.StoreID, productID ids.ProductID) (model.Product, error) {
	return s.load(ctx, s.q(ctx), productID, storeID, nil)
}

func (s *Service) OwnSku(ctx context.Context, storeID ids.StoreID, skuID ids.SkuID) (model.SkuState, error) {
	r, err := s.q(ctx).GetOwnSkuState(ctx, store.GetOwnSkuStateParams{ID: skuID, StoreID: storeID})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.SkuState{}, model.ErrSkuNotFound
	}
	if err != nil {
		return model.SkuState{}, err
	}
	status := model.ProductStatus(r.Status)
	if !r.Live {
		status = model.StatusArchived
	}
	return model.SkuState{
		Sku:          model.Sku{ID: r.ID, Option1: deref(r.Option1Value), Option2: deref(r.Option2Value), Price: r.Price, CompareAtPrice: r.CompareAtPrice, Currency: r.Currency, StockQty: r.StockQty},
		Availability: model.AvailabilityOf(status, r.StockQty > 0),
	}, nil
}

func (s *Service) GetPublic(ctx context.Context, productID ids.ProductID, at time.Time) (model.Product, error) {
	return s.loadScoped(ctx, s.q(ctx), productID, scope{public: &at})
}

func (s *Service) GetAdmin(ctx context.Context, productID ids.ProductID) (model.Product, error) {
	return s.loadScoped(ctx, s.q(ctx), productID, scope{admin: true})
}

func (s *Service) load(ctx context.Context, q *store.Queries, id ids.ProductID, storeID ids.StoreID, public *time.Time) (model.Product, error) {
	return s.loadScoped(ctx, q, id, scope{storeID: storeID, public: public})
}

func (s *Service) loadScoped(ctx context.Context, q *store.Queries, id ids.ProductID, sc scope) (model.Product, error) {
	var h head
	var err error
	switch {
	case sc.public != nil:
		var r store.GetPublicProductRow
		r, err = q.GetPublicProduct(ctx, store.GetPublicProductParams{ID: id.UUID(), At: *sc.public})
		h = head(r)
	case sc.admin:
		var r store.GetAdminProductRow
		r, err = q.GetAdminProduct(ctx, store.GetAdminProductParams{ID: id, IncludeDeleted: sc.includeDeleted})
		h = head(r)
	default:
		var r store.GetOwnProductRow
		r, err = q.GetOwnProduct(ctx, store.GetOwnProductParams{ID: id, StoreID: sc.storeID})
		h = head(r)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Product{}, model.ErrProductNotFound
	}
	if err != nil {
		return model.Product{}, err
	}
	p := model.Product{
		ID: h.ID, StoreID: h.StoreID, CategoryID: h.CategoryID, Title: h.Title, Status: model.ProductStatus(h.Status),
		FirstPublishedAt: h.FirstPublishedAt, MinPrice: h.MinPrice, MaxPrice: h.MaxPrice, Currency: h.Currency, SalesCount: h.SalesCount,
		FavoriteCount: h.FavoriteCount, RatingAverage: h.RatingAverage, ReviewCount: h.ReviewCount, CreatedAt: h.CreatedAt, UpdatedAt: h.UpdatedAt,
		LowStockThreshold: h.LowStockThreshold, ShippingProfileID: h.ShippingProfileID, Version: h.ContentVersion,
	}
	if !p.Status.Valid() {
		return model.Product{}, errors.New("catalog: stored product status is not valid: " + h.Status)
	}
	var images []imageJSON
	if err := json.Unmarshal(h.Images, &images); err != nil {
		return model.Product{}, fmt.Errorf("catalog: decode product images: %w", err)
	}
	byAsset := make(map[ids.AssetID]model.Image, len(images))
	p.Gallery = []model.Image{}
	for _, im := range images {
		img := model.Image{AssetID: im.AssetID, ObjectKey: im.ObjectKey, Alt: im.Alt}
		byAsset[im.AssetID] = img
		if im.Kind == kindGallery {
			p.Gallery = append(p.Gallery, img)
		}
	}
	if p.Description, err = description.Decode(h.Description, byAsset); err != nil {
		return model.Product{}, err
	}
	var axes []axisJSON
	if err := json.Unmarshal(h.Axes, &axes); err != nil {
		return model.Product{}, fmt.Errorf("catalog: decode product axes: %w", err)
	}
	p.Axes = make([]model.Axis, 0, len(axes))
	for _, a := range axes {
		p.Axes = append(p.Axes, model.Axis{Name: a.Name, Values: append([]string{}, a.Values...)})
	}
	var skus []skuJSON
	if err := json.Unmarshal(h.Skus, &skus); err != nil {
		return model.Product{}, fmt.Errorf("catalog: decode product skus: %w", err)
	}
	p.Skus = make([]model.Sku, 0, len(skus))
	for _, k := range skus {
		p.Skus = append(p.Skus, model.Sku{ID: k.ID, Option1: deref(k.Option1), Option2: deref(k.Option2), Price: k.Price, CompareAtPrice: k.CompareAtPrice, Currency: k.Currency, StockQty: k.StockQty})
	}
	var tags []hashtagJSON
	if err := json.Unmarshal(h.Hashtags, &tags); err != nil {
		return model.Product{}, fmt.Errorf("catalog: decode product hashtags: %w", err)
	}
	p.Hashtags = make([]model.Hashtag, 0, len(tags))
	for _, t := range tags {
		p.Hashtags = append(p.Hashtags, model.Hashtag{Name: t.Name, Display: t.DisplayName})
	}
	return p, nil
}

func pageSize(size int32) int32 {
	if size <= 0 || size > model.MaxListPageSize {
		return model.MaxListPageSize
	}
	return size
}

type summaryRow struct {
	ID                ids.ProductID
	StoreID           ids.StoreID
	CategoryID        ids.CategoryID
	Title             string
	Status            string
	FirstPublishedAt  *time.Time
	MinPrice          int64
	MaxPrice          int64
	Currency          string
	SalesCount        int32
	FavoriteCount     int32
	RatingAverage     float64
	ReviewCount       int32
	LowStockThreshold *int32
	ContentVersion    int64
	CreatedAt         time.Time
	CoverKey          string
	TotalStock        int32
	CompareAtMinPrice int64
	CompareAtMaxPrice int64
	SingleSkuID       uuid.UUID
	SortKey           int64
}

func (r summaryRow) summary() model.ProductSummary {
	return model.ProductSummary{
		ID: r.ID, StoreID: r.StoreID, CategoryID: r.CategoryID, Title: r.Title, Status: model.ProductStatus(r.Status), FirstPublishedAt: r.FirstPublishedAt,
		MinPrice: r.MinPrice, MaxPrice: r.MaxPrice, Currency: r.Currency, SalesCount: r.SalesCount, FavoriteCount: r.FavoriteCount, RatingAverage: r.RatingAverage,
		ReviewCount: r.ReviewCount, CoverKey: r.CoverKey, CreatedAt: r.CreatedAt, TotalStock: r.TotalStock,
		CompareAtMinPrice: positive(r.CompareAtMinPrice), CompareAtMaxPrice: positive(r.CompareAtMaxPrice),
		SingleSkuID: ids.FromPtr[ids.SkuID](present(r.SingleSkuID)), LowStockThreshold: r.LowStockThreshold, Version: r.ContentVersion,
	}
}

func positive(v int64) *int64 {
	if v <= 0 {
		return nil
	}
	return &v
}

func present(id uuid.UUID) *uuid.UUID {
	if id == (uuid.UUID{}) {
		return nil
	}
	return &id
}

func finishPage(rows []summaryRow, size int32) model.ProductPage {
	items := make([]model.ProductSummary, 0, len(rows))
	for _, r := range rows {
		items = append(items, r.summary())
	}
	page := model.ProductPage{Items: items}
	if len(rows) > int(size) {
		page.Items = items[:size]
		last := rows[size-1]
		page.Next = &model.ListCursor{Key: last.SortKey, ID: last.ID.UUID()}
	}
	return page
}

func timeCursor(after *model.ListCursor) (*time.Time, *uuid.UUID) {
	if after == nil {
		return nil, nil
	}
	at := time.UnixMicro(after.Key).UTC()
	return &at, &after.ID
}

func likePattern(q string) string {
	q = trimtext.Trim(q)
	if q == "" {
		return ""
	}
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q) + "%"
}

func (s *Service) ListSeller(ctx context.Context, storeID ids.StoreID, f model.SellerFilter, after *model.ListCursor, size int32) (model.ProductPage, error) {
	if err := checkSellerFilter(f); err != nil {
		return model.ProductPage{}, err
	}
	size = pageSize(size)
	at, aid := timeCursor(after)
	rows, err := s.q(ctx).ListSellerProducts(ctx, store.ListSellerProductsParams{
		StoreID: storeID, Status: string(f.Status), StockStatus: string(f.StockStatus), DefaultThreshold: model.DefaultLowStockThreshold,
		QueryPattern: likePattern(f.Query), AfterAt: at, AfterID: aid, RowLimit: size + 1,
	})
	if err != nil {
		return model.ProductPage{}, err
	}
	out := make([]summaryRow, len(rows))
	for i, r := range rows {
		out[i] = summaryRow(r)
	}
	return finishPage(out, size), nil
}

func (s *Service) CountSeller(ctx context.Context, storeID ids.StoreID, f model.SellerFilter) (int32, error) {
	if err := checkSellerFilter(f); err != nil {
		return 0, err
	}
	return s.q(ctx).CountSellerProducts(ctx, store.CountSellerProductsParams{
		StoreID: storeID, Status: string(f.Status), StockStatus: string(f.StockStatus), DefaultThreshold: model.DefaultLowStockThreshold, QueryPattern: likePattern(f.Query),
	})
}

func checkSellerFilter(f model.SellerFilter) error {
	if f.Status != "" && !f.Status.Valid() {
		return model.Invalid("Status", model.ReasonUnknown)
	}
	if f.StockStatus != "" && f.StockStatus != model.StockLow && f.StockStatus != model.StockOutOfStock {
		return model.Invalid("StockStatus", model.ReasonUnknown)
	}
	return nil
}

func (s *Service) ListAdmin(ctx context.Context, f model.AdminFilter, after *model.ListCursor, size int32) (model.ProductPage, int32, error) {
	var status *string
	if f.Status != "" {
		if !f.Status.Valid() {
			return model.ProductPage{}, 0, model.Invalid("Status", model.ReasonUnknown)
		}
		v := string(f.Status)
		status = &v
	}
	size = pageSize(size)
	at, aid := timeCursor(after)
	q := s.q(ctx)
	rows, err := q.ListAdminProducts(ctx, store.ListAdminProductsParams{StoreID: ids.UUIDPtr(f.StoreID), Status: status, QueryPattern: likePattern(f.Query), AfterAt: at, AfterID: aid, RowLimit: size + 1})
	if err != nil {
		return model.ProductPage{}, 0, err
	}
	total, err := q.CountAdminProducts(ctx, store.CountAdminProductsParams{StoreID: ids.UUIDPtr(f.StoreID), Status: status, QueryPattern: likePattern(f.Query)})
	if err != nil {
		return model.ProductPage{}, 0, err
	}
	out := make([]summaryRow, len(rows))
	for i, r := range rows {
		out[i] = summaryRow(r)
	}
	return finishPage(out, size), total, nil
}

func (s *Service) AdminStats(ctx context.Context, storeID *ids.StoreID) (model.AdminProductStats, error) {
	rows, err := s.q(ctx).AdminProductStatusCounts(ctx, ids.UUIDPtr(storeID))
	if err != nil {
		return model.AdminProductStats{}, err
	}
	var out model.AdminProductStats
	for _, r := range rows {
		out.Total += r.Total
		switch model.ProductStatus(r.Status) {
		case model.StatusDraft:
			out.Draft = r.Total
		case model.StatusActive:
			out.Active = r.Total
		case model.StatusArchived:
			out.Archived = r.Total
		}
	}
	return out, nil
}

func (s *Service) ListPublic(ctx context.Context, at time.Time, f model.PublicFilter, sort model.ProductSort, after *model.ListCursor, size int32) (model.ProductPage, error) {
	if sort == "" {
		sort = model.SortLatest
	}
	switch sort {
	case model.SortLatest, model.SortPriceAsc, model.SortPriceDesc, model.SortSales, model.SortRating:
	case model.SortRelevance:
		if likePattern(f.Query) == "" {
			return model.ProductPage{}, model.Invalid("Sort", model.ReasonInvalid)
		}
	default:
		return model.ProductPage{}, model.Invalid("Sort", model.ReasonUnknown)
	}
	if err := checkPriceFilter(f); err != nil {
		return model.ProductPage{}, err
	}
	names, err := filterHashtags(f.Hashtags)
	if err != nil {
		return model.ProductPage{}, err
	}
	size = pageSize(size)
	var akey *int64
	var aid *uuid.UUID
	if after != nil {
		akey, aid = &after.Key, &after.ID
	}
	params := store.ListPublicProductsLatestParams{
		At: at, CategoryIds: ids.UUIDs(nonNil(f.CategoryIDs)), PriceMin: f.PriceMin, PriceMax: f.PriceMax, PriceCurrency: priceCurrency(f),
		Hashtags: nonNil(names), HashtagAll: f.HashtagAll, StoreIds: ids.UUIDs(nonNil(f.StoreIDs)), OnSale: f.OnSale, QueryPattern: likePattern(f.Query),
		AfterKey: akey, AfterID: aid, RowLimit: size + 1,
	}
	q := s.q(ctx)
	var out []summaryRow
	switch sort {
	case model.SortLatest:
		rows, err := q.ListPublicProductsLatest(ctx, params)
		if err != nil {
			return model.ProductPage{}, err
		}
		out = convertRows(rows, func(r store.ListPublicProductsLatestRow) summaryRow { return summaryRow(r) })
	case model.SortPriceAsc:
		rows, err := q.ListPublicProductsPriceAsc(ctx, store.ListPublicProductsPriceAscParams(params))
		if err != nil {
			return model.ProductPage{}, err
		}
		out = convertRows(rows, func(r store.ListPublicProductsPriceAscRow) summaryRow { return summaryRow(r) })
	case model.SortPriceDesc:
		rows, err := q.ListPublicProductsPriceDesc(ctx, store.ListPublicProductsPriceDescParams(params))
		if err != nil {
			return model.ProductPage{}, err
		}
		out = convertRows(rows, func(r store.ListPublicProductsPriceDescRow) summaryRow { return summaryRow(r) })
	case model.SortSales:
		rows, err := q.ListPublicProductsSales(ctx, store.ListPublicProductsSalesParams(params))
		if err != nil {
			return model.ProductPage{}, err
		}
		out = convertRows(rows, func(r store.ListPublicProductsSalesRow) summaryRow { return summaryRow(r) })
	case model.SortRating:
		rows, err := q.ListPublicProductsRating(ctx, store.ListPublicProductsRatingParams(params))
		if err != nil {
			return model.ProductPage{}, err
		}
		out = convertRows(rows, func(r store.ListPublicProductsRatingRow) summaryRow { return summaryRow(r) })
	case model.SortRelevance:
		rows, err := q.ListPublicProductsRelevance(ctx, store.ListPublicProductsRelevanceParams{
			Query: trimtext.Trim(f.Query), At: params.At, CategoryIds: params.CategoryIds, PriceMin: params.PriceMin, PriceMax: params.PriceMax, PriceCurrency: params.PriceCurrency,
			Hashtags: params.Hashtags, HashtagAll: params.HashtagAll, StoreIds: params.StoreIds, OnSale: params.OnSale, QueryPattern: params.QueryPattern,
			AfterKey: params.AfterKey, AfterID: params.AfterID, RowLimit: params.RowLimit,
		})
		if err != nil {
			return model.ProductPage{}, err
		}
		out = convertRows(rows, func(r store.ListPublicProductsRelevanceRow) summaryRow { return summaryRow(r) })
	default:
		return model.ProductPage{}, model.Invalid("Sort", model.ReasonUnknown)
	}
	return finishPage(out, size), nil
}

func convertRows[R any](rows []R, conv func(R) summaryRow) []summaryRow {
	out := make([]summaryRow, len(rows))
	for i, r := range rows {
		out[i] = conv(r)
	}
	return out
}

func (s *Service) CountPublic(ctx context.Context, at time.Time, f model.PublicFilter, limit int32) (model.CappedCount, error) {
	if limit <= 0 {
		return model.CappedCount{}, model.Invalid("Limit", model.ReasonInvalid)
	}
	if err := checkPriceFilter(f); err != nil {
		return model.CappedCount{}, err
	}
	names, err := filterHashtags(f.Hashtags)
	if err != nil {
		return model.CappedCount{}, err
	}
	n, err := s.q(ctx).CountPublicProducts(ctx, store.CountPublicProductsParams{
		At: at, CategoryIds: ids.UUIDs(nonNil(f.CategoryIDs)), PriceMin: f.PriceMin, PriceMax: f.PriceMax, PriceCurrency: priceCurrency(f),
		Hashtags: nonNil(names), HashtagAll: f.HashtagAll, StoreIds: ids.UUIDs(nonNil(f.StoreIDs)), OnSale: f.OnSale, QueryPattern: likePattern(f.Query),
		CountLimit: limit + 1,
	})
	if err != nil {
		return model.CappedCount{}, err
	}
	return capped(n, limit), nil
}

func capped(n, limit int32) model.CappedCount {
	if n > limit {
		return model.CappedCount{Size: limit, LowerBound: true}
	}
	return model.CappedCount{Size: n}
}

func (s *Service) CountPublicManual(ctx context.Context, at time.Time, collectionID ids.CollectionID, limit int32) (model.CappedCount, error) {
	if limit <= 0 {
		return model.CappedCount{}, model.Invalid("Limit", model.ReasonInvalid)
	}
	n, err := s.q(ctx).CountPublicCollectionProducts(ctx, store.CountPublicCollectionProductsParams{At: at, CollectionID: collectionID, CountLimit: limit + 1})
	if err != nil {
		return model.CappedCount{}, err
	}
	return capped(n, limit), nil
}

func (s *Service) PublicFilterOptions(ctx context.Context, at time.Time, f model.PublicFilter, buyerCurrency string, totalLimit int32) (model.FilterOptions, error) {
	if totalLimit <= 0 {
		return model.FilterOptions{}, model.Invalid("Limit", model.ReasonInvalid)
	}
	if err := checkPriceFilter(f); err != nil {
		return model.FilterOptions{}, err
	}
	names, err := filterHashtags(f.Hashtags)
	if err != nil {
		return model.FilterOptions{}, err
	}
	rows, err := s.q(ctx).ListPublicFilterOptionRows(ctx, store.ListPublicFilterOptionRowsParams{
		At: at, CategoryIds: ids.UUIDs(nonNil(f.CategoryIDs)), PriceMin: f.PriceMin, PriceMax: f.PriceMax, PriceCurrency: priceCurrency(f),
		Hashtags: nonNil(names), HashtagAll: f.HashtagAll, StoreIds: ids.UUIDs(nonNil(f.StoreIDs)), OnSale: f.OnSale, QueryPattern: likePattern(f.Query),
		BuyerCurrency: buyerCurrency,
	})
	if err != nil {
		return model.FilterOptions{}, err
	}
	out := model.FilterOptions{Categories: []model.CategoryCount{}}
	var onSale, total int64
	for _, r := range rows {
		onSale += int64(r.OnSaleCount)
		total += int64(r.TotalCount)
		if r.PriceCount > 0 {
			if out.Price == nil {
				out.Price = &model.PriceRange{Min: r.MinPrice, Max: r.MaxPrice, Currency: buyerCurrency}
			}
			out.Price.Min, out.Price.Max = min(out.Price.Min, r.MinPrice), max(out.Price.Max, r.MaxPrice)
		}
		if r.CategoryCount > 0 {
			out.Categories = append(out.Categories, model.CategoryCount{CategoryID: ids.From[ids.CategoryID](r.CategoryID), Count: r.CategoryCount})
		}
	}
	out.OnSaleCount = int32(min(onSale, math.MaxInt32))
	out.Total = capped(int32(min(total, math.MaxInt32)), totalLimit)
	return out, nil
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func (s *Service) SuggestNames(ctx context.Context, at time.Time, query string, limit int32) ([]string, error) {
	pat := likePattern(query)
	if pat == "" {
		return []string{}, nil
	}
	out, err := s.q(ctx).SuggestProductNames(ctx, store.SuggestProductNamesParams{Query: trimtext.Trim(query), At: at, QueryPattern: pat, RowLimit: clamp(limit, 10, 20)})
	return nonNil(out), err
}

func filterHashtags(raw []string) ([]string, error) {
	tags, err := hashtag.RequireSet(raw)
	if err != nil {
		return nil, model.Invalid("Hashtags", model.ReasonInvalid)
	}
	names := make([]string, len(tags))
	for i, t := range tags {
		names[i] = t.Name
	}
	return names, nil
}

func (s *Service) SuggestHashtags(ctx context.Context, at time.Time, query string, contains bool, limit int32) ([]model.HashtagCount, error) {
	name, _, ok := hashtag.Normalize(query)
	if !ok {
		return []model.HashtagCount{}, nil
	}
	pat := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(name) + "%"
	if contains {
		pat = "%" + pat
	}
	rows, err := s.q(ctx).SuggestHashtags(ctx, store.SuggestHashtagsParams{At: at, NamePattern: pat, RowLimit: clamp(limit, 10, 20)})
	if err != nil {
		return nil, err
	}
	out := make([]model.HashtagCount, len(rows))
	for i, r := range rows {
		out[i] = model.HashtagCount{Name: r.Name, Display: r.Display, ProductCount: r.ProductCount}
	}
	return out, nil
}

func (s *Service) TrendingHashtags(ctx context.Context, at time.Time, limit int32) ([]model.HashtagCount, error) {
	rows, err := s.q(ctx).TrendingHashtags(ctx, store.TrendingHashtagsParams{At: at, RowLimit: clamp(limit, 20, 50)})
	if err != nil {
		return nil, err
	}
	out := make([]model.HashtagCount, len(rows))
	for i, r := range rows {
		out[i] = model.HashtagCount{Name: r.Name, Display: r.Display, ProductCount: r.ProductCount}
	}
	return out, nil
}

func clamp(n, def, upper int32) int32 {
	switch {
	case n <= 0:
		return def
	case n > upper:
		return upper
	}
	return n
}

func (s *Service) ListPublicManual(ctx context.Context, at time.Time, collectionID ids.CollectionID, after *model.ListCursor, size int32) (model.ProductPage, error) {
	size = pageSize(size)
	var akey *int64
	if after != nil {
		akey = &after.Key
	}
	rows, err := s.q(ctx).ListPublicCollectionProducts(ctx, store.ListPublicCollectionProductsParams{At: at, CollectionID: collectionID, AfterKey: akey, RowLimit: size + 1})
	if err != nil {
		return model.ProductPage{}, err
	}
	return finishPage(convertRows(rows, func(r store.ListPublicCollectionProductsRow) summaryRow { return summaryRow(r) }), size), nil
}

func (s *Service) CheckPublicFilter(f model.PublicFilter, sort model.ProductSort) (model.PublicFilter, error) {
	switch sort {
	case model.SortLatest, model.SortPriceAsc, model.SortPriceDesc, model.SortSales, model.SortRating:
	case model.SortRelevance:
		return model.PublicFilter{}, model.Invalid("Sort", model.ReasonInvalid)
	default:
		return model.PublicFilter{}, model.Invalid("Sort", model.ReasonUnknown)
	}
	names, err := filterHashtags(f.Hashtags)
	if err != nil {
		return model.PublicFilter{}, err
	}
	f.Hashtags = names
	return f, nil
}

func priceCurrency(f model.PublicFilter) *string {
	if f.PriceCurrency == "" {
		return nil
	}
	return &f.PriceCurrency
}

func checkPriceFilter(f model.PublicFilter) error {
	if (f.PriceMin != nil || f.PriceMax != nil) && f.PriceCurrency == "" {
		return model.Invalid("Price", model.ReasonRequired)
	}
	return nil
}
