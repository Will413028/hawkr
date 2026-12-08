package buyerconsumer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type Profiles interface {
	AccountIDByBuyerID(context.Context, int64) (int64, error)
}

type CompletePending func(context.Context, int64) error

type StoreAccount func(context.Context, int64) (int64, error)

type AdvanceStore func(ctx context.Context, storeID int64) error

type Consumer struct {
	Buyer    Profiles
	Complete CompletePending

	StoreAccount StoreAccount

	AdvanceStore AdvanceStore
	Jobs         jobs.Enqueuer
}

type orderCompleted struct {
	EventID string `json:"event_id"`
	BuyerID string `json:"buyer_id"`
	StoreID string `json:"store_id"`
}

type permanentError struct{ error }

func invalidEvent(format string, args ...any) error {
	return permanentError{fmt.Errorf(format, args...)}
}

type OrderCompletedArgs struct {
	EventID string `json:"event_id" river:"unique"`
	BuyerID int64  `json:"buyer_id"`

	StoreID int64 `json:"store_id,omitempty"`
}

func (OrderCompletedArgs) Kind() string { return "legacy.buyer_order_completed" }
func (OrderCompletedArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

func (c Consumer) OrderCompleted(ctx context.Context, body []byte) error {
	var event orderCompleted
	if err := json.Unmarshal(body, &event); err != nil {
		return permanentError{fmt.Errorf("buyerconsumer：order.completed payload：%w", err)}
	}
	id, err := strconv.ParseInt(event.BuyerID, 10, 64)
	if event.EventID == "" || err != nil || id <= 0 {
		return invalidEvent("buyerconsumer：order.completed event_id/buyer_id 不合法")
	}
	var storeID int64
	if event.StoreID != "" {
		if storeID, err = strconv.ParseInt(event.StoreID, 10, 64); err != nil || storeID <= 0 {
			return invalidEvent("buyerconsumer：order.completed store_id 不合法")
		}
	}
	args := OrderCompletedArgs{EventID: event.EventID, BuyerID: id, StoreID: storeID}
	opts := args.InsertOpts()
	return c.Jobs.Enqueue(ctx, args, &opts)
}

type orderCompletedWorker struct {
	river.WorkerDefaults[OrderCompletedArgs]
	buyer        Profiles
	complete     CompletePending
	storeAccount StoreAccount
	advanceStore AdvanceStore
}

func (w *orderCompletedWorker) Work(ctx context.Context, job *river.Job[OrderCompletedArgs]) error {
	err := w.completeAccountOf(ctx, func(ctx context.Context) (int64, error) { return w.buyer.AccountIDByBuyerID(ctx, job.Args.BuyerID) })
	if job.Args.StoreID > 0 {
		storeErr := errors.New("buyerconsumer：沒有設定 store_id 的解析器")
		if w.storeAccount != nil {
			storeErr = w.completeAccountOf(ctx, func(ctx context.Context) (int64, error) { return w.storeAccount(ctx, job.Args.StoreID) })
		}
		err = errors.Join(err, storeErr)
		if w.advanceStore != nil {
			err = errors.Join(err, w.advanceStore(ctx, job.Args.StoreID))
		}
	}
	return err
}

func (w *orderCompletedWorker) completeAccountOf(ctx context.Context, resolve func(context.Context) (int64, error)) error {
	accountID, err := resolve(ctx)
	if apperr.KindOf(err) == apperr.KindNotFound {
		return nil
	}
	if err != nil {
		return err
	}
	if err := w.complete(ctx, accountID); apperr.KindOf(err) == apperr.KindFailedPrecondition || apperr.KindOf(err) == apperr.KindNotFound {
		return nil
	} else {
		return err
	}
}

func (c Consumer) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &orderCompletedWorker{buyer: c.Buyer, complete: c.Complete, storeAccount: c.StoreAccount, advanceStore: c.AdvanceStore})
}

func isPermanent(err error) bool {
	var invalid permanentError
	return errors.As(err, &invalid)
}
