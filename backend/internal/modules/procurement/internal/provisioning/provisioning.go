package provisioning

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/quote"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/run"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const (
	ReasonRejected       = "ORDER_SERVICE_REJECTED"
	ReasonRetryExhausted = "RETRY_EXHAUSTED"
	ReasonBuyerDeleted   = "BUYER_DELETED"
	ReasonItemName       = "ITEM_NAME_UNAVAILABLE"
	ReasonBasisMissing   = "ORDER_BASIS_MISSING"
	ReasonJobLost        = "ORDER_JOB_LOST"
)

const internalErrorCode int32 = 500

type Command struct {
	OrderRef    int64
	BuyerID     int64
	StoreID     int64
	TotalAmount int64
	ShippingFee int64
	UnitPrice   int64
	ItemName    string
}

type Result struct {
	Code            int32
	Message         string
	OrderNo         string
	PaymentDeadline time.Time

	Replayed bool
}

type Parties struct {
	BuyerID int64
	StoreID int64

	Status string
}

type Creator interface {
	CreateOrder(ctx context.Context, cmd Command) (Result, error)
	OrderParties(ctx context.Context, orderNo string) (Parties, error)
}

type Outcome int

const (
	OutcomeCreated Outcome = iota
	OutcomeRetry
	OutcomeRejected
)

type Verdict struct {
	Outcome Outcome
	Reason  string
}

func Classify(r Result) Verdict {
	switch {
	case r.Code == internalErrorCode:
		return Verdict{Outcome: OutcomeRetry}
	case r.Code != 0:
		return Verdict{Outcome: OutcomeRejected, Reason: ReasonRejected}
	case r.OrderNo == "" || r.PaymentDeadline.IsZero():
		return Verdict{Outcome: OutcomeRejected, Reason: ReasonRejected}
	}
	return Verdict{Outcome: OutcomeCreated}
}

var ErrItemNameUnavailable = errors.New("provisioning：組不出品名")

func ItemName(item, label, quantity, unit string) (string, error) {
	name := strings.TrimSpace(label)
	if name == "" {
		name = strings.TrimSpace(item)
	}
	quantity, unit = strings.TrimSpace(quantity), strings.TrimSpace(unit)
	if name == "" || quantity == "" || unit == "" {
		return "", fmt.Errorf("%w：item=%q quantity=%q unit=%q", ErrItemNameUnavailable, name, quantity, unit)
	}
	return name + " " + quantity + " " + unit, nil
}

type Worker struct {
	river.WorkerDefaults[quote.OrderProvisioningArgs]
	DB     *db.DB
	Orders Creator
	Now    func() time.Time
	Logger *slog.Logger
}

func (w *Worker) Timeout(*river.Job[quote.OrderProvisioningArgs]) time.Duration { return time.Minute }

func (w *Worker) Work(ctx context.Context, job *river.Job[quote.OrderProvisioningArgs]) error {
	return w.Provision(ctx, job.Args.AcceptanceID, job.Attempt >= job.MaxAttempts)
}

func (w *Worker) Provision(ctx context.Context, id uuid.UUID, last bool) error {
	o, cause := w.create(ctx, id)
	if cause == nil {
		return nil
	}
	return w.retry(ctx, id, last, o, cause)
}

type outcome int

const (
	outcomeNone outcome = iota
	outcomeCreated
	outcomeFailed
	outcomeUnrecorded
)

type markError struct {
	reason string
	err    error
}

func (e *markError) Error() string { return e.err.Error() }
func (e *markError) Unwrap() error { return e.err }

const finalTimeout = 30 * time.Second

const pendingPaymentStatus = "0"

