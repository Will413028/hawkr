package quota

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/imageai/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
)

const refundTimeout = 5 * time.Second

type Service struct {
	db  *db.DB
	now func() time.Time
}

func New(d *db.DB, now func() time.Time) *Service { return &Service{db: d, now: now} }

func WeekStart(t time.Time) time.Time {
	day := twtime.Midnight(t)
	back := (int(day.Weekday()) + 6) % 7
	return time.Date(day.Year(), day.Month(), day.Day()-back, 0, 0, 0, 0, twtime.Taipei)
}

func NextWeekStart(periodStart time.Time) time.Time {
	p := periodStart.In(twtime.Taipei)
	return time.Date(p.Year(), p.Month(), p.Day()+7, 0, 0, 0, 0, twtime.Taipei)
}

func (s *Service) Limit(ctx context.Context, storeID ids.StoreID) (int32, error) {
	limit, err := store.New(s.db.Conn(ctx)).GetQuotaLimit(ctx, storeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.DefaultWeeklyLimit, nil
	}
	if err != nil {
		return 0, fmt.Errorf("quota：讀店家 %s 的額度上限：%w", storeID, err)
	}
	return limit, nil
}

func (s *Service) Consume(ctx context.Context, storeID ids.StoreID) (model.Usage, error) {
	now := s.now()
	start := WeekStart(now)
	u := model.Usage{PeriodStart: start, ResetTime: NextWeekStart(start)}
	limit, err := s.Limit(ctx, storeID)
	if err != nil {
		return u, err
	}
	u.Limit = limit
	row, err := store.New(s.db.Conn(ctx)).ConsumeUsage(ctx, store.ConsumeUsageParams{StoreID: storeID, PeriodStart: start, Now: now, QuotaLimit: limit})
	if errors.Is(err, pgx.ErrNoRows) {
		u.Used = limit
		return u, model.ErrQuotaExhausted
	}
	if err != nil {
		return u, fmt.Errorf("quota：扣店家 %s 的額度：%w", storeID, err)
	}
	u.Used = row.Used
	u.PeriodStart = row.PeriodStart
	u.ResetTime = NextWeekStart(row.PeriodStart)
	return u, nil
}

func (s *Service) Refund(ctx context.Context, storeID ids.StoreID, periodStart time.Time) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), refundTimeout)
	defer cancel()
	n, err := store.New(s.db.Pool()).RefundUsage(ctx, store.RefundUsageParams{StoreID: storeID, PeriodStart: periodStart, Now: s.now()})
	if err != nil {
		return fmt.Errorf("quota：退店家 %s 的額度：%w", storeID, err)
	}
	if n == 0 {
		return fmt.Errorf("quota：退店家 %s 的額度：%w", storeID, model.ErrNothingToRefund)
	}
	return nil
}

func (s *Service) Current(ctx context.Context, storeID ids.StoreID) (model.Usage, error) {
	start := WeekStart(s.now())
	limit, err := s.Limit(ctx, storeID)
	if err != nil {
		return model.Usage{}, err
	}
	used, err := s.Used(ctx, storeID, start)
	if err != nil {
		return model.Usage{}, err
	}
	return model.Usage{Used: used, Limit: limit, PeriodStart: start, ResetTime: NextWeekStart(start)}, nil
}

func (s *Service) Used(ctx context.Context, storeID ids.StoreID, periodStart time.Time) (int32, error) {
	used, err := store.New(s.db.Conn(ctx)).GetUsage(ctx, store.GetUsageParams{StoreID: storeID, PeriodStart: periodStart})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("quota：讀店家 %s 的用量：%w", storeID, err)
	}
	return used, nil
}

func (s *Service) OnStoreRetired(ctx context.Context, storeID ids.StoreID) error {
	q := store.New(s.db.Conn(ctx))
	if _, err := q.DeleteStoreUsage(ctx, storeID); err != nil {
		return fmt.Errorf("quota：清除店家 %s 的用量：%w", storeID, err)
	}
	if _, err := q.DeleteStoreQuota(ctx, storeID); err != nil {
		return fmt.Errorf("quota：清除店家 %s 的個別額度：%w", storeID, err)
	}
	return nil
}
