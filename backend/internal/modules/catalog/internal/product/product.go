package product

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/description"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/restock"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const (
	kindGallery     = "GALLERY"
	kindDescription = "DESCRIPTION"
)

type Deps struct {
	DB               *db.DB
	NewID            func() uuid.UUID
	Now              func() time.Time
	Media            model.Media
	Events           *events.Bus
	HasActiveMeasure func(context.Context, uuid.UUID) (bool, error)
	HasOpenReview    func(context.Context, uuid.UUID) (bool, error)
	ShippingFeeSet   func(context.Context, int64) (bool, error)
	Screen           func(context.Context, uuid.UUID) error

	Restock *restock.Service
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) written(p model.Product, actor *delegatedactor.Actor) model.ProductWritten {
	return model.ProductWritten{EventID: uuid.NewV7(), OccurredAt: s.d.Now().UTC(), ProductID: p.ID, StoreID: p.StoreID, Title: p.Title, Version: p.Version, Actor: actor, Snapshot: p}
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

type errReplayed struct{ id uuid.UUID }

func (e errReplayed) Error() string { return "catalog: create replayed" }

func (s *Service) Create(ctx context.Context, storeID int64, uploader media.Uploader, requestID uuid.UUID, in model.ProductInput, actor *delegatedactor.Actor) (model.Product, error) {
	if storeID <= 0 {
		return model.Product{}, model.Invalid("StoreID", model.ReasonRequired)
	}
	if requestID == uuid.Nil() {
		return model.Product{}, model.Invalid("RequestID", model.ReasonRequired)
	}
	p, err := prepare(in)
	if err != nil {
		return model.Product{}, err
	}
	hash := inputHash(in)
	var out model.Product
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		if id, found, err := s.replayedCreate(ctx, q, storeID, requestID, hash); err != nil {
			return err
		} else if found {
			return errReplayed{id}
		}
		if err := s.confirmImages(ctx, uploader, &p); err != nil {
			return err
		}
		id, now := s.d.NewID(), s.d.Now()
		catName, err := s.leafCategoryText(ctx, q, p.categoryID)
		if err != nil {
			return err
		}
		n, err := q.InsertProduct(ctx, store.InsertProductParams{
			ID: id, StoreID: storeID, CategoryID: p.categoryID, Title: p.title, Description: []byte("[]"), Status: string(model.StatusDraft),
			LowStockThreshold: p.lowStock, RequestID: &requestID, RequestHash: hash, Now: now,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			existing, found, err := s.replayedCreate(ctx, q, storeID, requestID, hash)
			if err != nil {
				return err
			}
			if !found {
				return fmt.Errorf("catalog: product insert conflicted but request %s not found", requestID)
			}
			return errReplayed{existing}
		}
		if err := s.writeImages(ctx, q, id, nil, &p); err != nil {
			return err
		}
		descJSON, err := description.Encode(p.desc)
		if err != nil {
			return err
		}
		if err := q.UpdateProductContent(ctx, store.UpdateProductContentParams{
			ID: id, CategoryID: p.categoryID, Title: p.title, Description: descJSON, SearchableText: searchableText(p, catName), LowStockThreshold: p.lowStock, VersionBump: 0, Now: now,
		}); err != nil {
			return err
		}
		if err := s.writeOptions(ctx, q, id, p.axes); err != nil {
			return err
		}
		if _, err := s.writeSkus(ctx, q, id, nil, p.skus); err != nil {
			return err
		}
		if err := s.writeTags(ctx, q, id, p); err != nil {
			return err
		}
		if out, err = s.load(ctx, q, id, storeID, nil); err != nil {
			return err
		}
		return delegatedactor.Publish(ctx, s.d.Events, model.ProductCreated{ProductWritten: s.written(out, actor)}, actor)
	})
	var rep errReplayed
	if errors.As(err, &rep) {
		if actor != nil {
			return model.Product{}, model.ErrCreateReplayed
		}
		return s.Get(ctx, storeID, rep.id)
	}
	if errors.Is(err, media.ErrUploadAlreadyConfirmed) {
		id, found, rerr := s.replayedCreate(ctx, s.q(ctx), storeID, requestID, hash)
		if rerr != nil {
			return model.Product{}, rerr
		}
		if found {
			if actor != nil {
				return model.Product{}, model.ErrCreateReplayed
			}
			return s.Get(ctx, storeID, id)
		}
	}
	return out, err
}

