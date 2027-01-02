package collection

import (
	"context"
	"errors"
	"strconv"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/product"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/money"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
)

const auditTarget = "catalog_collection"

type Audit interface {
	Record(ctx context.Context, e adminaudit.Entry) error
}

type Categories interface {
	Get(ctx context.Context, id ids.CategoryID) (model.Category, bool, error)
}

type Deps struct {
	DB         *db.DB
	NewID      func() uuid.UUID
	Now        func() time.Time
	Audit      Audit
	Categories Categories
	Products   *product.Service
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func (s *Service) Create(ctx context.Context, actor adminaudit.Actor, in model.CollectionInput) (model.Collection, error) {
	in, err := s.check(ctx, in)
	if err != nil {
		return model.Collection{}, err
	}
	var out model.Collection
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		f, sort := ruleColumns(in)
		row, err := q.InsertCollection(ctx, store.InsertCollectionParams{
			ID: ids.New[ids.CollectionID](s.d.NewID), Kind: string(in.Kind), Name: in.Name, CategoryIds: ids.UUIDs(nonNil(f.CategoryIDs)), PriceMin: f.PriceMin, PriceMax: f.PriceMax, Currency: currencyColumn(f),
			Hashtags: nonNil(f.Hashtags), HashtagAll: f.HashtagAll, StoreIds: ids.UUIDs(nonNil(f.StoreIDs)), OnSale: f.OnSale, Sort: sort, At: s.d.Now(),
		})
		if err != nil {
			return err
		}
		if err := s.replaceItems(ctx, q, row.ID, in.ProductIDs); err != nil {
			return err
		}
		out = convert(row, in.ProductIDs)
		return s.record(ctx, actor, out, "create")
	})
	return out, err
}

func (s *Service) Update(ctx context.Context, actor adminaudit.Actor, id ids.CollectionID, version int64, in model.CollectionInput) (model.Collection, error) {
	in, err := s.check(ctx, in)
	if err != nil {
		return model.Collection{}, err
	}
	var out model.Collection
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		cur, err := lock(ctx, q, id)
		if err != nil {
			return err
		}
		if cur.Version != version {
			return model.ErrCollectionVersionConflict
		}
		if model.CollectionKind(cur.Kind) != in.Kind {
			return model.Invalid("Kind", model.ReasonInvalid)
		}
		f, sort := ruleColumns(in)
		row, err := q.UpdateCollection(ctx, store.UpdateCollectionParams{
			ID: id, Name: in.Name, CategoryIds: ids.UUIDs(nonNil(f.CategoryIDs)), PriceMin: f.PriceMin, PriceMax: f.PriceMax, Currency: currencyColumn(f),
			Hashtags: nonNil(f.Hashtags), HashtagAll: f.HashtagAll, StoreIds: ids.UUIDs(nonNil(f.StoreIDs)), OnSale: f.OnSale, Sort: sort, At: s.d.Now(),
		})
		if err != nil {
			return err
		}
		if err := q.DeleteCollectionItems(ctx, id); err != nil {
			return err
		}
		if err := s.replaceItems(ctx, q, id, in.ProductIDs); err != nil {
			return err
		}
		out = convert(row, in.ProductIDs)
		return s.record(ctx, actor, out, "update")
	})
	return out, err
}

func (s *Service) Delete(ctx context.Context, actor adminaudit.Actor, id ids.CollectionID, version int64) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		cur, err := lock(ctx, q, id)
		if err != nil {
			return err
		}
		if cur.Version != version {
			return model.ErrCollectionVersionConflict
		}
		productIDs, err := q.ListCollectionItemIDs(ctx, id)
		if err != nil {
			return err
		}
		if _, err := q.DeleteCollection(ctx, id); err != nil {
			return err
		}
		return s.record(ctx, actor, convert(cur, productIDs), "delete")
	})
}

func (s *Service) Get(ctx context.Context, id ids.CollectionID) (model.Collection, error) {
	q := s.q(ctx)
	row, err := q.GetCollection(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Collection{}, model.ErrCollectionNotFound
	}
	if err != nil {
		return model.Collection{}, err
	}
	var productIDs []ids.ProductID
	if model.CollectionKind(row.Kind) == model.CollectionManual {
		if productIDs, err = q.ListCollectionItemIDs(ctx, id); err != nil {
			return model.Collection{}, err
		}
	}
	return convert(row, productIDs), nil
}

