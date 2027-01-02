package stint

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/revalidate"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func Lock(ctx context.Context, q *store.Queries, storeID ids.StoreID) (store.SellerStore, error) {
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

func RequireNotRetired(ctx context.Context, q *store.Queries, storeID ids.StoreID) error {
	if err := model.Positive(storeID); err != nil {
		return err
	}
	row, err := q.StoreByID(ctx, storeID)
	return judgeNotRetired(ctx, row, err)
}

func RequireNotRetiredShared(ctx context.Context, q *store.Queries, storeID ids.StoreID) error {
	if err := RequireNotRetired(ctx, q, storeID); err != nil {
		return err
	}
	row, err := q.LockStoreKeyShare(ctx, storeID)
	return judgeNotRetired(ctx, row, err)
}

func judgeNotRetired(ctx context.Context, row store.SellerStore, err error) error {
	if err != nil {
		return model.Error(ctx, err)
	}
	if row.RetiredAt != nil {
		return apperr.ForUser(apperr.KindNotFound, text.StintStoreRetired(uitext.LocaleFrom(ctx)))
	}
	return nil
}

func LockAccountOf(ctx context.Context, q *store.Queries, storeID ids.StoreID) (store.SellerStore, error) {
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

func Effective(ctx context.Context, q *store.Queries, accountID ids.AccountID, now time.Time) (*model.Sanctions, error) {
	byAccount, err := EffectiveMany(ctx, q, []ids.AccountID{accountID}, now)
	return byAccount[accountID], err
}

func EffectiveMany(ctx context.Context, q *store.Queries, accountIDs []ids.AccountID, now time.Time) (map[ids.AccountID]*model.Sanctions, error) {
	rows, err := q.EffectiveRestrictions(ctx, store.EffectiveRestrictionsParams{AccountIds: ids.UUIDs(accountIDs), Now: now})
	if err != nil {
		return nil, err
	}
	out := make(map[ids.AccountID]*model.Sanctions, len(accountIDs))
	for _, id := range accountIDs {
		out[id] = model.NoSanctions()
	}
	for _, r := range rows {
		add(out, store.EffectiveRestrictionsAllRow(r))
	}
	return out, nil
}

func EffectiveAll(ctx context.Context, q *store.Queries, now time.Time) (map[ids.AccountID]*model.Sanctions, error) {
	rows, err := q.EffectiveRestrictionsAll(ctx, now)
	if err != nil {
		return nil, err
	}
	out := map[ids.AccountID]*model.Sanctions{}
	for _, r := range rows {
		add(out, r)
	}
	return out, nil
}

func add(out map[ids.AccountID]*model.Sanctions, r store.EffectiveRestrictionsAllRow) {
	entry := model.EffectiveRestriction{SourceID: ids.From[ids.MeasureID](r.MeasureID), Kind: model.RestrictionKind(r.Kind)}
	if r.Basis != nil {
		entry.Basis = model.Basis(*r.Basis)
	}
	if r.TerminationGround != nil {
		ground := model.TerminationGround(*r.TerminationGround)
		entry.TerminationGround = &ground
	}
	if r.RiskGround != nil {
		ground := model.RiskGround(*r.RiskGround)
		entry.RiskGround = &ground
	}
	sanctions, ok := out[r.AccountID]
	if !ok {
		sanctions = model.NoSanctions()
	}
	sanctions.Restrictions = append(sanctions.Restrictions, entry)
	out[r.AccountID] = sanctions
}

func LockAccounts(ctx context.Context, q *store.Queries, accountIDs []ids.AccountID) error {
	ordered := slices.Clone(accountIDs)
	slices.SortFunc(ordered, ids.AccountID.Compare)
	for _, id := range slices.Compact(ordered) {
		if _, err := q.LockAccountStores(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func SuspendedAccounts(ctx context.Context, q *store.Queries, now time.Time) ([]ids.AccountID, error) {
	byAccount, err := EffectiveAll(ctx, q, now)
	if err != nil {
		return nil, err
	}
	out := make([]ids.AccountID, 0, len(byAccount))
	for id := range byAccount {
		out = append(out, id)
	}
	slices.SortFunc(out, ids.AccountID.Compare)
	return out, nil
}

func Derive(ctx context.Context, q *store.Queries, accountID ids.AccountID, now time.Time) (bool, error) {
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
	storeIDs := make([]ids.StoreID, len(stores))
	for i, s := range stores {
		storeIDs[i] = s.StoreID
	}
	rows, err := q.StoreRequirementFlags(ctx, ids.UUIDs(storeIDs))
	if err != nil {
		return err
	}
	byStore := make(map[ids.StoreID]model.Conditions, len(rows))
	for _, r := range rows {
		byStore[r.StoreID] = model.Conditions{
			Derived: true, Active: r.Active, NotClosing: r.NotClosing, KYCApproved: r.KycApproved, TransfersActive: r.TransfersActive,
			StoreName: r.HasStoreName, Logo: r.HasLogo, Address: r.HasAddress,
		}
	}
	for i := range stores {
		c, ok := byStore[stores[i].StoreID]
		if !ok {
			return fmt.Errorf("seller：店家 %s 沒有條件列（seller.store_requirement_flags）", stores[i].StoreID)
		}
		stores[i].Conditions = c
	}
	return nil
}

func WithClosures(ctx context.Context, q *store.Queries, stores []model.Store) error {
	var closed, closing []ids.StoreID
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
		rows, err := q.ClosingReasons(ctx, ids.UUIDs(closing))
		if err != nil {
			return err
		}
		byStore := make(map[ids.StoreID][]model.ClosingReason, len(closing))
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
	rows, err := q.CurrentStoreClosures(ctx, ids.UUIDs(closed))
	if err != nil {
		return err
	}
	reasonRows, err := q.CurrentStoreClosureReasons(ctx, ids.UUIDs(closed))
	if err != nil {
		return err
	}
	reasonsByStore := make(map[ids.StoreID][]store.SellerStoreClosureReason, len(closed))
	for _, r := range reasonRows {
		reasonsByStore[r.StoreID] = append(reasonsByStore[r.StoreID], r)
	}
	byStore := make(map[ids.StoreID]store.SellerStoreClosure, len(rows))
	for _, r := range rows {
		byStore[r.StoreID] = r
	}
	for i := range stores {
		if stores[i].Status != model.Closed {
			continue
		}
		r, ok := byStore[stores[i].StoreID]
		if !ok {
			return fmt.Errorf("seller：已關閉的 stint %s 沒有目前的關店紀錄", stores[i].StoreID)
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

func StampFirstExposed(ctx context.Context, q *store.Queries, storeID ids.StoreID, now time.Time) error {
	_, err := q.StampFirstExposedIfExposableByStore(ctx, store.StampFirstExposedIfExposableByStoreParams{StoreID: storeID.UUID(), Now: now})
	return err
}

func StampFirstExposedByAccount(ctx context.Context, q *store.Queries, accountID ids.AccountID, now time.Time) error {
	_, err := q.StampFirstExposedIfExposableByAccount(ctx, store.StampFirstExposedIfExposableByAccountParams{AccountID: accountID.UUID(), Now: now})
	return err
}

func InvalidateByID(ctx context.Context, q *store.Queries, enqueuer jobs.Enqueuer, storeID ids.StoreID) error {
	row, err := q.StoreByID(ctx, storeID)
	if err != nil {
		return err
	}
	return Invalidate(ctx, enqueuer, row)
}
