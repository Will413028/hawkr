package retention

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/riverqueue/river"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/quote"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/rfq"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const (
	IdleAfter     = 30 * 24 * time.Hour
	ErasureEvery  = 24 * time.Hour
	erasurePage   = 200
	lockNotNowSQL = "55P03"
)

func (s *Service) EraseDueShipTos(ctx context.Context) error {
	var after uuid.UUID
	var failures []error
	for {
		rows, err := store.New(s.db.Conn(ctx)).ListUnerasedShipTos(ctx, store.ListUnerasedShipTosParams{AfterID: after, PageSize: erasurePage})
		if err != nil {
			return errors.Join(append(failures, fmt.Errorf("retention：列出未清除的收件明細：%w", err))...)
		}
		for _, r := range rows {
			if err := ctx.Err(); err != nil {
				return errors.Join(append(failures, err)...)
			}
			if err := s.eraseIfDue(ctx, r.ID, r.RequestID); err != nil {
				s.log.ErrorContext(ctx, "procurement：清除收件明細失敗，略過這一列", "ship_to_id", r.ID.String(), "error", err)
				failures = append(failures, fmt.Errorf("retention：清除收件明細 %s：%w", r.ID, err))
			}
		}
		if len(rows) < erasurePage {
			return errors.Join(failures...)
		}
		after = rows[len(rows)-1].ID
	}
}

func (s *Service) eraseIfDue(ctx context.Context, shipToID, requestID uuid.UUID) error {
	err := s.db.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.db.Conn(ctx))
		if err := lockForErasure(ctx, q, shipToID, requestID); err != nil {
			return err
		}
		now := s.now()
		due, err := erasureDue(ctx, q, shipToID, requestID, now)
		if err != nil || !due {
			return err
		}
		_, err = q.EraseShipTo(ctx, store.EraseShipToParams{ID: shipToID, Now: now})
		return err
	})
	var pgErr *pgconn.PgError
	if errors.Is(err, errGone) || (errors.As(err, &pgErr) && pgErr.Code == lockNotNowSQL) {
		return nil
	}
	return err
}

var errGone = errors.New("retention：這一列已經不需要清除")

func lockForErasure(ctx context.Context, q *store.Queries, shipToID, requestID uuid.UUID) error {
	if _, err := q.LockRequestNoWait(ctx, requestID); err != nil {
		return gone(err)
	}
	if _, err := q.LockShipToPublicationsNoWait(ctx, shipToID); err != nil {
		return err
	}
	_, err := q.LockUnerasedShipToNoWait(ctx, shipToID)
	return gone(err)
}

func gone(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return errGone
	}
	return err
}

func erasureDue(ctx context.Context, q *store.Queries, shipToID, requestID uuid.UUID, now time.Time) (bool, error) {
	publications, err := q.ListShipToPublicationDeadlines(ctx, shipToID)
	if err != nil {
		return false, fmt.Errorf("讀取引用的發布：%w", err)
	}
	if len(publications) == 0 {
		updated, err := q.GetRequestConversationUpdatedAt(ctx, requestID)
		if err != nil {
			return false, fmt.Errorf("讀取需求 %s 的對話：%w", requestID, err)
		}
		return !updated.After(now.Add(-IdleAfter)), nil
	}
	for _, p := range publications {
		if !rfq.DeadlinePassed(p.ResponseDeadline, now) {
			return false, nil
		}
		responses, err := q.ListPublicationLatestResponses(ctx, p.ID)
		if err != nil {
			return false, fmt.Errorf("讀取發布 %s 的回價：%w", p.ID, err)
		}
		for _, r := range responses {
			resp := r.ProcurementSellerResponse
			if quote.StandingOf(resp, resp.LatestVersion, r.ValidUntil, now) == quote.Stands {
				return false, nil
			}
		}
		acceptances, err := q.ListPublicationAcceptances(ctx, p.ID)
		if err != nil {
			return false, fmt.Errorf("讀取發布 %s 的成交：%w", p.ID, err)
		}
		for _, a := range acceptances {
			if orderInProgress(a.State, a.ShippedAt) {
				return false, nil
			}
		}
	}
	return true, nil
}

func orderInProgress(state string, shippedAt *time.Time) bool {
	return state == "ACTIVE" && shippedAt == nil
}

type EraseShipTosArgs struct{}

func (EraseShipTosArgs) Kind() string { return "procurement.ship_to_erasure" }

func (EraseShipTosArgs) InsertOpts() river.InsertOpts { return jobs.SweepOpts(12 * time.Hour) }

type erasureWorker struct {
	river.WorkerDefaults[EraseShipTosArgs]
	svc *Service
}

func (w *erasureWorker) Work(ctx context.Context, _ *river.Job[EraseShipTosArgs]) error {
	return w.svc.EraseDueShipTos(ctx)
}

func (w *erasureWorker) Timeout(*river.Job[EraseShipTosArgs]) time.Duration { return 30 * time.Minute }

func (s *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &erasureWorker{svc: s})
}

func (s *Service) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(
		river.PeriodicInterval(ErasureEvery),
		func() (river.JobArgs, *river.InsertOpts) { return EraseShipTosArgs{}, nil },
		&river.PeriodicJobOpts{ID: "procurement.ship_to_erasure", RunOnStart: true},
	)}
}