func (s *Service) List(ctx context.Context, after *model.ListCursor, size int32) (model.CollectionPage, error) {
	if size <= 0 || size > model.MaxListPageSize {
		size = model.MaxListPageSize
	}
	p := store.ListCollectionsParams{RowLimit: size + 1}
	if after != nil {
		at := time.UnixMicro(after.Key).UTC()
		p.AfterAt, p.AfterID = &at, &after.ID
	}
	rows, err := s.q(ctx).ListCollections(ctx, p)
	if err != nil {
		return model.CollectionPage{}, err
	}
	page := model.CollectionPage{Items: make([]model.Collection, 0, len(rows))}
	for _, r := range rows {
		page.Items = append(page.Items, convert(r, nil))
	}
	if len(page.Items) > int(size) {
		page.Items = page.Items[:size]
		last := page.Items[size-1]
		page.Next = &model.ListCursor{Key: last.CreatedAt.UnixMicro(), ID: last.ID.UUID()}
	}
	return page, nil
}

func (s *Service) ListProducts(ctx context.Context, at time.Time, id ids.CollectionID, after *model.CollectionCursor, size int32) (model.ProductPage, int64, error) {
	_, page, version, err := s.readPage(ctx, at, id, after, size)
	return page, version, err
}

func (s *Service) ListProductsWithTotal(ctx context.Context, at time.Time, id ids.CollectionID, after *model.CollectionCursor, size, totalLimit int32) (model.ProductPage, int64, model.CappedCount, error) {
	var page model.ProductPage
	var version int64
	var total model.CappedCount
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		c, read, v, err := s.readPage(ctx, at, id, after, size)
		if err != nil {
			return err
		}
		page, version = read, v
		if c.Kind == model.CollectionManual {
			total, err = s.d.Products.CountPublicManual(ctx, at, id, totalLimit)
			return err
		}
		total, err = s.d.Products.CountPublic(ctx, at, c.Filter, totalLimit)
		return err
	})
	return page, version, total, err
}

func (s *Service) readPage(ctx context.Context, at time.Time, id ids.CollectionID, after *model.CollectionCursor, size int32) (model.Collection, model.ProductPage, int64, error) {
	row, err := s.q(ctx).GetCollection(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Collection{}, model.ProductPage{}, 0, model.ErrCollectionNotFound
	}
	if err != nil {
		return model.Collection{}, model.ProductPage{}, 0, err
	}
	var cur *model.ListCursor
	if after != nil {
		if after.Version != row.Version {
			return model.Collection{}, model.ProductPage{}, 0, model.ErrCollectionCursorStale
		}
		cur = &after.After
	}
	c := convert(row, nil)
	if c.Kind == model.CollectionManual {
		page, err := s.d.Products.ListPublicManual(ctx, at, id, cur, size)
		return c, page, row.Version, err
	}
	page, err := s.d.Products.ListPublic(ctx, at, c.Filter, c.Sort, cur, size)
	return c, page, row.Version, err
}

func (s *Service) check(ctx context.Context, in model.CollectionInput) (model.CollectionInput, error) {
	in.Name = trimtext.Trim(in.Name)
	if in.Name == "" {
		return in, model.Invalid("Name", model.ReasonRequired)
	}
	if utf8.RuneCountInString(in.Name) > model.MaxCollectionNameRunes {
		return in, model.Invalid("Name", model.ReasonTooLong)
	}
	in.Filter.Query = ""
	switch in.Kind {
	case model.CollectionManual:
		if in.Sort != "" || !emptyFilter(in.Filter) {
			return in, model.Invalid("Rule", model.ReasonInvalid)
		}
		return in, s.checkProducts(in.ProductIDs)
	case model.CollectionRule:
		if len(in.ProductIDs) > 0 {
			return in, model.Invalid("ProductIDs", model.ReasonInvalid)
		}
		return s.checkRule(ctx, in)
	default:
		return in, model.Invalid("Kind", model.ReasonUnknown)
	}
}

