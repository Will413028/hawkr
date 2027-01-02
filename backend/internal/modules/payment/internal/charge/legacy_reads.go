package charge

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const batchMax = 500

var errStillCreating = errors.New("charge: 付款的建立還沒收斂，稍後再關閉")

func (s *Service) PaymentByOrderNo(ctx context.Context, orderNo string) (model.OrderPayment, error) {
	q := store.New(s.d.DB.Conn(ctx))
	orderNo = strings.TrimSpace(orderNo)
	row, err := q.PaymentByOrderNo(ctx, orderNo)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.OrderPayment{}, apperr.DeveloperOnly(apperr.KindNotFound, "payment not found")
	}
	if err != nil {
		return model.OrderPayment{}, err
	}
	orders, err := q.PaymentOrdersOfPayment(ctx, row.ID)
	if err != nil {
		return model.OrderPayment{}, err
	}
	out := model.OrderPayment{Payment: toModel(row, orders, "")}
	for _, o := range out.Orders {
		if o.OrderNo == orderNo {
			out.Order = o
		}
	}
	return out, nil
}

func (s *Service) PaymentsByOrderNos(ctx context.Context, orderNos []string) ([]model.OrderPayment, error) {
	keys, err := batchKeys(orderNos, "order numbers")
	if err != nil || len(keys) == 0 {
		return nil, err
	}
	q := store.New(s.d.DB.Conn(ctx))
	rows, err := q.PaymentsByOrderNos(ctx, keys)
	if err != nil {
		return nil, err
	}
	siblings := make(map[ids.PaymentID][]store.PaymentPaymentOrder)
	out := make([]model.OrderPayment, 0, len(rows))
	for _, r := range rows {
		orders, ok := siblings[r.PaymentPayment.ID]
		if !ok {
			if orders, err = q.PaymentOrdersOfPayment(ctx, r.PaymentPayment.ID); err != nil {
				return nil, err
			}
			siblings[r.PaymentPayment.ID] = orders
		}
		out = append(out, model.OrderPayment{
			Payment: toModel(r.PaymentPayment, orders, ""),
			Order:   model.PaymentOrder{ID: r.PaymentPaymentOrder.ID, OrderNo: r.PaymentPaymentOrder.OrderNo, StoreID: r.PaymentPaymentOrder.StoreID, Amount: r.PaymentPaymentOrder.Amount, Currency: r.PaymentPaymentOrder.Currency, ReleasedAt: r.PaymentPaymentOrder.ReleasedAt},
		})
	}
	return out, nil
}

func (s *Service) RefundByRequestKey(ctx context.Context, requestKey string) (model.Refund, error) {
	rows, err := s.RefundsByRequestKeys(ctx, []string{requestKey})
	if err != nil {
		return model.Refund{}, err
	}
	switch len(rows) {
	case 0:
		return model.Refund{}, apperr.DeveloperOnly(apperr.KindNotFound, "refund not found")
	case 1:
		return rows[0], nil
	}
	return model.Refund{}, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the refund key matches refunds of several orders")
}

func (s *Service) RefundByID(ctx context.Context, refundID ids.RefundID) (model.Refund, error) {
	q := store.New(s.d.DB.Conn(ctx))
	r, err := q.RefundByID(ctx, refundID)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Refund{}, apperr.ForUser(apperr.KindNotFound, text.PaymentAdminRefundMissing())
	}
	if err != nil {
		return model.Refund{}, err
	}
	_, order, err := paymentOfOrder(ctx, q, r.PaymentOrderID)
	if err != nil {
		return model.Refund{}, err
	}
	out := toRefund(r)
	out.OrderNo = order.OrderNo
	return out, nil
}

func (s *Service) RefundsByRequestKeys(ctx context.Context, requestKeys []string) ([]model.Refund, error) {
	keys, err := batchKeys(requestKeys, "refund request keys")
	if err != nil || len(keys) == 0 {
		return nil, err
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).RefundsByRequestKeys(ctx, keys)
	if err != nil {
		return nil, err
	}
	out := make([]model.Refund, 0, len(rows))
	for _, r := range rows {
		v := toRefund(r.PaymentRefund)
		v.OrderNo, v.FailureReason = r.OrderNo, derefString(r.FailureReason)
		out = append(out, v)
	}
	return out, nil
}

func (s *Service) RefundClosureByOrderNos(ctx context.Context, orderNos []string) ([]model.OrderRefundClosure, error) {
	keys, err := batchKeys(orderNos, "order numbers")
	if err != nil || len(keys) == 0 {
		return nil, err
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).RefundClosureByOrderNos(ctx, keys)
	if err != nil {
		return nil, err
	}
	out := make([]model.OrderRefundClosure, 0, len(rows))
	for _, r := range rows {
		last := r.ClosedAt
		if last == nil {
			last = r.SucceededAt
		}
		out = append(out, model.OrderRefundClosure{OrderNo: r.OrderNo, HasOpen: r.HasOpen, LastClosedAt: last})
	}
	return out, nil
}