func (s *Service) replayedCreate(ctx context.Context, q *store.Queries, storeID int64, requestID uuid.UUID, hash []byte) (uuid.UUID, bool, error) {
	row, err := q.GetProductByRequest(ctx, store.GetProductByRequestParams{StoreID: storeID, RequestID: &requestID})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil(), false, nil
	}
	if err != nil {
		return uuid.Nil(), false, err
	}
	if !bytes.Equal(row.RequestHash, hash) {
		return uuid.Nil(), false, model.ErrIdempotencyKeyReused
	}
	if row.DeletedAt != nil {
		return uuid.Nil(), false, model.ErrProductNotFound
	}
	return row.ID, true, nil
}

func (s *Service) Update(ctx context.Context, storeID int64, uploader media.Uploader, productID uuid.UUID, version int64, in model.ProductInput, actor *delegatedactor.Actor) (model.Product, error) {
	if version < 1 {
		return model.Product{}, model.Invalid("Etag", model.ReasonRequired)
	}
	p, err := prepare(in)
	if err != nil {
		return model.Product{}, err
	}
	var out model.Product
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		if err := s.confirmImages(ctx, uploader, &p); err != nil {
			return err
		}
		cur, err := s.lock(ctx, q, storeID, productID)
		if err != nil {
			return err
		}
		if cur.ContentVersion != version {
			return model.ErrVersionConflict
		}
		if model.ProductStatus(cur.Status) == model.StatusActive && len(p.gallery) == 0 {
			return model.ErrActiveRequiresGalleryImage
		}
		now := s.d.Now()
		catName, err := s.leafCategoryText(ctx, q, p.categoryID)
		if err != nil {
			return err
		}
		existing, err := q.ListProductImages(ctx, productID)
		if err != nil {
			return err
		}
		if err := s.writeImages(ctx, q, productID, existing, &p); err != nil {
			return err
		}
		descJSON, err := description.Encode(p.desc)
		if err != nil {
			return err
		}
		if err := q.UpdateProductContent(ctx, store.UpdateProductContentParams{
			ID: productID, CategoryID: p.categoryID, Title: p.title, Description: descJSON, SearchableText: searchableText(p, catName), LowStockThreshold: p.lowStock, VersionBump: 1, Now: now,
		}); err != nil {
			return err
		}
		if err := q.DeleteOptionValues(ctx, productID); err != nil {
			return err
		}
		if err := q.DeleteOptionAxes(ctx, productID); err != nil {
			return err
		}
		if err := s.writeOptions(ctx, q, productID, p.axes); err != nil {
			return err
		}
		live, err := q.LockLiveSkus(ctx, productID)
		if err != nil {
			return err
		}
		removed, err := s.writeSkus(ctx, q, productID, live, p.skus)
		if err != nil {
			return err
		}
		if err := s.d.Restock.SkusDeleted(ctx, removed); err != nil {
			return err
		}
		if err := q.DeleteProductHashtags(ctx, productID); err != nil {
			return err
		}
		if err := s.writeTags(ctx, q, productID, p); err != nil {
			return err
		}
		if out, err = s.load(ctx, q, productID, storeID, nil); err != nil {
			return err
		}
		if model.ProductStatus(cur.Status) != model.StatusDraft && (cur.Title != p.title || !sameAssets(existing, p)) {
			if err := s.d.Screen(ctx, productID); err != nil {
				return err
			}
		}
		return delegatedactor.Publish(ctx, s.d.Events, model.ProductUpdated{ProductWritten: s.written(out, actor)}, actor)
	})
	return out, err
}