func (w *Worker) create(ctx context.Context, id uuid.UUID) (outcome, error) {
	q := store.New(w.DB.Conn(ctx))
	b, err := q.GetOrderBasis(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return w.failed(ctx, id, ReasonBasisMissing)
	}
	if err != nil {
		return outcomeNone, fmt.Errorf("provisioning：讀取接受單 %s：%w", id, err)
	}
	if b.OrderProvisioningState != "CREATING_ORDER" {
		return outcomeNone, nil
	}
	if b.BuyerID == nil {
		return w.failed(ctx, id, ReasonBuyerDeleted)
	}
	name, err := ItemName(deref(b.Item), deref(b.ItemResolutionLabel), b.OfferedQuantity, b.OfferedQuantityUnit)
	if err != nil {
		w.Logger.WarnContext(ctx, "procurement：組不出建單品名", "acceptance_id", id.String(), "error", err)
		return w.failed(ctx, id, ReasonItemName)
	}
	res, err := w.Orders.CreateOrder(ctx, Command{
		OrderRef: b.OrderRef, BuyerID: *b.BuyerID, StoreID: b.StoreID, TotalAmount: b.AcceptedDealPrice,
		ShippingFee: b.ShippingAmount, UnitPrice: b.GoodsAmount + b.TaxAmount, ItemName: name,
	})
	if err != nil {
		return outcomeNone, fmt.Errorf("provisioning：呼叫建單：%w", err)
	}
	switch v := Classify(res); v.Outcome {
	case OutcomeRetry:
		return outcomeNone, fmt.Errorf("provisioning：ordering 回暫時性錯誤 %d：%s", res.Code, res.Message)
	case OutcomeRejected:
		w.Logger.WarnContext(ctx, "procurement：ordering 拒絕建單", "acceptance_id", id.String(), "code", res.Code, "message", res.Message)
		return w.failed(ctx, id, v.Reason)
	case OutcomeCreated:
	}
	if res.Replayed {
		p, err := w.Orders.OrderParties(ctx, res.OrderNo)
		if err != nil {
			return outcomeUnrecorded, fmt.Errorf("provisioning：確認既有訂單 %s 的買家與店家：%w", res.OrderNo, err)
		}
		if p.BuyerID != *b.BuyerID || p.StoreID != b.StoreID || p.Status != pendingPaymentStatus || !res.PaymentDeadline.After(w.Now()) {
			w.Logger.ErrorContext(ctx, "procurement：order_ref 命中的既有訂單不是這張接受單的待付款訂單，不採用",
				"acceptance_id", id.String(), "order_ref", b.OrderRef, "order_no", res.OrderNo, "status", p.Status, "payment_deadline", res.PaymentDeadline)
			return w.failed(ctx, id, ReasonRejected)
		}
	}
	n, err := q.MarkOrderCreated(ctx, store.MarkOrderCreatedParams{ID: id, OrderNo: &res.OrderNo, PaymentDeadline: &res.PaymentDeadline, Now: w.Now()})
	if err != nil {
		return outcomeUnrecorded, fmt.Errorf("provisioning：記下訂單 %s：%w", res.OrderNo, err)
	}
	if n == 0 {
		w.Logger.ErrorContext(ctx, "procurement：ordering 已建單，但接受單已不是 CREATING_ORDER，訂單號沒有記下", "acceptance_id", id.String(), "order_no", res.OrderNo)
		return outcomeNone, nil
	}
	return outcomeCreated, nil
}

func (w *Worker) failed(ctx context.Context, id uuid.UUID, reason string) (outcome, error) {
	changed, err := w.fail(ctx, id, reason)
	switch {
	case err != nil:
		return outcomeNone, err
	case changed:
		return outcomeFailed, nil
	}
	return outcomeNone, nil
}

func detached(ctx context.Context) (context.Context, context.CancelFunc) {
	fresh, cancel := context.WithTimeout(context.WithoutCancel(ctx), finalTimeout)
	if ctx.Err() != nil {
		return fresh, cancel
	}
	stop := context.AfterFunc(ctx, func() {
		if errors.Is(ctx.Err(), context.Canceled) {
			cancel()
		}
	})
	return fresh, func() { stop(); cancel() }
}

func (w *Worker) retry(ctx context.Context, id uuid.UUID, last bool, o outcome, cause error) error {
	if o == outcomeUnrecorded || errors.Is(ctx.Err(), context.Canceled) {
		return cause
	}
	var terminal *markError
	if errors.As(cause, &terminal) {
		fresh, cancel := detached(ctx)
		defer cancel()
		if _, err := w.fail(fresh, id, terminal.reason); err != nil {
			return errors.Join(cause, err)
		}
		return nil
	}
	if !last {
		return cause
	}
	fresh, cancel := detached(ctx)
	defer cancel()
	o, again := w.create(fresh, id)
	if again == nil {
		return nil
	}
	if o == outcomeUnrecorded || errors.Is(ctx.Err(), context.Canceled) {
		return errors.Join(cause, again)
	}
	reason := ReasonRetryExhausted
	if errors.As(again, &terminal) {
		reason = terminal.reason
	}
	if _, err := w.fail(fresh, id, reason); err != nil {
		return errors.Join(cause, again, err)
	}
	return cause
}

func (w *Worker) fail(ctx context.Context, id uuid.UUID, reason string) (bool, error) {
	changed, err := markFailed(ctx, w.Logger, store.New(w.DB.Conn(ctx)), id, reason, w.Now())
	if err != nil {
		return false, &markError{reason: reason, err: err}
	}
	return changed, nil
}