func (s *Service) LatestRefundsByOrderNos(ctx context.Context, orderNos []string) ([]model.Refund, error) {
	keys, err := batchKeys(orderNos, "order numbers")
	if err != nil || len(keys) == 0 {
		return nil, err
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).LatestRefundsByOrderNos(ctx, keys)
	if err != nil {
		return nil, err
	}
	out := make([]model.Refund, 0, len(rows))
	for _, r := range rows {
		v := toRefund(r.PaymentRefund)
		v.OrderNo, v.FailureReason = r.OrderNo, derefString(r.FailureReason)
		out = append(out, v)
	}
	return out, nil
}

func batchKeys(in []string, what string) ([]string, error) {
	if len(in) > batchMax {
		return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "at most 500 "+what+" per call")
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, k := range in {
		k = strings.TrimSpace(k)
		if k == "" {
			return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, what+" must not be empty")
		}
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, k)
	}
	return out, nil
}

type CloseArgs struct {
	PaymentID ids.PaymentID `json:"payment_id" river:"unique"`
}

func (CloseArgs) Kind() string { return "payment.charge_close" }

func (CloseArgs) InsertOpts() river.InsertOpts { return jobs.UniqueByArgs(maxAttempts) }

type closeWorker struct {
	river.WorkerDefaults[CloseArgs]
	service *Service
}

func (w *closeWorker) Work(ctx context.Context, job *river.Job[CloseArgs]) error {
	err := w.service.Close(ctx, job.Args.PaymentID)
	if errors.Is(err, errStillCreating) {
		return river.JobSnooze(closeWaitDelay)
	}
	return jobError(err)
}

func (w *closeWorker) Timeout(*river.Job[CloseArgs]) time.Duration { return jobTimeout }

func (s *Service) CloseForOrder(ctx context.Context, orderNo string) (bool, error) {
	if err := s.requireProvider(ctx); err != nil {
		return false, err
	}
	if _, ok := db.TxFrom(ctx); ok {
		return false, errInTransaction
	}
	orderNo = strings.TrimSpace(orderNo)
	if orderNo == "" {
		return false, apperr.DeveloperOnly(apperr.KindInvalidInput, "the order number must not be empty")
	}
	queued := false
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		queued = false
		pay, err := store.New(s.d.DB.Conn(ctx)).LockPaymentByOrderNo(ctx, orderNo)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		switch model.PaymentStatus(pay.Status) {
		case model.PaymentCreating, model.PaymentAwaitingPayment:
		case model.PaymentProcessing, model.PaymentSucceeded, model.PaymentCanceled, model.PaymentCreateFailed, model.PaymentAnomaly:
			return nil
		}
		args := CloseArgs{PaymentID: pay.ID}
		opts := args.InsertOpts()
		queued = true
		return s.d.Jobs.Enqueue(ctx, args, &opts)
	})
	return queued, err
}

func (s *Service) Close(ctx context.Context, paymentID ids.PaymentID) error {
	if err := s.requireProvider(ctx); err != nil {
		return err
	}
	if _, ok := db.TxFrom(ctx); ok {
		return errInTransaction
	}
	p := s.d.Provider
	q := store.New(s.d.DB.Conn(ctx))
	pay, err := q.PaymentByID(ctx, paymentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if pay.Status == string(model.PaymentCreating) {
		res, cerr := s.create(ctx, paymentID, callTimeout)
		if cerr != nil {
			return fmt.Errorf("%w：%w", errStillCreating, cerr)
		}
		pay = res.row
		if pay.Status == string(model.PaymentCreating) {
			return errStillCreating
		}
	}
	switch model.PaymentStatus(pay.Status) {
	case model.PaymentAwaitingPayment:
	case model.PaymentCreating, model.PaymentProcessing, model.PaymentSucceeded, model.PaymentCanceled, model.PaymentCreateFailed, model.PaymentAnomaly:
		return nil
	}
	att, err := q.EffectiveAttempt(ctx, paymentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if att.Provider != p.Name() || att.ExternalPaymentID == nil || attemptClosed(att.State) {
		return nil
	}
	startedAt := s.d.Now().UTC()
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	snap, err := p.CancelPayment(callCtx, *att.ExternalPaymentID)
	if err != nil {
		return err
	}
	wctx, cancelWrite := detachedWrite(ctx)
	defer cancelWrite()
	return s.d.DB.InTx(wctx, func(ctx context.Context) error {
		_, err := s.applySnapshot(ctx, paymentID, att.ID, p.Name(), snap, startedAt)
		return err
	})
}
