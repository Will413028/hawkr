package stint

import (
	"context"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/revalidate"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func Lock(ctx context.Context, q *store.Queries, storeID int64) (store.SellerStore, error) {
	if err := model.Positive(storeID); err != nil {
		return store.SellerStore{}, err
	}
	row, err := q.LockStore(ctx, storeID)
	if err != nil {
		return row, model.Error(ctx, err)
	}
	if row.Status == string(model.Closed) {
		return row, apperr.ForUser(apperr.KindNotFound, text.StintStoreClosed(uitext.LocaleFrom(ctx)))
	}
	return row, nil
}

func RequireNotRetiredShared(ctx context.Context, q *store.Queries, storeID int64) error {
	if err := model.Positive(storeID); err != nil {
		return err
	}
	plain, err := q.StoreByID(ctx, storeID)
	if err != nil {
		return model.Error(ctx, err)
	}
	if plain.RetiredAt != nil {
		return apperr.ForUser(apperr.KindNotFound, text.StintStoreRetired(uitext.LocaleFrom(ctx)))
	}
	row, err := q.LockStoreKeyShare(ctx, storeID)
	if err != nil {
		return model.Error(ctx, err)
	}
	if row.RetiredAt != nil {
		return apperr.ForUser(apperr.KindNotFound, text.StintStoreRetired(uitext.LocaleFrom(ctx)))
	}
	return nil
}

func LockAccountOf(ctx context.Context, q *store.Queries, storeID int64) (store.SellerStore, error) {
	if err := model.Positive(storeID); err != nil {
		return store.SellerStore{}, err
	}
	owner, err := q.StoreByID(ctx, storeID)
	if err != nil {
		return store.SellerStore{}, model.Error(ctx, err)
	}
	rows, err := q.LockAccountStores(ctx, owner.AccountID)
	if err != nil {
		return store.SellerStore{}, err
	}
	for _, row := range rows {
		if row.StoreID == storeID {
			return row, nil
		}
	}
	return store.SellerStore{}, apperr.ForUser(apperr.KindNotFound, text.StintStoreMissing(uitext.LocaleFrom(ctx)))
}

func Effective(ctx context.Context, q *store.Queries, accountID int64, now time.Time) (*model.Sanctions, error) {
	byAccount, err := EffectiveMany(ctx, q, []int64{accountID}, now)
	return byAccount[accountID], err
}

func EffectiveMany(ctx context.Context, q *store.Queries, accountIDs []int64, now time.Time) (map[int64]*model.Sanctions, error) {
	rows, err := q.EffectiveRestrictions(ctx, store.EffectiveRestrictionsParams{AccountIds: accountIDs, Now: now})
	if err != nil {
		return nil, err
	}
	out := make(map[int64]*model.Sanctions, len(accountIDs))
	for _, id := range accountIDs {
		out[id] = model.NoSanctions()
	}
	for _, r := range rows {
		add(out, store.EffectiveRestrictionsAllRow(r))
	}
	return out, nil
}

func EffectiveAll(ctx context.Context, q *store.Queries, now time.Time) (map[int64]*model.Sanctions, error) {
	rows, err := q.EffectiveRestrictionsAll(ctx, now)
	if err != nil {
		return nil, err
	}
	out := map[int64]*model.Sanctions{}
	for _, r := range rows {
		add(out, r)
	}
	return out, nil
}

func add(out map[int64]*model.Sanctions, r store.EffectiveRestrictionsAllRow) {
	entry := model.EffectiveMeasure{MeasureID: r.MeasureID, Kind: model.RestrictionKind(r.Kind).MeasureKind()}
	if r.LegacyBasis != nil {
		entry.Basis = model.Basis(*r.LegacyBasis)
	}
	if r.LegacyTerminationGround != nil {
		ground := model.TerminationGround(*r.LegacyTerminationGround)
		entry.TerminationGround = &ground
	}
	if r.LegacyRiskGround != nil {
		ground := model.RiskGround(*r.LegacyRiskGround)
		entry.RiskGround = &ground
	}
	sanctions, ok := out[r.AccountID]
	if !ok {
		sanctions = model.NoSanctions()
	}
	sanctions.Measures = append(sanctions.Measures, entry)
	out[r.AccountID] = sanctions
}

