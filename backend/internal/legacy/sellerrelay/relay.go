package sellerrelay

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/legacy/rabbitmq"
	"github.com/Will413028/hawkr/backend/internal/legacy/sellerreason"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const (
	exchangeSeller = "hawkr.seller"
	source         = "seller-service"
)

type eventFields struct {
	EventID  string    `json:"event_id"`
	Occurred time.Time `json:"occurred"`
}

type storeFields struct {
	eventFields
	StoreID   int64 `json:"store_id"`
	AccountID int64 `json:"account_id"`
}

type StoreRetiredArgs struct{ storeFields }

type StoreSuspendedArgs struct {
	storeFields
	PeriodID int64 `json:"period_id"`
}

type StoreProfileChangedArgs struct {
	eventFields
	StoreID int64 `json:"store_id"`
}

type StoreExposureChangedArgs struct {
	eventFields
	StoreID   int64 `json:"store_id"`
	Exposable bool  `json:"exposable"`
	Version   int64 `json:"version"`
}

func (StoreRetiredArgs) Kind() string         { return "legacy.seller_store_retired" }
func (StoreSuspendedArgs) Kind() string       { return "legacy.seller_store_suspended" }
func (StoreProfileChangedArgs) Kind() string  { return "legacy.seller_store_profile_changed" }
func (StoreExposureChangedArgs) Kind() string { return "legacy.seller_store_exposure_changed" }

func fields(id fmt.Stringer, at time.Time) eventFields {
	return eventFields{EventID: id.String(), Occurred: at}
}

func store(f eventFields, storeID, accountID int64) storeFields {
	return storeFields{eventFields: f, StoreID: storeID, AccountID: accountID}
}

func OnStoreRetired(q jobs.Enqueuer) func(context.Context, seller.StoreRetired) error {
	return func(ctx context.Context, e seller.StoreRetired) error {
		return q.Enqueue(ctx, StoreRetiredArgs{store(fields(e.EventID, e.OccurredAt), e.StoreID, e.AccountID)}, nil)
	}
}

func OnStoreSuspended(q jobs.Enqueuer) func(context.Context, seller.StoreSuspended) error {
	return func(ctx context.Context, e seller.StoreSuspended) error {
		return q.Enqueue(ctx, StoreSuspendedArgs{store(fields(e.EventID, e.OccurredAt), e.StoreID, e.AccountID), e.PeriodID}, nil)
	}
}

func OnStoreProfileChanged(q jobs.Enqueuer) func(context.Context, seller.StoreProfileChanged) error {
	return func(ctx context.Context, e seller.StoreProfileChanged) error {
		return q.Enqueue(ctx, StoreProfileChangedArgs{fields(e.EventID, e.OccurredAt), e.StoreID}, nil)
	}
}

func OnStoreExposureChanged(q jobs.Enqueuer) func(context.Context, seller.StoreExposureChanged) error {
	return func(ctx context.Context, e seller.StoreExposureChanged) error {
		return q.Enqueue(ctx, StoreExposureChangedArgs{fields(e.EventID, e.OccurredAt), e.StoreID, e.Exposable, e.Version}, nil)
	}
}

type Stores interface {
	Store(context.Context, int64) (seller.Store, error)
}

type Worker struct {
	Stores Stores
	Jobs   jobs.Enqueuer
	Log    *slog.Logger
}

func NewWorker(stores Stores, queue jobs.Enqueuer, log *slog.Logger) *Worker {
	return &Worker{Stores: stores, Jobs: queue, Log: log}
}

type typedWorker[T river.JobArgs] struct {
	river.WorkerDefaults[T]
	work func(context.Context, T) error
}

func (w *typedWorker[T]) Work(ctx context.Context, job *river.Job[T]) error {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	return w.work(ctx, job.Args)
}