func (s *Service) SetStatus(ctx context.Context, storeID int64, productID uuid.UUID, version int64, to model.ProductStatus, actor *delegatedactor.Actor) (model.Product, error) {
	if !to.Valid() {
		return model.Product{}, model.Invalid("Status", model.ReasonUnknown)
	}
	if version < 1 {
		return model.Product{}, model.Invalid("Etag", model.ReasonRequired)
	}
	var out model.Product
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.setStatus(ctx, storeID, productID, version, to, actor)
		return err
	})
	return out, err
}

func (s *Service) LockForEvidence(ctx context.Context, productID uuid.UUID) (model.Product, error) {
	if _, ok := db.TxFrom(ctx); !ok {
		return model.Product{}, errors.New("catalog: evidence product lock requires a transaction")
	}
	q := s.q(ctx)
	if _, err := q.LockProductForEvidence(ctx, productID); errors.Is(err, pgx.ErrNoRows) {
		return model.Product{}, model.ErrProductNotFound
	} else if err != nil {
		return model.Product{}, err
	}
	return s.loadScoped(ctx, q, productID, scope{admin: true})
}

func (s *Service) setStatus(ctx context.Context, storeID int64, productID uuid.UUID, version int64, to model.ProductStatus, actor *delegatedactor.Actor) (model.Product, error) {
	q := s.q(ctx)
	cur, err := s.lock(ctx, q, storeID, productID)
	if err != nil {
		return model.Product{}, err
	}
	from := model.ProductStatus(cur.Status)
	if to == model.StatusActive {
		pending, err := s.d.HasOpenReview(ctx, productID)
		if err != nil {
			return model.Product{}, err
		}
		if pending {
			return model.Product{}, model.ErrMatchReviewPending
		}
	}
	if from == to {
		out, err := s.load(ctx, q, productID, storeID, nil)
		if err != nil {
			return model.Product{}, err
		}
		w := s.written(out, actor)
		switch to {
		case model.StatusActive:
			return out, delegatedactor.Publish(ctx, s.d.Events, model.ProductPublishRepeated{ProductWritten: w}, actor)
		case model.StatusArchived:
			return out, delegatedactor.Publish(ctx, s.d.Events, model.ProductUnpublishRepeated{ProductWritten: w}, actor)
		case model.StatusDraft:
			return out, delegatedactor.Publish(ctx, s.d.Events, model.ProductDraftRepeated{ProductWritten: w}, actor)
		}
		return out, nil
	}
	if actor != nil && from == model.StatusDraft && to == model.StatusArchived {
		return model.Product{}, model.ErrNotPublished
	}
	if cur.ContentVersion != version {
		return model.Product{}, model.ErrVersionConflict
	}
	if to == model.StatusActive {
		covered, err := s.d.HasActiveMeasure(ctx, productID)
		if err != nil {
			return model.Product{}, err
		}
		if covered {
			return model.Product{}, model.ErrActiveMeasure
		}
		imgs, err := q.ListProductImages(ctx, productID)
		if err != nil {
			return model.Product{}, err
		}
		if !slices.ContainsFunc(imgs, func(i store.CatalogProductImage) bool { return i.Kind == kindGallery }) {
			return model.Product{}, model.ErrActiveRequiresGalleryImage
		}
		configured, err := s.d.ShippingFeeSet(ctx, storeID)
		if err != nil {
			return model.Product{}, err
		}
		if !configured {
			return model.Product{}, apperr.FailedPrecondition("%s", text.ProductShippingFeeRequired(uitext.LocaleFrom(ctx))).WithReason(apperr.ReasonShippingFeeNotConfigured)
		}
	}
	if err := q.SetProductStatus(ctx, store.SetProductStatusParams{ID: productID, Status: string(to), Now: s.d.Now()}); err != nil {
		return model.Product{}, err
	}
	out, err := s.load(ctx, q, productID, storeID, nil)
	if err != nil {
		return model.Product{}, err
	}
	w := s.written(out, actor)
	switch to {
	case model.StatusActive:
		if err := s.d.Restock.ProductActivated(ctx, productID); err != nil {
			return model.Product{}, err
		}
		if err := s.d.Screen(ctx, productID); err != nil {
			return model.Product{}, err
		}
		return out, delegatedactor.Publish(ctx, s.d.Events, model.ProductPublished{ProductWritten: w}, actor)
	case model.StatusArchived:
		return out, delegatedactor.Publish(ctx, s.d.Events, model.ProductUnpublished{ProductWritten: w}, actor)
	case model.StatusDraft:
		return out, delegatedactor.Publish(ctx, s.d.Events, model.ProductDrafted{ProductWritten: w}, actor)
	}
	return out, nil
}

