package profile

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/exposure"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/twaddr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Deps struct {
	DB     *db.DB
	Events *events.Bus
	Jobs   jobs.Enqueuer
	Media  model.Media

	Exposure *exposure.Service
	Now      func() time.Time
	Logger   *slog.Logger

	Audit *adminaudit.Log
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func errVersionConflict() error {
	return apperr.DeveloperOnly(apperr.KindVersionConflict, "store profile was modified")
}

func (s *Service) CurrentStore(ctx context.Context, accountID int64) (model.Store, error) {
	if err := model.Positive(accountID); err != nil {
		return model.Store{}, err
	}
	q := store.New(s.d.DB.Conn(ctx))
	row, err := q.CurrentStore(ctx, accountID)
	if err != nil {
		return model.Store{}, model.Error(ctx, err)
	}
	return stint.Load(ctx, q, row, s.d.Now().UTC())
}

func (s *Service) AccountStores(ctx context.Context, accountID int64) ([]model.Store, error) {
	if err := model.Positive(accountID); err != nil {
		return nil, err
	}
	q := store.New(s.d.DB.Conn(ctx))
	rows, err := q.StoresOfAccount(ctx, accountID)
	if err != nil {
		return nil, model.Error(ctx, err)
	}
	out := make([]model.Store, len(rows))
	now := s.d.Now().UTC()
	for i, row := range rows {
		if out[i], err = stint.Load(ctx, q, row, now); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Service) Store(ctx context.Context, storeID int64) (model.Store, error) {
	if err := model.Positive(storeID); err != nil {
		return model.Store{}, err
	}
	q := store.New(s.d.DB.Conn(ctx))
	row, err := q.StoreByID(ctx, storeID)
	if err != nil {
		return model.Store{}, model.Error(ctx, err)
	}
	return stint.Load(ctx, q, row, s.d.Now().UTC())
}

func (s *Service) StoreCurrency(ctx context.Context, storeID int64) (string, error) {
	if err := model.Positive(storeID); err != nil {
		return "", err
	}
	row, err := store.New(s.d.DB.Conn(ctx)).StoreByID(ctx, storeID)
	if err != nil {
		return "", model.Error(ctx, err)
	}
	return row.Currency, nil
}

func (s *Service) StoresByIDs(ctx context.Context, storeIDs []int64) ([]model.Store, error) {
	if err := model.BatchIDs(storeIDs); err != nil {
		return nil, err
	}
	if len(storeIDs) == 0 {
		return []model.Store{}, nil
	}
	q := store.New(s.d.DB.Conn(ctx))
	rows, err := q.StoresByIDs(ctx, storeIDs)
	if err != nil {
		return nil, err
	}
	ordered := inInputOrder(storeIDs, rows)
	if want := len(slices.Compact(slices.Sorted(slices.Values(storeIDs)))); len(ordered) != want {
		return nil, apperr.ForUser(apperr.KindNotFound, text.StoreNotFound(uitext.LocaleFrom(ctx)))
	}
	now := s.d.Now().UTC()
	out := make([]model.Store, len(ordered))
	for i, row := range ordered {
		if out[i], err = stint.Load(ctx, q, row, now); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Service) LockOpen(ctx context.Context, storeIDs []int64) error {
	if err := model.Positive(storeIDs...); err != nil {
		return err
	}
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("seller：LockOpen 必須在 transaction 內呼叫")
	}
	q := store.New(s.d.DB.Conn(ctx))
	ids, rows, err := listedStores(ctx, q, storeIDs)
	if err != nil {
		return err
	}
	order := make([]model.StoreAccount, len(rows))
	for i, r := range rows {
		order[i] = model.StoreAccount{StoreID: r.StoreID, AccountID: r.AccountID}
	}
	model.SortForLocking(order)
	for _, o := range order {
		if _, err := q.LockStoreShared(ctx, o.StoreID); err != nil {
			return model.Error(ctx, err)
		}
	}
	return s.judgeOpen(ctx, ids)
}

func (s *Service) RequireOpen(ctx context.Context, storeIDs []int64) error {
	if err := model.Positive(storeIDs...); err != nil {
		return err
	}
	ids, _, err := listedStores(ctx, store.New(s.d.DB.Conn(ctx)), storeIDs)
	if err != nil {
		return err
	}
	return s.judgeOpen(ctx, ids)
}

func listedStores(ctx context.Context, q *store.Queries, storeIDs []int64) ([]int64, []store.SellerStore, error) {
	ids := slices.Compact(slices.Sorted(slices.Values(storeIDs)))
	rows, err := q.StoresByIDs(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	if len(rows) != len(ids) {
		return nil, nil, apperr.ForUser(apperr.KindNotFound, text.StoreNotFound(uitext.LocaleFrom(ctx)))
	}
	return ids, rows, nil
}

func (s *Service) judgeOpen(ctx context.Context, ids []int64) error {
	open, err := s.exposed(ctx, ids)
	if err != nil {
		return err
	}
	if len(open) != len(ids) {
		return apperr.ForUser(apperr.KindFailedPrecondition, text.StoreNotOpen(uitext.LocaleFrom(ctx)))
	}
	return nil
}

func (s *Service) ExposableStores(ctx context.Context, storeIDs []int64) ([]model.ExposableStore, error) {
	exposed, err := s.exposed(ctx, storeIDs)
	if err != nil {
		return nil, err
	}
	out := make([]model.ExposableStore, len(exposed))
	for i, e := range exposed {
		out[i] = model.ExposableStore{StoreID: e.store.StoreID, PublishedAt: e.publishedAt}
	}
	return out, nil
}

func (s *Service) PublicStores(ctx context.Context, storeIDs []int64) ([]model.Store, error) {
	exposed, err := s.exposed(ctx, storeIDs)
	if err != nil {
		return nil, err
	}
	out := make([]model.Store, len(exposed))
	for i, e := range exposed {
		out[i] = e.store
	}
	return out, nil
}

func (s *Service) PublicStoreByCode(ctx context.Context, storeCode int64) (model.PublicStore, error) {
	if err := model.Positive(storeCode); err != nil {
		return model.PublicStore{}, err
	}
	q := store.New(s.d.DB.Conn(ctx))
	row, err := q.StoreByCode(ctx, storeCode)
	if err != nil {
		return model.PublicStore{}, model.Error(ctx, err)
	}
	exposed, err := s.exposedRows(ctx, q, []store.SellerStore{row})
	if err != nil {
		return model.PublicStore{}, err
	}
	if len(exposed) == 0 {
		return model.PublicStore{}, apperr.ForUser(apperr.KindNotFound, text.StoreNotFound(uitext.LocaleFrom(ctx)))
	}
	return publicStore(exposed[0], row.CreatedAt, row.PublicUpdatedAt), nil
}

func (s *Service) ListPublicStores(ctx context.Context, in model.ListPublicStoresInput) (model.PublicStorePage, error) {
	pageSize, err := pagination.PageSize(in.PageSize, 100, 1000)
	if err != nil {
		return model.PublicStorePage{}, err
	}
	size := int(pageSize)
	var after int64
	if in.After != nil {
		if !in.After.Valid() {
			return model.PublicStorePage{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "page_token is invalid")
		}
		after = in.After.StoreID
	}
	q := store.New(s.d.DB.Conn(ctx))
	candidates, err := q.ExposedStoresAfter(ctx, store.ExposedStoresAfterParams{AfterStoreID: after, At: s.d.Now().UTC(), BatchSize: pageSize + 1})
	if err != nil {
		return model.PublicStorePage{}, err
	}
	page := model.PublicStorePage{Items: make([]model.PublicStore, 0, size)}
	if len(candidates) > size {
		candidates = candidates[:size]
		page.Next = &model.PublicStoreCursor{StoreID: candidates[size-1].StoreID}
	}
	verdicts, err := s.classify(ctx, q, candidates)
	if err != nil {
		return model.PublicStorePage{}, err
	}
	for i, v := range verdicts {
		if v.exposable {
			c := candidates[i]
			page.Items = append(page.Items, publicStore(v.exposedStore, c.CreatedAt, c.PublicUpdatedAt))
		}
	}
	return page, nil
}

func publicStore(e exposedStore, createdAt time.Time, publicUpdatedAt *time.Time) model.PublicStore {
	return model.PublicStore{Store: e.store, UpdateTime: model.PublicStoreUpdateTime(createdAt, publicUpdatedAt)}
}

type exposedStore struct {
	store       model.Store
	publishedAt time.Time
}

func (s *Service) exposed(ctx context.Context, storeIDs []int64) ([]exposedStore, error) {
	if err := model.BatchIDs(storeIDs); err != nil {
		return nil, err
	}
	if len(storeIDs) == 0 {
		return []exposedStore{}, nil
	}
	q := store.New(s.d.DB.Conn(ctx))
	rows, err := q.StoresByIDs(ctx, storeIDs)
	if err != nil {
		return nil, err
	}
	return s.exposedRows(ctx, q, inInputOrder(storeIDs, rows))
}

func inInputOrder(storeIDs []int64, rows []store.SellerStore) []store.SellerStore {
	byID := make(map[int64]store.SellerStore, len(rows))
	for _, row := range rows {
		byID[row.StoreID] = row
	}
	out := make([]store.SellerStore, 0, len(rows))
	for _, id := range storeIDs {
		if row, ok := byID[id]; ok {
			out = append(out, row)
			delete(byID, id)
		}
	}
	return out
}

type classified struct {
	exposedStore
	exposable     bool
	firstExposed  bool
	hasPublicCard bool
	card          model.StoreCard
}

func (s *Service) classify(ctx context.Context, q *store.Queries, rows []store.SellerStore) ([]classified, error) {
	verdicts, err := s.d.Exposure.Classify(ctx, q, s.d.Now().UTC(), rows)
	if err != nil {
		return nil, err
	}
	now := s.d.Now().UTC()
	out := make([]classified, 0, len(rows))
	for i, row := range rows {
		published := now
		if row.FirstExposedAt != nil {
			published = *row.FirstExposedAt
		}
		out = append(out, classified{
			exposedStore:  exposedStore{store: verdicts[i].Store, publishedAt: published},
			exposable:     verdicts[i].Exposable,
			firstExposed:  model.HasPublicCard(row.FirstExposedAt, verdicts[i].Exposable),
			hasPublicCard: model.HasPublicCard(row.FirstExposedAt, verdicts[i].Exposable),
			card:          storeCard(row, verdicts[i].Exposable),
		})
	}
	return out, nil
}

func storeCard(row store.SellerStore, exposable bool) model.StoreCard {
	card := model.StoreCard{
		StoreID: row.StoreID, StoreCode: row.StoreCode, LogoKey: row.LogoKey, CoverKey: row.CoverKey,
		RegionCode: row.RegionCode, AdministrativeArea: row.AdministrativeArea, Locality: row.Locality,
		Status: model.CardStatusOf(model.Status(row.Status), exposable),
	}
	if card.Status == model.CardClosed {
		card.LogoKey, card.CoverKey = nil, nil
	}
	if row.StoreName != nil && *row.StoreName != "" {
		card.Name = row.StoreName
	}
	return card
}

func (s *Service) classifiedStores(ctx context.Context, storeIDs []int64) ([]classified, error) {
	if err := model.BatchIDs(storeIDs); err != nil {
		return nil, err
	}
	if len(storeIDs) == 0 {
		return []classified{}, nil
	}
	q := store.New(s.d.DB.Conn(ctx))
	rows, err := q.StoresByIDs(ctx, storeIDs)
	if err != nil {
		return nil, err
	}
	return s.classify(ctx, q, inInputOrder(storeIDs, rows))
}

func (s *Service) exposedRows(ctx context.Context, q *store.Queries, rows []store.SellerStore) ([]exposedStore, error) {
	all, err := s.classify(ctx, q, rows)
	if err != nil {
		return nil, err
	}
	out := make([]exposedStore, 0, len(all))
	for _, c := range all {
		if c.exposable {
			out = append(out, c.exposedStore)
		}
	}
	return out, nil
}

func (s *Service) StoreCards(ctx context.Context, storeIDs []int64) ([]model.StoreCard, error) {
	if err := model.BatchIDs(storeIDs); err != nil {
		return nil, err
	}
	if len(storeIDs) == 0 {
		return []model.StoreCard{}, nil
	}
	q := store.New(s.d.DB.Conn(ctx))
	rows, err := q.StoresByIDs(ctx, storeIDs)
	if err != nil {
		return nil, err
	}
	ordered := inInputOrder(storeIDs, rows)
	verdicts, err := s.classify(ctx, q, ordered)
	if err != nil {
		return nil, err
	}
	out := make([]model.StoreCard, 0, len(ordered))
	for i := range ordered {
		if !verdicts[i].hasPublicCard {
			continue
		}
		out = append(out, verdicts[i].card)
	}
	return out, nil
}

func (s *Service) UpdateProfile(ctx context.Context, in model.UpdateProfileInput, actor *delegatedactor.Actor) (model.Store, error) {
	if err := model.Positive(in.StoreID); err != nil {
		return model.Store{}, err
	}
	if in.ExpectedVersion <= 0 {
		return model.Store{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "expected version is required").On("ExpectedVersion")
	}
	changes := []imageChange{{kind: logo, field: "LogoToken", token: in.LogoToken}, {kind: cover, field: "CoverToken", token: in.CoverToken}}
	changes = slices.DeleteFunc(changes, func(c imageChange) bool { return c.token == "" })
	for _, c := range changes {
		if strings.TrimSpace(c.token) == "" {
			return model.Store{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "an image is required").On(c.field)
		}
	}
	if len(changes) > 0 && actor == nil {
		if err := model.Positive(in.UploaderID); err != nil {
			return model.Store{}, err
		}
	}
	updated, err := s.writeProfile(ctx, in, changes, actor)
	if err != nil {
		return model.Store{}, err
	}
	return updated, nil
}

type imageChange struct {
	kind  image
	field string
	token string
}

func (s *Service) mergeChecked(ctx context.Context, q *store.Queries, before model.Store, in model.UpdateProfileInput) (model.Profile, error) {
	merged := merge(before.Profile, in)
	if err := model.Normalize(uitext.LocaleFrom(ctx), &merged); err != nil {
		return model.Profile{}, err
	}
	if err := checkRequiredNotCleared(ctx, q, before, merged); err != nil {
		return model.Profile{}, err
	}
	return merged, nil
}

var requiredFieldMessages = map[string]func(uitext.Locale) uitext.Message{
	model.StoreFieldSupportEmail: text.ProfileSupportEmailLocked,
	model.StoreFieldAddress:      text.ProfileAddressLocked,
}

func checkRequiredNotCleared(ctx context.Context, q *store.Queries, before model.Store, merged model.Profile) error {
	if len(model.NewlyMissing(before.Profile, merged)) == 0 {
		return nil
	}
	var status model.KYCStatus
	if app, err := q.CurrentKYCApplication(ctx, before.StoreID); err == nil {
		status = model.KYCStatus(app.Status)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	cleared := model.ClearedLockedFields(before.Profile, merged, status)
	if len(cleared) == 0 {
		return nil
	}
	field := "SupportEmail"
	if cleared[0] == model.StoreFieldAddress {
		field = "address"
	}
	return apperr.ForUser(apperr.KindInvalidInput, requiredFieldMessages[cleared[0]](uitext.LocaleFrom(ctx))).On(field)
}

func uploaderFor(in model.UpdateProfileInput, actor *delegatedactor.Actor) media.Uploader {
	if actor != nil {
		return media.Uploader{ID: actor.AdminID, Admin: true, Store: in.StoreID}
	}
	return media.Uploader{ID: in.UploaderID}
}

func (s *Service) publishProfileWritten(ctx context.Context, st model.Store, fields []string, now time.Time, actor *delegatedactor.Actor) error {
	if actor == nil {
		return nil
	}
	w := model.StoreProfileWritten{
		OccurredAt: now, EventID: uuid.NewV7(), StoreID: st.StoreID, Version: st.Version, StoreName: st.StoreName, ChangedFields: fields, Actor: actor,
	}
	if len(fields) == 0 {
		return delegatedactor.Publish(ctx, s.d.Events, model.StoreProfileUpdateRepeated{StoreProfileWritten: w}, actor)
	}
	return delegatedactor.Publish(ctx, s.d.Events, model.StoreProfileUpdated{StoreProfileWritten: w}, actor)
}

func (s *Service) writeProfile(ctx context.Context, in model.UpdateProfileInput, changes []imageChange, actor *delegatedactor.Actor) (model.Store, error) {
	var updated model.Store
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		current, err := stint.Lock(ctx, q, in.StoreID)
		if err != nil {
			return err
		}
		if current.Version != in.ExpectedVersion {
			return errVersionConflict()
		}
		now := s.d.Now().UTC()
		before, err := stint.Load(ctx, q, current, now)
		if err != nil {
			return err
		}
		if err := model.Authorize(uitext.LocaleFrom(ctx), before, model.CapStorefrontWrite); err != nil {
			return err
		}
		merged, err := s.mergeChecked(ctx, q, before, in)
		if err != nil {
			return err
		}
		textChanged := !reflect.DeepEqual(merged, before.Profile)
		if !textChanged && len(changes) == 0 {
			updated = before
			return s.publishProfileWritten(ctx, before, nil, now, actor)
		}
		row, version := current, in.ExpectedVersion
		if textChanged {
			c := model.ColumnsOf(merged.Address)
			row, err = q.UpdateProfile(ctx, store.UpdateProfileParams{
				StoreID: in.StoreID, ExpectedVersion: version,
				StoreName: merged.StoreName, Description: merged.Description, ContactPhone: merged.ContactPhone,
				ContactName: merged.ContactName, ContactMobile: merged.ContactMobile, SupportEmail: merged.SupportEmail,
				RegionCode: c.RegionCode, PostalCode: c.PostalCode, AdministrativeArea: c.AdministrativeArea, Locality: c.Locality,
				AddressLine1: c.AddressLine1, AddressLine2: c.AddressLine2, Prize: merged.Prize,
				WebsiteUrl:          merged.WebsiteURL,
				OnboardingCompleted: merged.OnboardingCompleted, Now: now,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return errVersionConflict()
			}
			if err != nil {
				return err
			}
			version = row.Version
		}
		for _, c := range changes {
			assets, err := model.ConfirmAll(ctx, s.d.Media, uploaderFor(in, actor), []model.ConfirmItem{{Field: c.field, Token: c.token}}, media.VisibilityPublic)
			if err != nil {
				return err
			}
			asset := assets[0]
			row, err = c.kind.write(ctx, q, in.StoreID, version, asset, now)
			if errors.Is(err, pgx.ErrNoRows) {
				return errVersionConflict()
			}
			if err != nil {
				return err
			}
			version = row.Version
		}
		if len(changes) > 0 {
			retired := media.RetiredAssets(
				media.AssetIDs(logo.assetOf(current), cover.assetOf(current)),
				media.AssetIDs(logo.assetOf(row), cover.assetOf(row)))
			if len(retired) > 0 {
				if err := s.d.Media.MarkDeleted(ctx, retired); err != nil {
					return err
				}
			}
		}
		if err := s.changed(ctx, row); err != nil {
			return err
		}
		updated, err = stint.Load(ctx, q, row, now)
		if err != nil {
			return err
		}
		fields := model.ChangedProfileFields(before.Profile, merged)
		for _, c := range changes {
			fields = append(fields, c.kind.field)
		}
		return s.publishProfileWritten(ctx, updated, fields, now, actor)
	})
	return updated, err
}

func merge(p model.Profile, in model.UpdateProfileInput) model.Profile {
	if in.StoreName != nil {
		p.StoreName = *in.StoreName
	}
	for _, f := range []struct{ from, to **string }{
		{&in.Description, &p.Description}, {&in.ContactPhone, &p.ContactPhone},
		{&in.ContactName, &p.ContactName}, {&in.ContactMobile, &p.ContactMobile}, {&in.SupportEmail, &p.SupportEmail},
		{&in.Prize, &p.Prize},
		{&in.WebsiteURL, &p.WebsiteURL},
	} {
		if *f.from != nil {
			*f.to = model.Text(**f.from)
		}
	}
	if in.Address != nil {
		p.Address = model.AddressOrNil(in.Address)
	}
	return p
}

type image struct {
	field   string
	assetOf func(store.SellerStore) *uuid.UUID
	write   func(ctx context.Context, q *store.Queries, storeID, version int64, asset media.ConfirmedAsset, now time.Time) (store.SellerStore, error)
}

var (
	logo = image{field: model.StoreFieldLogo, assetOf: func(r store.SellerStore) *uuid.UUID { return r.LogoAssetID }, write: func(ctx context.Context, q *store.Queries, storeID, version int64, asset media.ConfirmedAsset, now time.Time) (store.SellerStore, error) {
		return q.UpdateLogo(ctx, store.UpdateLogoParams{StoreID: storeID, ExpectedVersion: version, LogoKey: &asset.ObjectKey, LogoAssetID: &asset.ID, Now: now})
	}}
	cover = image{field: model.StoreFieldCover, assetOf: func(r store.SellerStore) *uuid.UUID { return r.CoverAssetID }, write: func(ctx context.Context, q *store.Queries, storeID, version int64, asset media.ConfirmedAsset, now time.Time) (store.SellerStore, error) {
		return q.UpdateCover(ctx, store.UpdateCoverParams{StoreID: storeID, ExpectedVersion: version, CoverKey: &asset.ObjectKey, CoverAssetID: &asset.ID, Now: now})
	}}
)

func (s *Service) changed(ctx context.Context, row store.SellerStore) error {
	if err := stint.StampFirstExposed(ctx, store.New(s.d.DB.Conn(ctx)), row.StoreID, s.d.Now().UTC()); err != nil {
		return err
	}
	return stint.Invalidate(ctx, s.d.Jobs, row)
}

func (s *Service) CompleteOnboarding(ctx context.Context, storeID, expectedVersion int64) (model.Store, error) {
	if err := model.Positive(storeID); err != nil {
		return model.Store{}, err
	}
	if expectedVersion <= 0 {
		return model.Store{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "expected version is required").On("ExpectedVersion")
	}
	var updated model.Store
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		current, err := stint.Lock(ctx, q, storeID)
		if err != nil {
			return err
		}
		if current.Version != expectedVersion {
			return errVersionConflict()
		}
		now := s.d.Now().UTC()
		before, err := stint.Load(ctx, q, current, now)
		if err != nil {
			return err
		}
		if err := model.Authorize(uitext.LocaleFrom(ctx), before, model.CapStorefrontWrite); err != nil {
			return err
		}
		if before.OnboardingCompleted {
			updated = before
			return nil
		}
		p := before.Profile
		c := model.ColumnsOf(p.Address)
		row, err := q.UpdateProfile(ctx, store.UpdateProfileParams{
			StoreID: storeID, ExpectedVersion: expectedVersion,
			StoreName: p.StoreName, Description: p.Description, ContactPhone: p.ContactPhone,
			ContactName: p.ContactName, ContactMobile: p.ContactMobile, SupportEmail: p.SupportEmail,
			RegionCode: c.RegionCode, PostalCode: c.PostalCode, AdministrativeArea: c.AdministrativeArea, Locality: c.Locality,
			AddressLine1: c.AddressLine1, AddressLine2: c.AddressLine2, Prize: p.Prize,
			WebsiteUrl:          p.WebsiteURL,
			OnboardingCompleted: true, Now: now,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return errVersionConflict()
		}
		if err != nil {
			return err
		}
		if err := s.changed(ctx, row); err != nil {
			return err
		}
		updated, err = stint.Load(ctx, q, row, now)
		return err
	})
	return updated, err
}

func (s *Service) BatchStores(ctx context.Context, storeIDs []int64) ([]model.Store, error) {
	if err := model.BatchIDs(storeIDs); err != nil {
		return nil, err
	}
	if len(storeIDs) == 0 {
		return []model.Store{}, nil
	}
	q := store.New(s.d.DB.Conn(ctx))
	rows, err := q.StoresByIDs(ctx, storeIDs)
	if err != nil {
		return nil, err
	}
	stores, err := s.loadMany(ctx, q, inInputOrder(storeIDs, rows))
	if err != nil {
		return nil, err
	}
	return stores, nil
}

func (s *Service) loadMany(ctx context.Context, q *store.Queries, rows []store.SellerStore) ([]model.Store, error) {
	accountIDs := make([]int64, len(rows))
	for i, row := range rows {
		accountIDs[i] = row.AccountID
	}
	suspensions, err := stint.EffectiveMany(ctx, q, accountIDs, s.d.Now().UTC())
	if err != nil {
		return nil, err
	}
	out := make([]model.Store, len(rows))
	for i, row := range rows {
		out[i] = stint.ToStore(row)
		out[i].Sanctions = suspensions[row.AccountID]
	}
	if err := stint.WithConditions(ctx, q, out); err != nil {
		return nil, err
	}
	if err := stint.WithClosures(ctx, q, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) StoresWithExposure(ctx context.Context, storeIDs []int64) ([]model.StoreExposure, error) {
	all, err := s.classifiedStores(ctx, storeIDs)
	if err != nil {
		return nil, err
	}
	out := make([]model.StoreExposure, len(all))
	for i, c := range all {
		out[i] = model.StoreExposure{Store: c.store, Exposable: c.exposable, HasPublicCard: c.hasPublicCard}
	}
	return out, nil
}

func (s *Service) StoreFacts(ctx context.Context, storeID int64) (model.StoreFacts, error) {
	all, err := s.classifiedStores(ctx, []int64{storeID})
	if err != nil {
		return model.StoreFacts{}, err
	}
	facts := model.StoreFacts{StoreID: storeID}
	if len(all) == 1 {
		c := all[0]
		facts.Exists = true
		facts.Currency = c.store.Currency
		facts.Closed = c.store.Status == model.Closed
		facts.FirstExposed = c.firstExposed
		facts.Suspended = c.store.Suspended()
		facts.Closing = !c.store.Conditions.NotClosing
	}
	return facts, nil
}

func (s *Service) ResolvePrincipals(ctx context.Context, storeIDs []int64) (map[int64]int64, error) {
	if err := model.BatchIDs(storeIDs); err != nil {
		return nil, err
	}
	out := make(map[int64]int64, len(storeIDs))
	if len(storeIDs) == 0 {
		return out, nil
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).StoresByIDs(ctx, storeIDs)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.Status == string(model.Closed) {
			continue
		}
		out[row.StoreID] = row.AccountID
	}
	return out, nil
}

func (s *Service) StoreIDsByAccount(ctx context.Context, accountID int64) ([]int64, error) {
	if err := model.Positive(accountID); err != nil {
		return nil, err
	}
	ids, err := store.New(s.d.DB.Conn(ctx)).StoreIDsByAccount(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if ids == nil {
		ids = []int64{}
	}
	return ids, nil
}

func (s *Service) ExposableStoreIDsByCounty(ctx context.Context, countyCodes []string) (map[string][]int64, error) {
	known := make(map[string]bool)
	for _, c := range twaddr.Counties() {
		known[c.Code] = true
	}
	out := make(map[string][]int64, len(countyCodes))
	for _, code := range countyCodes {
		if !known[code] {
			return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "not a current county code: "+code)
		}
		out[code] = []int64{}
	}
	if len(countyCodes) == 0 {
		return out, nil
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).ExposableStoresByCounty(ctx, store.ExposableStoresByCountyParams{CountyCodes: countyCodes, At: s.d.Now().UTC()})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.CountyCode] = append(out[r.CountyCode], r.StoreID)
	}
	return out, nil
}

func AccountLookup(database *db.DB) func(context.Context, []int64) (map[int64]int64, error) {
	return func(ctx context.Context, storeIDs []int64) (map[int64]int64, error) {
		rows, err := store.New(database.Conn(ctx)).AccountIDsByStoreIDs(ctx, storeIDs)
		if err != nil {
			return nil, err
		}
		out := make(map[int64]int64, len(rows))
		for _, row := range rows {
			out[row.StoreID] = row.AccountID
		}
		return out, nil
	}
}