func LockAccounts(ctx context.Context, q *store.Queries, accountIDs []int64) error {
	ids := slices.Clone(accountIDs)
	slices.Sort(ids)
	for _, id := range slices.Compact(ids) {
		if _, err := q.LockAccountStores(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func SuspendedAccounts(ctx context.Context, q *store.Queries, now time.Time) ([]int64, error) {
	byAccount, err := EffectiveAll(ctx, q, now)
	if err != nil {
		return nil, err
	}
	out := make([]int64, 0, len(byAccount))
	for id := range byAccount {
		out = append(out, id)
	}
	slices.Sort(out)
	return out, nil
}

func ActiveMeasureIDs(ctx context.Context, q *store.Queries, accountID int64, now time.Time) ([]uuid.UUID, error) {
	var account *int64
	if accountID != 0 {
		account = &accountID
	}
	ids, err := q.ActiveMeasureIDs(ctx, store.ActiveMeasureIDsParams{Now: now, AccountID: account})
	if ids == nil {
		ids = []uuid.UUID{}
	}
	return ids, err
}

func ScheduledMeasureIDs(ctx context.Context, q *store.Queries, accountID int64, now time.Time) ([]uuid.UUID, error) {
	var account *int64
	if accountID != 0 {
		account = &accountID
	}
	ids, err := q.ScheduledMeasureIDs(ctx, store.ScheduledMeasureIDsParams{Now: now, AccountID: account})
	if ids == nil {
		ids = []uuid.UUID{}
	}
	return ids, err
}

func Derive(ctx context.Context, q *store.Queries, accountID int64, now time.Time) (bool, error) {
	sanctions, err := Effective(ctx, q, accountID, now)
	return sanctions.Suspended(), err
}

func Load(ctx context.Context, q *store.Queries, row store.SellerStore, now time.Time) (model.Store, error) {
	sanctions, err := Effective(ctx, q, row.AccountID, now)
	if err != nil {
		return model.Store{}, err
	}
	out := ToStore(row)
	out.Sanctions = sanctions
	one := []model.Store{out}
	if err := WithConditions(ctx, q, one); err != nil {
		return model.Store{}, err
	}
	if err := WithClosures(ctx, q, one); err != nil {
		return model.Store{}, err
	}
	return one[0], nil
}

func StoreAddress(row store.SellerStore) *postaladdr.Address {
	return model.AddressColumns{
		RegionCode: row.RegionCode, PostalCode: row.PostalCode, AdministrativeArea: row.AdministrativeArea,
		Locality: row.Locality, AddressLine1: row.AddressLine1, AddressLine2: row.AddressLine2,
	}.Address()
}

func ToStore(row store.SellerStore) model.Store {
	storeName := ""
	if row.StoreName != nil {
		storeName = *row.StoreName
	}
	out := model.Store{
		Profile: model.Profile{
			StoreName:           storeName,
			Description:         row.Description,
			ContactPhone:        row.ContactPhone,
			ContactName:         row.ContactName,
			ContactMobile:       row.ContactMobile,
			SupportEmail:        row.SupportEmail,
			Address:             StoreAddress(row),
			Prize:               row.Prize,
			WebsiteURL:          row.WebsiteUrl,
			OnboardingCompleted: row.OnboardingCompleted,
		},
		StoreID:   row.StoreID,
		StoreCode: row.StoreCode,
		AccountID: row.AccountID,
		Version:   row.Version,
		Currency:  row.Currency,
		Status:    model.Status(row.Status),
		LogoKey:   row.LogoKey,
		CoverKey:  row.CoverKey,
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
	return out
}

func WithConditions(ctx context.Context, q *store.Queries, stores []model.Store) error {
	if len(stores) == 0 {
		return nil
	}
	ids := make([]int64, len(stores))
	for i, s := range stores {
		ids[i] = s.StoreID
	}
	rows, err := q.StoreRequirementFlags(ctx, ids)
	if err != nil {
		return err
	}
	byStore := make(map[int64]model.Conditions, len(rows))
	for _, r := range rows {
		byStore[r.StoreID] = model.Conditions{
			Derived: true, Active: r.Active, NotClosing: r.NotClosing, KYCApproved: r.KycApproved, TransfersActive: r.TransfersActive,
			StoreName: r.HasStoreName, Logo: r.HasLogo, Address: r.HasAddress,
		}
	}
	for i := range stores {
		c, ok := byStore[stores[i].StoreID]
		if !ok {
			return fmt.Errorf("seller：店家 %d 沒有條件列（seller.store_requirement_flags）", stores[i].StoreID)
		}
		stores[i].Conditions = c
	}
	return nil
}

func WithClosures(ctx context.Context, q *store.Queries, stores []model.Store) error {
	var closed, closing []int64
	for _, s := range stores {
		switch s.Status {
		case model.Closed:
			closed = append(closed, s.StoreID)
		case model.Closing:
			closing = append(closing, s.StoreID)
		case model.Active:
		}
	}
	if len(closing) > 0 {
		rows, err := q.ClosingReasons(ctx, closing)
		if err != nil {
			return err
		}
		byStore := make(map[int64][]model.ClosingReason, len(closing))
		for _, r := range rows {
			byStore[r.StoreID] = append(byStore[r.StoreID], model.ClosingReason{Kind: model.ClosedBy(r.Kind), SourceID: r.SourceID, CancelUnshippedOrders: r.CancelUnshippedOrders})
		}
		for i := range stores {
			if stores[i].Status == model.Closing {
				stores[i].ClosingReasons = byStore[stores[i].StoreID]
			}
		}
	}
	if len(closed) == 0 {
		return nil
	}
	rows, err := q.CurrentStoreClosures(ctx, closed)
	if err != nil {
		return err
	}
	reasonRows, err := q.CurrentStoreClosureReasons(ctx, closed)
	if err != nil {
		return err
	}
	reasonsByStore := make(map[int64][]store.SellerStoreClosureReason, len(closed))
	for _, r := range reasonRows {
		reasonsByStore[r.StoreID] = append(reasonsByStore[r.StoreID], r)
	}
	byStore := make(map[int64]store.SellerStoreClosure, len(rows))
	for _, r := range rows {
		byStore[r.StoreID] = r
	}
	for i := range stores {
		if stores[i].Status != model.Closed {
			continue
		}
		r, ok := byStore[stores[i].StoreID]
		if !ok {
			return fmt.Errorf("seller：已關閉的 stint %d 沒有目前的關店紀錄", stores[i].StoreID)
		}
		closure := ToClosure(r, reasonsByStore[stores[i].StoreID])
		stores[i].Closure = &closure
		stores[i].ClosingReasons = closure.ReasonList()
	}
	return nil
}

func ToClosure(r store.SellerStoreClosure, rows []store.SellerStoreClosureReason) model.Closure {
	closure := model.Closure{ClosedAt: r.ClosedAt}
	for _, row := range rows {
		kind := model.ClosedBy(row.Kind)
		if !slices.Contains(closure.Reasons, kind) {
			closure.Reasons = append(closure.Reasons, kind)
		}
		if kind == model.ClosedByTermination {
			closure.TerminationMeasureIDs = append(closure.TerminationMeasureIDs, row.SourceID)
		}
	}
	return closure
}

func Invalidate(ctx context.Context, enqueuer jobs.Enqueuer, row store.SellerStore) error {
	return enqueuer.Enqueue(ctx, revalidate.Args{Tags: revalidate.StoreTags(row.StoreID, row.StoreCode)}, nil)
}

func StampFirstExposed(ctx context.Context, q *store.Queries, storeID int64, now time.Time) error {
	_, err := q.StampFirstExposedIfExposableByStore(ctx, store.StampFirstExposedIfExposableByStoreParams{StoreID: storeID, Now: now})
	return err
}

func StampFirstExposedByAccount(ctx context.Context, q *store.Queries, accountID int64, now time.Time) error {
	_, err := q.StampFirstExposedIfExposableByAccount(ctx, store.StampFirstExposedIfExposableByAccountParams{AccountID: accountID, Now: now})
	return err
}

func InvalidateByID(ctx context.Context, q *store.Queries, enqueuer jobs.Enqueuer, storeID int64) error {
	row, err := q.StoreByID(ctx, storeID)
	if err != nil {
		return err
	}
	return Invalidate(ctx, enqueuer, row)
}