func (s *Service) UnpublishMany(ctx context.Context, storeID int64, items []model.VersionedProduct, actor *delegatedactor.Actor) ([]model.UnpublishedItem, error) {
	if len(items) == 0 {
		return nil, model.Invalid("Items", model.ReasonRequired)
	}
	sorted := slices.Clone(items)
	slices.SortFunc(sorted, func(a, b model.VersionedProduct) int { return a.ProductID.Compare(b.ProductID) })
	for i, it := range sorted {
		switch {
		case it.Version < 1:
			return nil, model.Invalid("Etag", model.ReasonRequired)
		case i > 0 && sorted[i-1].ProductID == it.ProductID:
			return nil, model.Invalid("Items", model.ReasonDuplicate)
		}
	}
	var out []model.UnpublishedItem
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		var conflicts, drafts []uuid.UUID
		out = make([]model.UnpublishedItem, 0, len(sorted))
		var toArchive []uuid.UUID
		for _, it := range sorted {
			cur, err := s.lock(ctx, q, storeID, it.ProductID)
			if err != nil {
				return err
			}
			switch {
			case model.ProductStatus(cur.Status) == model.StatusArchived:
				out = append(out, model.UnpublishedItem{ProductID: it.ProductID, Title: cur.Title, VersionBefore: cur.ContentVersion, VersionAfter: cur.ContentVersion})
			case actor != nil && model.ProductStatus(cur.Status) == model.StatusDraft:
				drafts = append(drafts, it.ProductID)
			case cur.ContentVersion != it.Version:
				conflicts = append(conflicts, it.ProductID)
			default:
				toArchive = append(toArchive, it.ProductID)
				out = append(out, model.UnpublishedItem{ProductID: it.ProductID, Title: cur.Title, VersionBefore: it.Version, VersionAfter: cur.ContentVersion + 1, Changed: true})
			}
		}
		if len(drafts) > 0 {
			return &model.BatchNotPublishedError{ProductIDs: drafts}
		}
		if len(conflicts) > 0 {
			return &model.BatchVersionConflictError{ProductIDs: conflicts}
		}
		now := s.d.Now()
		for _, id := range toArchive {
			if err := q.SetProductStatus(ctx, store.SetProductStatusParams{ID: id, Status: string(model.StatusArchived), Now: now}); err != nil {
				return err
			}
		}
		return delegatedactor.Publish(ctx, s.d.Events, model.ProductsUnpublished{EventID: uuid.NewV7(), OccurredAt: now.UTC(), StoreID: storeID, Items: out, Actor: actor}, actor)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) Delete(ctx context.Context, storeID int64, productID uuid.UUID, version int64, actor *delegatedactor.Actor) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		cur, err := s.lock(ctx, q, storeID, productID)
		if errors.Is(err, model.ErrProductNotFound) && actor == nil {
			deleted, derr := q.OwnProductDeleted(ctx, store.OwnProductDeletedParams{ID: productID, StoreID: storeID})
			if derr != nil {
				return derr
			}
			if deleted {
				return nil
			}
		}
		if err != nil {
			return err
		}
		if version != 0 && cur.ContentVersion != version {
			return model.ErrVersionConflict
		}
		var before model.Product
		if actor != nil {
			if before, err = s.load(ctx, q, productID, storeID, nil); err != nil {
				return err
			}
		}
		now := s.d.Now()
		live, err := q.LockLiveSkus(ctx, productID)
		if err != nil {
			return err
		}
		if err := q.SoftDeleteLiveSkus(ctx, store.SoftDeleteLiveSkusParams{ProductID: productID, Now: &now}); err != nil {
			return err
		}
		if err := q.SoftDeleteProduct(ctx, store.SoftDeleteProductParams{ID: productID, Now: &now}); err != nil {
			return err
		}
		ids := make([]uuid.UUID, len(live))
		for i, l := range live {
			ids[i] = l.ID
		}
		if err := s.d.Restock.SkusDeleted(ctx, ids); err != nil || actor == nil {
			return err
		}
		return delegatedactor.Publish(ctx, s.d.Events, model.ProductDeleted{ProductWritten: s.written(before, actor)}, actor)
	})
}