func (w *Worker) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &typedWorker[StoreRetiredArgs]{work: w.storeRetired})
	river.AddWorker(workers, &typedWorker[StoreSuspendedArgs]{work: w.storeSuspended})
	river.AddWorker(workers, &typedWorker[StoreProfileChangedArgs]{work: w.storeProfileChanged})
	river.AddWorker(workers, &typedWorker[StoreExposureChangedArgs]{work: w.storeExposureChanged})
}

type baseEvent struct {
	EventID   string    `json:"event_id"`
	EventType string    `json:"event_type"`
	Version   string    `json:"version"`
	Timestamp time.Time `json:"timestamp"`
	Source    string    `json:"source"`
}

func base(f eventFields, eventType string) baseEvent {
	return baseEvent{EventID: f.EventID, EventType: eventType, Version: "1.0", Timestamp: f.Occurred.UTC(), Source: source}
}

type sellerDeleted struct {
	baseEvent
	AccountID int64 `json:"accountId"`
	StoreID   int64 `json:"store_id"`
}

type sellerSuspended struct {
	baseEvent
	SuspensionID int64  `json:"suspensionId,string"`
	AccountID    int64  `json:"accountId,string"`
	ReasonCode   string `json:"reasonCode"`
	ReasonLabel  string `json:"reasonLabel,omitempty"`
	StoreID      int64  `json:"store_id,string"`
}

type sellerProfileChanged struct {
	EventID    string `json:"event_id"`
	EventType  string `json:"event_type"`
	StoreID    string `json:"store_id"`
	OccurredAt string `json:"occurred_at"`
}

type sellerExposureChanged struct {
	baseEvent
	StoreID         int64 `json:"store_id"`
	Exposable       bool  `json:"exposable"`
	ExposureVersion int64 `json:"exposure_version"`
}

func (w *Worker) enqueuePublish(ctx context.Context, eventID, exchange, key string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return w.Jobs.Enqueue(ctx, rabbitmq.PublishArgs{EventID: eventID, Exchange: exchange, RoutingKey: key, Body: body}, rabbitmq.InsertOpts())
}

func (w *Worker) storeRetired(ctx context.Context, a StoreRetiredArgs) error {
	return w.enqueuePublish(ctx, a.EventID, exchangeSeller, "seller.deleted", sellerDeleted{
		baseEvent: base(a.eventFields, "SELLER_DELETED"), AccountID: a.AccountID, StoreID: a.StoreID,
	})
}

func (w *Worker) storeSuspended(ctx context.Context, a StoreSuspendedArgs) error {
	st, err := w.Stores.Store(ctx, a.StoreID)
	if err != nil {
		return err
	}
	code, label, err := sellerreason.Of(st.Sanctions)
	if err != nil {
		return err
	}
	return w.enqueuePublish(ctx, a.EventID, exchangeSeller, "seller.suspended", sellerSuspended{
		baseEvent: base(a.eventFields, "SELLER_SUSPENDED"), SuspensionID: a.PeriodID, AccountID: a.AccountID,
		ReasonCode: code, ReasonLabel: label, StoreID: a.StoreID,
	})
}

func (w *Worker) storeProfileChanged(ctx context.Context, a StoreProfileChangedArgs) error {
	return w.enqueuePublish(ctx, a.EventID, exchangeSeller, "seller.profile.changed", sellerProfileChanged{
		EventID: a.EventID, EventType: "SELLER_PROFILE_CHANGED", StoreID: strconv.FormatInt(a.StoreID, 10),
		OccurredAt: a.Occurred.UTC().Format(time.RFC3339),
	})
}

func (w *Worker) storeExposureChanged(ctx context.Context, a StoreExposureChangedArgs) error {
	return w.enqueuePublish(ctx, a.EventID, exchangeSeller, "seller.exposure.changed", sellerExposureChanged{
		baseEvent: base(a.eventFields, "SELLER_EXPOSURE_CHANGED"), StoreID: a.StoreID, Exposable: a.Exposable, ExposureVersion: a.Version,
	})
}