func (s *Service) checkRule(ctx context.Context, in model.CollectionInput) (model.CollectionInput, error) {
	f := in.Filter
	if len(f.CategoryIDs) > model.MaxCollectionCategoryIDs {
		return in, model.Invalid("CategoryIDs", model.ReasonTooMany)
	}
	if len(f.Hashtags) > model.MaxCollectionHashtags {
		return in, model.Invalid("Hashtags", model.ReasonTooMany)
	}
	if len(f.StoreIDs) > model.MaxCollectionStoreIDs {
		return in, model.Invalid("StoreIDs", model.ReasonTooMany)
	}
	if (f.PriceMin != nil && *f.PriceMin < 0) || (f.PriceMax != nil && *f.PriceMax < 0) {
		return in, model.Invalid("Price", model.ReasonOutOfRange)
	}
	priced := f.PriceMin != nil || f.PriceMax != nil
	switch {
	case priced && f.PriceCurrency == "":
		return in, model.Invalid("Price", model.ReasonRequired)
	case priced && !money.Accepted(f.PriceCurrency):
		return in, model.Invalid("Price", model.ReasonInvalid)
	case !priced && f.PriceCurrency != "":
		return in, model.Invalid("Price", model.ReasonInvalid)
	}
	if f.PriceMin != nil && f.PriceMax != nil && *f.PriceMin > *f.PriceMax {
		return in, model.Invalid("Price", model.ReasonInvalid)
	}
	if hasDuplicate(f.CategoryIDs) {
		return in, model.Invalid("CategoryIDs", model.ReasonDuplicate)
	}
	if hasDuplicate(f.StoreIDs) {
		return in, model.Invalid("StoreIDs", model.ReasonDuplicate)
	}
	for _, id := range f.StoreIDs {
		if id.IsZero() {
			return in, model.Invalid("StoreIDs", model.ReasonInvalid)
		}
	}
	for _, id := range f.CategoryIDs {
		_, ok, err := s.d.Categories.Get(ctx, id)
		if err != nil {
			return in, err
		}
		if !ok {
			return in, model.Invalid("CategoryIDs", model.ReasonUnknown)
		}
	}
	if in.Sort == "" {
		in.Sort = model.SortLatest
	}
	checked, err := s.d.Products.CheckPublicFilter(f, in.Sort)
	if err != nil {
		return in, err
	}
	in.Filter = checked
	return in, nil
}

func (s *Service) checkProducts(productIDs []ids.ProductID) error {
	if len(productIDs) > model.MaxCollectionProducts {
		return model.Invalid("ProductIDs", model.ReasonTooMany)
	}
	if hasDuplicate(productIDs) {
		return model.Invalid("ProductIDs", model.ReasonDuplicate)
	}
	return nil
}

func (s *Service) replaceItems(ctx context.Context, q *store.Queries, id ids.CollectionID, productIDs []ids.ProductID) error {
	if len(productIDs) == 0 {
		return nil
	}
	n, err := q.InsertCollectionItems(ctx, store.InsertCollectionItemsParams{CollectionID: id.UUID(), ProductIds: ids.UUIDs(productIDs)})
	if err != nil {
		return err
	}
	if n != int64(len(productIDs)) {
		return model.Invalid("ProductIDs", model.ReasonUnknown)
	}
	return nil
}

func (s *Service) record(ctx context.Context, actor adminaudit.Actor, c model.Collection, op string) error {
	ids := make([]string, len(c.ProductIDs))
	for i, id := range c.ProductIDs {
		ids[i] = id.String()
	}
	return s.d.Audit.Record(ctx, adminaudit.Entry{Actor: actor, TargetType: auditTarget, TargetID: c.ID.String(), Detail: map[string]any{
		"operation": op, "kind": string(c.Kind), "name": c.Name, "version": strconv.FormatInt(c.Version, 10), "product_ids": ids,
	}})
}

func lock(ctx context.Context, q *store.Queries, id ids.CollectionID) (store.CatalogProductCollection, error) {
	row, err := q.LockCollection(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, model.ErrCollectionNotFound
	}
	return row, err
}

func ruleColumns(in model.CollectionInput) (model.PublicFilter, *string) {
	if in.Kind != model.CollectionRule {
		return model.PublicFilter{}, nil
	}
	sort := string(in.Sort)
	return in.Filter, &sort
}

func convert(r store.CatalogProductCollection, productIDs []ids.ProductID) model.Collection {
	c := model.Collection{
		ID: r.ID, Kind: model.CollectionKind(r.Kind), Name: r.Name, ProductIDs: productIDs, Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		Filter: model.PublicFilter{CategoryIDs: r.CategoryIds, PriceMin: r.PriceMin, PriceMax: r.PriceMax, PriceCurrency: deref(r.Currency), Hashtags: r.Hashtags, HashtagAll: r.HashtagAll, StoreIDs: r.StoreIds, OnSale: r.OnSale},
	}
	if r.Sort != nil {
		c.Sort = model.ProductSort(*r.Sort)
	}
	return c
}

func emptyFilter(f model.PublicFilter) bool {
	return len(f.CategoryIDs) == 0 && f.PriceMin == nil && f.PriceMax == nil && f.PriceCurrency == "" && len(f.Hashtags) == 0 && !f.HashtagAll && len(f.StoreIDs) == 0 && !f.OnSale
}

func hasDuplicate[T comparable](s []T) bool {
	seen := make(map[T]struct{}, len(s))
	for _, v := range s {
		if _, ok := seen[v]; ok {
			return true
		}
		seen[v] = struct{}{}
	}
	return false
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func currencyColumn(f model.PublicFilter) *string {
	if f.PriceCurrency == "" {
		return nil
	}
	return &f.PriceCurrency
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
