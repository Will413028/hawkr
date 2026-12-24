package items

import (
	"context"
	"fmt"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/reviewqueue/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/reviewqueue/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type Deps struct {
	DB *db.DB
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) List(ctx context.Context, now time.Time, kinds []model.Kind, after *model.Cursor, limit int32) ([]model.Item, error) {
	if limit <= 0 {
		return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "limit must be positive")
	}
	names := make([]string, 0, len(kinds))
	for _, k := range kinds {
		if !k.Valid() {
			return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, fmt.Sprintf("unknown review item kind %q", string(k)))
		}
		names = append(names, string(k))
	}
	arg := store.ListItemsParams{
		Now: now.Truncate(time.Microsecond), Kinds: names, Lim: limit,
	}
	if after != nil {
		if !after.Valid() {
			return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "cursor is not a valid position")
		}
		kind := string(after.Kind)
		arg.AfterDue, arg.AfterStart, arg.AfterKind, arg.AfterID = &after.Due, &after.Start, &kind, &after.ID
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).ListItems(ctx, arg)
	if err != nil {
		return nil, fmt.Errorf("reviewqueue：讀待辦：%w", err)
	}
	out := make([]model.Item, 0, len(rows))
	for _, r := range rows {
		kind := model.Kind(r.Kind)
		item := model.Item{
			Kind: kind, ItemID: r.ItemID,
			ReportID: r.ReportID, CaseID: r.CaseID, InquiryID: r.InquiryID, AuthorityOrderID: r.AuthorityOrderID,
			TargetPosition: r.TargetPosition, AccountID: r.AccountID, MeasureID: r.MeasureID, RequestID: r.RequestID,
			KYCApplicationID: r.KycApplicationID, MatchReviewID: r.MatchReviewID, OrderNo: r.OrderNo,
			StoreID: r.StoreID, Start: r.StartAt, Due: r.DueAt,
		}
		if r.StoreName != nil {
			item.StoreName = *r.StoreName
		}
		out = append(out, item)
	}
	return out, nil
}