func (s *Service) lock(ctx context.Context, q *store.Queries, storeID int64, productID uuid.UUID) (store.LockOwnProductRow, error) {
	row, err := q.LockOwnProduct(ctx, store.LockOwnProductParams{ID: productID, StoreID: storeID})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, model.ErrProductNotFound
	}
	return row, err
}

func (s *Service) leafCategoryText(ctx context.Context, q *store.Queries, id uuid.UUID) (string, error) {
	leaf, err := q.IsLeafCategory(ctx, id)
	if err != nil {
		return "", err
	}
	if !leaf {
		return "", model.Invalid("CategoryID", model.ReasonInvalid)
	}
	c, err := q.GetCategory(ctx, id)
	if err != nil {
		return "", err
	}
	var name map[string]string
	if err := json.Unmarshal(c.Name, &name); err != nil {
		return "", fmt.Errorf("catalog: decode category name: %w", err)
	}
	if name["en"] != "" {
		return name["en"], nil
	}
	return name["zh-TW"], nil
}

func searchableText(p prepared, categoryName string) string {
	parts := []string{p.title, description.Text(p.desc)}
	for _, t := range p.tags {
		parts = append(parts, t.Name)
	}
	for _, a := range p.axes {
		parts = append(parts, a.Name)
		parts = append(parts, a.Values...)
	}
	parts = append(parts, categoryName)
	return strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), " ")
}

