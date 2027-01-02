package expiry

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
)

const LeadTime = 24 * time.Hour

const DefaultBatchSize int32 = 200

const Interval = time.Hour

type Deps struct {
	DB     *db.DB
	Events *events.Bus
	NewID  func() uuid.UUID
	Now    func() time.Time

	BatchSize int32

	Logger *slog.Logger
}

type Service struct{ d Deps }

func New(d Deps) *Service {
	if d.BatchSize <= 0 {
		d.BatchSize = DefaultBatchSize
	}
	required.Deps("expiry.New", map[string]bool{"Logger": d.Logger == nil})
	return &Service{d: d}
}

func (s *Service) Run(ctx context.Context) (int, error) {
	if s.d.Events == nil {
		return 0, errors.New("coupon：到期提醒需要 Events")
	}
	now := s.d.Now()
	total := 0
	var failures []error
	after := ids.VoucherID{}
	for {
		claimed, n, err := s.process(ctx, now, after, nil, s.d.BatchSize)
		if err != nil {
			if len(claimed) == 0 {
				return total, errors.Join(append(failures, err)...)
			}
			for _, id := range claimed {
				if ctx.Err() != nil {
					return total, errors.Join(append(failures, ctx.Err())...)
				}
				_, one, err := s.process(ctx, now, ids.VoucherID{}, &id, 1)
				if err != nil {
					s.d.Logger.WarnContext(ctx, "coupon.expiry_reminder_failed", "voucher_id", id, "error", err)
					failures = append(failures, fmt.Errorf("voucher %s：%w", id, err))
					continue
				}
				total += one
			}
		}
		total += n
		if len(claimed) < int(s.d.BatchSize) {
			return total, errors.Join(failures...)
		}
		after = claimed[len(claimed)-1]
	}
}

func (s *Service) process(ctx context.Context, now time.Time, after ids.VoucherID, only *ids.VoucherID, limit int32) (claimed []ids.VoucherID, emitted int, err error) {
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		claimed = claimed[:0]
		q := store.New(s.d.DB.Conn(ctx))
		list, err := q.ClaimExpiringVouchers(ctx, store.ClaimExpiringVouchersParams{
			Now: now, LeadSeconds: LeadTime.Seconds(), AfterID: after.UUID(), OnlyID: ids.UUIDPtr(only), BatchSize: limit,
		})
		if err != nil {
			return err
		}
		for _, v := range list {
			claimed = append(claimed, v.ID)
		}
		for _, v := range list {
			if err := q.InsertExpiryReminder(ctx, store.InsertExpiryReminderParams{VoucherID: v.ID, RemindedAt: now}); err != nil {
				return err
			}
			if err := events.PublishRequired(ctx, s.d.Events, model.VoucherExpiring{
				EventID: s.d.NewID(), OccurredAt: now, BuyerID: v.BuyerID, VoucherID: v.ID,
				CampaignID: v.CampaignID, CampaignTitle: v.Title, ExpiresAt: v.EndAt.UTC(),
			}, model.ExpiringHandler); err != nil {
				return err
			}
		}
		emitted = len(list)
		return nil
	})
	if err != nil {
		emitted = 0
	}
	return claimed, emitted, err
}

type Args struct{}

func (Args) Kind() string { return "coupon.expiry_reminder" }

func (Args) InsertOpts() river.InsertOpts { return jobs.SweepOpts(Interval) }

type worker struct {
	river.WorkerDefaults[Args]
	service *Service
}

func (w *worker) Work(ctx context.Context, _ *river.Job[Args]) error {
	if _, err := w.service.Run(ctx); err != nil {
		return fmt.Errorf("coupon：到期提醒：%w", err)
	}
	return nil
}

func AddWorkers(workers *river.Workers, s *Service) { river.AddWorker(workers, &worker{service: s}) }

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(
		river.PeriodicInterval(Interval),
		func() (river.JobArgs, *river.InsertOpts) { return Args{}, nil },
		&river.PeriodicJobOpts{ID: "coupon.expiry_reminder", RunOnStart: true},
	)}
}