func markFailed(ctx context.Context, log *slog.Logger, q *store.Queries, id uuid.UUID, reason string, now time.Time) (bool, error) {
	n, err := q.MarkOrderFailed(ctx, store.MarkOrderFailedParams{ID: id, Reason: &reason, Now: now})
	if err != nil {
		return false, fmt.Errorf("provisioning：標記接受單 %s 建單失敗：%w", id, err)
	}
	if n == 0 {
		log.ErrorContext(ctx, "procurement：標記建單失敗沒有更新任何列，接受單已不是 CREATING_ORDER", "acceptance_id", id.String(), "reason", reason)
	}
	return n > 0, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

const (
	ReconcileInterval = time.Minute
	reconcileBatch    = 200
)

type Reconciler struct {
	DB     *db.DB
	Orders Creator
	Now    func() time.Time
	Logger *slog.Logger
}

func (r Reconciler) Reconcile(ctx context.Context, states run.JobStates) (failed int, err error) {
	var after uuid.UUID
	recovered := 0
	for {
		ids, err := store.New(r.DB.Conn(ctx)).ListCreatingOrderIDsAfter(ctx, store.ListCreatingOrderIDsAfterParams{After: after, Batch: reconcileBatch})
		if err != nil {
			return failed, fmt.Errorf("provisioning：列出要對帳的接受單：%w", err)
		}
		for _, id := range ids {
			if err := ctx.Err(); err != nil {
				return failed, err
			}
			res, err := r.reconcileOne(ctx, states, id)
			if err != nil {
				if ctx.Err() != nil {
					return failed, ctx.Err()
				}
				r.Logger.ErrorContext(ctx, "procurement：建單對帳失敗，略過這一列", "acceptance_id", id.String(), "error", err)
				continue
			}
			switch res {
			case outcomeFailed:
				failed++
			case outcomeCreated:
				recovered++
			case outcomeNone, outcomeUnrecorded:
			}
		}
		if len(ids) < reconcileBatch {
			break
		}
		after = ids[len(ids)-1]
	}
	if failed > 0 || recovered > 0 {
		r.Logger.WarnContext(ctx, "procurement：建單對帳收尾了 job 已死的接受單", "failed", failed, "recovered", recovered)
	}
	return failed, nil
}

func (r Reconciler) reconcileOne(ctx context.Context, states run.JobStates, id uuid.UUID) (res outcome, err error) {
	var dead bool
	if err := r.DB.InTx(ctx, func(ctx context.Context) error {
		var err error
		dead, err = r.jobIsDead(ctx, states, id)
		return err
	}); err != nil {
		return outcomeNone, err
	}
	if !dead {
		return outcomeNone, nil
	}
	err = r.DB.InTx(ctx, func(ctx context.Context) error {
		locked, err := store.New(r.DB.Conn(ctx)).TryLockOrderProvisioning(ctx, id)
		if err != nil {
			return fmt.Errorf("provisioning：鎖定接受單 %s 的建單：%w", id, err)
		}
		if !locked {
			return nil
		}
		w := Worker{DB: r.DB, Orders: r.Orders, Now: r.Now, Logger: r.Logger}
		o, cause := w.create(ctx, id)
		if cause == nil {
			res = o
			return nil
		}
		if o == outcomeUnrecorded {
			return cause
		}
		reason := ReasonJobLost
		var terminal *markError
		if errors.As(cause, &terminal) {
			reason = terminal.reason
		}
		res, err = w.failed(ctx, id, reason)
		if err != nil {
			return errors.Join(cause, err)
		}
		return nil
	})
	if err != nil {
		return outcomeNone, err
	}
	return res, nil
}

func (r Reconciler) jobIsDead(ctx context.Context, states run.JobStates, id uuid.UUID) (bool, error) {
	row, err := store.New(r.DB.Conn(ctx)).LockCreatingAcceptance(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("provisioning：鎖定接受單：%w", err)
	}
	if row.OrderJobID == nil {
		return true, nil
	}
	state, found, err := states.JobState(ctx, *row.OrderJobID)
	if err != nil {
		return false, fmt.Errorf("provisioning：讀取 job %d：%w", *row.OrderJobID, err)
	}
	return !found || !inProgress(state), nil
}

func inProgress(s rivertype.JobState) bool {
	switch s {
	case rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRetryable, rivertype.JobStateRunning, rivertype.JobStateScheduled:
		return true
	case rivertype.JobStateCancelled, rivertype.JobStateCompleted, rivertype.JobStateDiscarded:
		return false
	}
	return false
}

type ReconcileArgs struct{}

func (ReconcileArgs) Kind() string { return "procurement.order_reconcile" }

func (ReconcileArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(0) }

type reconcileWorker struct {
	river.WorkerDefaults[ReconcileArgs]
	reconciler Reconciler
}

func (w *reconcileWorker) Work(ctx context.Context, _ *river.Job[ReconcileArgs]) error {
	_, err := w.reconciler.Reconcile(ctx, run.ClientJobStates{})
	return err
}

func (w *reconcileWorker) Timeout(*river.Job[ReconcileArgs]) time.Duration { return 5 * time.Minute }

func AddWorkers(workers *river.Workers, w *Worker, r Reconciler) {
	river.AddWorker(workers, w)
	river.AddWorker(workers, &reconcileWorker{reconciler: r})
}

func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(river.PeriodicInterval(ReconcileInterval),
		func() (river.JobArgs, *river.InsertOpts) { return ReconcileArgs{}, nil },
		&river.PeriodicJobOpts{ID: "procurement.order_reconcile", RunOnStart: true})}
}