func (s *Service) writeOptions(ctx context.Context, q *store.Queries, id uuid.UUID, axes []model.Axis) error {
	for i, a := range axes {
		pos := int32(i + 1)
		if err := q.InsertOptionAxis(ctx, store.InsertOptionAxisParams{ProductID: id, Position: pos, Name: a.Name}); err != nil {
			return err
		}
		for j, v := range a.Values {
			if err := q.InsertOptionValue(ctx, store.InsertOptionValueParams{ProductID: id, AxisPosition: pos, Position: int32(j), Value: v}); err != nil {
				return err
			}
		}
	}
	return nil
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (s *Service) writeSkus(ctx context.Context, q *store.Queries, id uuid.UUID, live []store.LockLiveSkusRow, in []model.SkuInput) ([]uuid.UUID, error) {
	now := s.d.Now()
	byCombo := make(map[[2]string]store.LockLiveSkusRow, len(live))
	for _, l := range live {
		byCombo[[2]string{deref(l.Option1Value), deref(l.Option2Value)}] = l
	}
	for _, sk := range in {
		key := [2]string{sk.Option1, sk.Option2}
		if cur, ok := byCombo[key]; ok {
			delete(byCombo, key)
			if err := q.UpdateSkuPrices(ctx, store.UpdateSkuPricesParams{ID: cur.ID, Price: sk.Price, CompareAtPrice: sk.CompareAtPrice, Now: now}); err != nil {
				return nil, err
			}
			continue
		}
		if err := q.InsertSku(ctx, store.InsertSkuParams{
			ID: s.d.NewID(), ProductID: id, Option1Value: optional(sk.Option1), Option2Value: optional(sk.Option2),
			Price: sk.Price, CompareAtPrice: sk.CompareAtPrice, StockQty: sk.StockQty, Now: now,
		}); err != nil {
			return nil, err
		}
	}
	var removed []uuid.UUID
	for _, l := range live {
		if _, ok := byCombo[[2]string{deref(l.Option1Value), deref(l.Option2Value)}]; !ok {
			continue
		}
		if err := q.SoftDeleteSku(ctx, store.SoftDeleteSkuParams{ID: l.ID, Now: &now}); err != nil {
			return nil, err
		}
		removed = append(removed, l.ID)
	}
	n, err := q.RecomputePriceRange(ctx, store.RecomputePriceRangeParams{ID: id, Now: now})
	if err != nil {
		return nil, err
	}
	if n != 1 {
		return nil, fmt.Errorf("catalog: price range of product %s not recomputed", id)
	}
	return removed, nil
}

func (s *Service) writeTags(ctx context.Context, q *store.Queries, id uuid.UUID, p prepared) error {
	for i, t := range p.tags {
		if err := q.InsertProductHashtag(ctx, store.InsertProductHashtagParams{ProductID: id, Name: t.Name, DisplayName: t.Display, Position: int32(i)}); err != nil {
			return err
		}
	}
	return nil
}

type imageSlot struct {
	field string
	kind  string
	ref   *model.Image
}

func imageSlots(p *prepared) []imageSlot {
	var slots []imageSlot
	for i := range p.gallery {
		slots = append(slots, imageSlot{field: fmt.Sprintf("Gallery[%d]", i), kind: kindGallery, ref: &p.gallery[i]})
	}
	for i, ref := range description.ImageRefs(p.desc) {
		slots = append(slots, imageSlot{field: fmt.Sprintf("Description.Image[%d]", i), kind: kindDescription, ref: ref})
	}
	return slots
}

func (s *Service) confirmImages(ctx context.Context, uploader media.Uploader, p *prepared) error {
	var items []media.ConfirmItem
	var confirming []*imageSlot
	slots := imageSlots(p)
	for i := range slots {
		if sl := &slots[i]; sl.ref.Token != "" {
			items = append(items, media.ConfirmItem{Field: sl.field + ".Token", Token: sl.ref.Token})
			confirming = append(confirming, sl)
		}
	}
	if len(items) == 0 {
		return nil
	}
	assets, err := media.ConfirmFields(ctx, s.d.Media, uploader, items, media.VisibilityPublic)
	if err != nil {
		return err
	}
	p.confirmed = make(map[uuid.UUID]bool, len(assets))
	for i, sl := range confirming {
		sl.ref.AssetID, sl.ref.ObjectKey, sl.ref.Token = assets[i].ID, assets[i].ObjectKey, ""
		p.confirmed[assets[i].ID] = true
	}
	return nil
}

func (s *Service) writeImages(ctx context.Context, q *store.Queries, id uuid.UUID, existing []store.CatalogProductImage, p *prepared) error {
	slots := imageSlots(p)
	byAsset := make(map[uuid.UUID]store.CatalogProductImage, len(existing))
	var before []uuid.UUID
	for _, e := range existing {
		byAsset[e.AssetID] = e
		before = append(before, e.AssetID)
	}
	for i := range slots {
		sl := &slots[i]
		if p.confirmed[sl.ref.AssetID] {
			continue
		}
		cur, ok := byAsset[sl.ref.AssetID]
		if !ok {
			return model.Invalid(sl.field+".AssetID", model.ReasonUnknown)
		}
		sl.ref.ObjectKey = cur.ObjectKey
	}
	if err := q.DeleteProductImages(ctx, id); err != nil {
		return err
	}
	var after []uuid.UUID
	pos := map[string]int32{}
	for _, sl := range slots {
		if slices.Contains(after, sl.ref.AssetID) {
			return model.Invalid(sl.field, model.ReasonDuplicate)
		}
		after = append(after, sl.ref.AssetID)
		if err := q.InsertProductImage(ctx, store.InsertProductImageParams{
			ProductID: id, Kind: sl.kind, Position: pos[sl.kind], AssetID: sl.ref.AssetID, ObjectKey: sl.ref.ObjectKey, Alt: sl.ref.Alt,
		}); err != nil {
			return err
		}
		pos[sl.kind]++
	}
	if retired := media.RetiredAssets(before, after); len(retired) > 0 {
		return s.d.Media.MarkDeleted(ctx, retired)
	}
	return nil
}

func sameAssets(existing []store.CatalogProductImage, p prepared) bool {
	before := make([]uuid.UUID, 0, len(existing))
	for _, e := range existing {
		before = append(before, e.AssetID)
	}
	slots := imageSlots(&p)
	after := make([]uuid.UUID, 0, len(slots))
	for _, sl := range slots {
		after = append(after, sl.ref.AssetID)
	}
	cmp := func(a, b uuid.UUID) int { return a.Compare(b) }
	slices.SortFunc(before, cmp)
	slices.SortFunc(after, cmp)
	return slices.Equal(slices.Compact(before), slices.Compact(after))
}

func inputHash(in model.ProductInput) []byte {
	h := idempotency.New()
	h.Put("create-product", in.Title, in.CategoryID.String(), strconv.Itoa(len(in.Hashtags)))
	h.Put(in.Hashtags...)
	if in.LowStockThreshold == nil {
		h.Put("-")
	} else {
		h.Put(strconv.Itoa(int(*in.LowStockThreshold)))
	}
	putImage := func(img model.Image) { h.Put(img.Token, img.AssetID.String(), img.Alt) }
	h.Put("gallery", strconv.Itoa(len(in.Gallery)))
	for _, img := range in.Gallery {
		putImage(img)
	}
	h.Put("description", strconv.Itoa(len(in.Description)))
	for _, b := range in.Description {
		h.Put(string(b.Kind), b.Text, strconv.Itoa(len(b.Items)))
		h.Put(b.Items...)
		if b.Image != nil {
			putImage(*b.Image)
		} else {
			h.Put("-")
		}
		h.Put(strconv.Itoa(len(b.Rows)))
		for _, r := range b.Rows {
			h.Put(strconv.Itoa(len(r)))
			h.Put(r...)
		}
	}
	h.Put("axes", strconv.Itoa(len(in.Axes)))
	for _, a := range in.Axes {
		h.Put(a.Name, strconv.Itoa(len(a.Values)))
		h.Put(a.Values...)
	}
	h.Put("skus", strconv.Itoa(len(in.Skus)))
	for _, k := range in.Skus {
		cmp := "-"
		if k.CompareAtPrice != nil {
			cmp = strconv.FormatInt(*k.CompareAtPrice, 10)
		}
		h.Put(k.Option1, k.Option2, strconv.FormatInt(k.Price, 10), cmp, strconv.Itoa(int(k.StockQty)))
	}
	return h.Sum()
}

func (s *Service) StockWritten(ctx context.Context, storeID int64, productID uuid.UUID, set bool, actor *delegatedactor.Actor) error {
	out, err := s.load(ctx, s.q(ctx), productID, storeID, nil)
	if err != nil {
		return err
	}
	w := s.written(out, actor)
	if set {
		return delegatedactor.Publish(ctx, s.d.Events, model.ProductStockSet{ProductWritten: w}, actor)
	}
	return delegatedactor.Publish(ctx, s.d.Events, model.ProductStockAdjusted{ProductWritten: w}, actor)
}
