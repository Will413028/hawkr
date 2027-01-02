package profile

import (
	"context"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
)

func (s *Service) AdminList(ctx context.Context, in model.StoreListInput) (model.StorePage, error) {
	size, err := pagination.PageSize(in.PageSize, 20, 100)
	if err != nil {
		return model.StorePage{}, err
	}
	statuses := in.Statuses
	if len(statuses) == 0 {
		statuses = []model.Status{model.Active, model.Closing}
	}
	params := store.AdminStoresParams{PageSize: size + 1, QueryPattern: model.LikePattern(in.Query), KycAwaitingReview: in.KYCAwaitingReview, Now: s.d.Now().UTC()}
	for _, status := range statuses {
		if !slices.Contains(model.StatusValues(), status) {
			return model.StorePage{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "store status is invalid").On("Statuses")
		}
		params.Statuses = append(params.Statuses, string(status))
	}
	if code, ok := storeCode(in.Query); ok {
		params.StoreCode = &code
	}
	if in.KYCStatus != nil {
		if !slices.Contains(filterableKYCStatuses, *in.KYCStatus) {
			return model.StorePage{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "application status is invalid").On("KYCStatus")
		}
		status := string(*in.KYCStatus)
		params.KycStatus = &status
	}
	if in.AccountID != nil {
		if err := model.NonNil(*in.AccountID); err != nil {
			return model.StorePage{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "account ID is invalid").On("AccountID")
		}
		accountID := in.AccountID.UUID()
		params.AccountID = &accountID
	}
	params.SuspendedAccounts = []uuid.UUID{}
	if in.Suspended != nil {
		params.Suspended = in.Suspended
		accounts, err := stint.SuspendedAccounts(ctx, store.New(s.d.DB.Conn(ctx)), s.d.Now().UTC())
		if err != nil {
			return model.StorePage{}, err
		}
		params.SuspendedAccounts = ids.UUIDs(accounts)
	}
	if in.After != nil {
		params.AfterCreatedAt, params.AfterID = &in.After.CreatedAt, ids.UUIDPtr(&in.After.StoreID)
	}
	q := store.New(s.d.DB.Conn(ctx))
	rows, err := q.AdminStores(ctx, params)
	if err != nil {
		return model.StorePage{}, err
	}
	hasMore := len(rows) > int(size)
	if hasMore {
		rows = rows[:size]
	}
	page := model.StorePage{Items: make([]model.StoreListItem, 0, len(rows))}
	if len(rows) == 0 {
		return page, nil
	}
	storeIDs, accountIDs := make([]ids.StoreID, len(rows)), make([]ids.AccountID, len(rows))
	for i, row := range rows {
		storeIDs[i], accountIDs[i] = row.StoreID, row.AccountID
	}
	suspensions, err := stint.EffectiveMany(ctx, q, accountIDs, s.d.Now().UTC())
	if err != nil {
		return model.StorePage{}, err
	}
	applications, err := q.CurrentKYCStatuses(ctx, ids.UUIDs(storeIDs))
	if err != nil {
		return model.StorePage{}, err
	}
	kycStatuses := make(map[ids.StoreID]model.KYCStatus, len(applications))
	for _, a := range applications {
		kycStatuses[a.StoreID] = model.KYCStatus(a.Status)
	}
	for _, row := range rows {
		item := model.StoreListItem{Store: stint.ToStore(row)}
		item.Store.Sanctions = suspensions[row.AccountID]
		if status, ok := kycStatuses[row.StoreID]; ok {
			item.KYCStatus = &status
		}
		page.Items = append(page.Items, item)
	}
	listed := make([]model.Store, len(page.Items))
	for i, item := range page.Items {
		listed[i] = item.Store
	}
	if err := stint.WithConditions(ctx, q, listed); err != nil {
		return model.StorePage{}, err
	}
	if err := stint.WithClosures(ctx, q, listed); err != nil {
		return model.StorePage{}, err
	}
	for i := range page.Items {
		page.Items[i].Store = listed[i]
	}
	if hasMore {
		last := page.Items[len(page.Items)-1].Store
		page.Next = &model.StoreCursor{CreatedAt: last.CreatedAt, StoreID: last.StoreID}
	}
	return page, nil
}

var filterableKYCStatuses = []model.KYCStatus{model.KYCStatusApproved, model.KYCStatusRejected}

func storeCode(keyword string) (int64, bool) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" || len(keyword) > 10 || keyword[0] == '0' {
		return 0, false
	}
	var code int64
	for _, c := range keyword {
		if c < '0' || c > '9' {
			return 0, false
		}
		code = code*10 + int64(c-'0')
	}
	return code, code >= 1
}

func (s *Service) AdminStats(ctx context.Context) (model.StoreStats, error) {
	now := s.d.Now().In(twtime.Taipei)
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, twtime.Taipei)
	row, err := store.New(s.d.DB.Conn(ctx)).AdminStoreStats(ctx, store.AdminStoreStatsParams{
		Now: s.d.Now().UTC(), MonthStart: start.UTC(), MonthEnd: start.AddDate(0, 1, 0).UTC(),
	})
	if err != nil {
		return model.StoreStats{}, err
	}
	return model.StoreStats{
		Total: row.Total, KYCAwaitingReview: row.KycAwaitingReview, KYCApproved: row.KycApproved, KYCRejected: row.KycRejected,
		NewThisMonth: row.NewThisMonth,
	}, nil
}
