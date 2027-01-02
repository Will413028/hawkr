package retention

import (
	"context"
	"errors"
	"fmt"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/refimage"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const KindClearAcceptanceData = "procurement.clear_acceptance_data"

type ClearAcceptanceDataArgs struct {
	AcceptanceID ids.QuoteAcceptanceID `json:"acceptance_id"`
}

func (ClearAcceptanceDataArgs) Kind() string { return KindClearAcceptanceData }

func (ClearAcceptanceDataArgs) InsertOpts() river.InsertOpts {
	return jobs.UniqueByArgs(river.MaxAttemptsDefault)
}

type clearAcceptanceDataWorker struct {
	river.WorkerDefaults[ClearAcceptanceDataArgs]
	s *Service
}

func (w *clearAcceptanceDataWorker) Work(ctx context.Context, job *river.Job[ClearAcceptanceDataArgs]) error {
	return w.s.ClearAcceptanceData(ctx, job.Args.AcceptanceID)
}

func (s *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &clearAcceptanceDataWorker{s: s})
	river.AddWorker(workers, &clearAcceptanceSweepWorker{s: s})
	river.AddWorker(workers, &expireConversationsSweepWorker{s: s})
	river.AddWorker(workers, &eraseBuyerWorker{s: s})
	river.AddWorker(workers, &purgeSweepWorker{s: s})
	river.AddWorker(workers, &hideBuyerWorker{s: s})
	river.AddWorker(workers, &hideSweepWorker{s: s})
}

func (s *Service) OnOrderPersonalDataCleared(ctx context.Context, acceptanceID *ids.QuoteAcceptanceID) error {
	if acceptanceID == nil {
		return nil
	}
	if s.jobs == nil {
		return errors.New("retention：清除接受單資料需要 jobs.Enqueuer")
	}
	args := ClearAcceptanceDataArgs{AcceptanceID: *acceptanceID}
	opts := args.InsertOpts()
	if err := s.jobs.Enqueue(ctx, args, &opts); err != nil {
		return fmt.Errorf("retention：排入接受單 %s 的資料清除：%w", *acceptanceID, err)
	}
	return nil
}

func (s *Service) ClearAcceptanceData(ctx context.Context, acceptanceID ids.QuoteAcceptanceID) error {
	return s.db.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.db.Conn(ctx))
		requestID, err := q.LockAcceptanceRequest(ctx, acceptanceID)
		if err != nil {
			return fmt.Errorf("retention：鎖接受單 %s 的需求：%w", acceptanceID, err)
		}
		parties, err := q.GetAcceptanceParties(ctx, acceptanceID)
		if err != nil {
			return fmt.Errorf("retention：讀取接受單 %s 的雙方：%w", acceptanceID, err)
		}
		held, err := s.requestHeld(ctx, q, clearAcceptanceHolds, parties.BuyerID, parties.RequestID, parties.StoreID)
		if err != nil || held {
			return err
		}
		now := s.now()
		if _, err := q.ClearAcceptanceOrderData(ctx, store.ClearAcceptanceOrderDataParams{ID: acceptanceID, Now: now}); err != nil {
			return fmt.Errorf("retention：清除接受單 %s 的摘要：%w", acceptanceID, err)
		}
		return refimage.DeleteOfRequest(ctx, q, s.media, requestID, now)
	})
}
