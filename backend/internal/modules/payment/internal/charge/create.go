package charge

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

type createResult struct {
	row          store.PaymentPayment
	clientSecret string
}

func (s *Service) Create(ctx context.Context, paymentID uuid.UUID, final bool) error {
	if _, ok := db.TxFrom(ctx); ok {
		return errInTransaction
	}
	_, err := s.create(ctx, paymentID, callTimeout)
	if err != nil && final {
		s.d.Logger.WarnContext(ctx, "payment：補做建立 PaymentIntent 用完重試，留給週期掃描", "payment_id", paymentID.String(), "err", err)
		return nil
	}
	return err
}

func (s *Service) create(ctx context.Context, paymentID uuid.UUID, timeout time.Duration) (createResult, error) {
	if err := s.requireProvider(); err != nil {
		return createResult{}, err
	}
	p := s.d.Provider
	row, err := store.New(s.d.DB.Conn(ctx)).PaymentByID(ctx, paymentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return createResult{}, nil
	}
	if err != nil {
		return createResult{}, err
	}
	if row.Status != string(model.PaymentCreating) {
		return createResult{row: row}, nil
	}
	now := s.d.Now().UTC()
	if row.Provider != p.Name() {
		rebound, err := s.rebind(ctx, paymentID, p.Name(), now)
		if err != nil {
			return createResult{}, err
		}
		if rebound.Status != string(model.PaymentCreating) {
			return createResult{row: rebound}, nil
		}
		if rebound.Provider != p.Name() {
			return s.anomalyPayment(ctx, paymentID, "provider_changed_after_call", rebound.Provider)
		}
		row = rebound
	}
	current, err := store.New(s.d.DB.Conn(ctx)).EffectiveAttempt(ctx, paymentID)
	if err != nil {
		return createResult{}, fmt.Errorf("charge: 付款 %s 建立中卻沒有有效的嘗試：%w", paymentID, err)
	}
	if !inResendWindow(current.CalledAt, now) {
		return s.lookupCreate(ctx, row, current, now, timeout)
	}
	called, attempt, err := s.markCalled(ctx, paymentID, now)
	if err != nil {
		return createResult{}, err
	}
	if called.Status != string(model.PaymentCreating) {
		return createResult{row: called}, nil
	}
	orders, err := store.New(s.d.DB.Conn(ctx)).PaymentOrdersOfPayment(ctx, paymentID)
	if err != nil {
		return createResult{}, err
	}
	orderNos := make([]string, len(orders))
	for i, o := range orders {
		orderNos[i] = o.OrderNo
	}
	startedAt := s.d.Now().UTC()
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	snap, err := p.CreatePayment(callCtx, CreateInput{
		PaymentID: called.ID, OrderNos: orderNos, Amount: called.Amount, Currency: called.Currency, Description: called.Description,
		TransferGroup: TransferGroupOf(called.ID), IdempotencyKey: attempt.ID.String(),
	})
	switch s.classify(ctx, "create_payment", err) {
	case callRefused:
		s.d.Logger.WarnContext(ctx, "payment：provider 永久拒絕建立 PaymentIntent", "payment_id", paymentID.String(), "err", err)
		if errors.Is(err, ErrAmountTooSmall) {
			return s.failCreate(ctx, paymentID, failedAmountTooSmall)
		}
		return s.failCreate(ctx, paymentID, failedRefused)
	case callRetryable:
		if !firstCall(current.CalledAt, attempt.CalledAt, now) {
			s.d.Logger.WarnContext(ctx, "payment：重送建立 PaymentIntent 被拒絕，但這把鍵之前的呼叫結果不明，不換鍵", "payment_id", paymentID.String(), "err", err)
			return createResult{}, err
		}
		s.d.Logger.WarnContext(ctx, "payment：provider 拒絕建立 PaymentIntent、沒有執行，換新冪等鍵重試", "payment_id", paymentID.String(), "err", err)
		if rerr := s.rotateCreateKey(ctx, paymentID, attempt.ID, now); rerr != nil {
			return createResult{}, errors.Join(err, rerr)
		}
		return createResult{}, err
	case callThrottled:
		s.d.Logger.WarnContext(ctx, "payment：provider 對建立 PaymentIntent 限流，沒有執行，同一把鍵稍後重送", "payment_id", paymentID.String(), "err", err)
		return createResult{}, err
	case callUnknown:
		return createResult{}, err
	case callSucceeded:
	}
	return s.acceptCreated(ctx, paymentID, attempt.ID, p.Name(), snap, startedAt)
}

func (s *Service) acceptCreated(ctx context.Context, paymentID, attemptID uuid.UUID, provider string, snap Snapshot, startedAt time.Time) (createResult, error) {
	wctx, cancelWrite := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancelWrite()
	var out createResult
	err := s.d.DB.InTx(wctx, func(ctx context.Context) error {
		out = createResult{}
		res, err := s.applySnapshot(ctx, paymentID, attemptID, provider, snap, startedAt)
		out.row = res.row
		if res.written && res.row.Status == string(model.PaymentAwaitingPayment) {
			out.clientSecret = snap.ClientSecret
		}
		return err
	})
	if errors.Is(err, ErrAnomaly) {
		return s.anomalyPayment(ctx, paymentID, "reply_mismatch", snap.ExternalID)
	}
	return out, err
}

func (s *Service) lookupCreate(ctx context.Context, row store.PaymentPayment, attempt store.PaymentPaymentAttempt, now time.Time, timeout time.Duration) (createResult, error) {
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	startedAt := s.d.Now().UTC()
	snap, found, err := s.d.Provider.FindPayment(callCtx, attempt.ID.String(), createdLowerBound(*attempt.CalledAt))
	if err != nil {
		return s.createLookupFailed(ctx, row, err)
	}
	if attempt.LookupFailures > 0 {
		if err := s.inShortTx(ctx, func(ctx context.Context) error {
			return store.New(s.d.DB.Conn(ctx)).ClearAttemptLookupFailures(ctx, row.ID)
		}); err != nil {
			return createResult{}, err
		}
	}
	if found {
		return s.acceptCreated(ctx, row.ID, attempt.ID, s.d.Provider.Name(), snap, startedAt)
	}
	if now.Sub(*attempt.CalledAt) < NotFoundAfter {
		return createResult{}, fmt.Errorf("%w：付款 %s", errNotFoundYet, row.ID)
	}
	s.d.Logger.WarnContext(ctx, "payment：查回證明 provider 沒有這個 PaymentIntent，進 CREATE_FAILED", "payment_id", row.ID.String())
	return s.failCreate(ctx, row.ID, failedNotFound)
}

func (s *Service) inShortTx(ctx context.Context, fn func(context.Context) error) error {
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	return s.d.DB.InTx(wctx, fn)
}

func (s *Service) createLookupFailed(ctx context.Context, row store.PaymentPayment, cause error) (createResult, error) {
	var n int32
	err := s.inShortTx(ctx, func(ctx context.Context) error {
		var err error
		n, err = store.New(s.d.DB.Conn(ctx)).BumpAttemptLookupFailures(ctx, store.BumpAttemptLookupFailuresParams{PaymentID: row.ID, Now: s.d.Now().UTC()})
		if errors.Is(err, pgx.ErrNoRows) {
			n = 0
			return nil
		}
		return err
	})
	if err != nil {
		return createResult{}, errors.Join(cause, err)
	}
	if n >= LookupFailureLimit {
		return s.anomalyPayment(ctx, row.ID, "lookup_failed", "")
	}
	return createResult{}, fmt.Errorf("charge: 付款 %s 查回失敗：%w", row.ID, cause)
}

func (s *Service) rotateCreateKey(ctx context.Context, paymentID, attemptID uuid.UUID, now time.Time) error {
	return s.inShortTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		locked, err := q.LockPayment(ctx, paymentID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if locked.Status != string(model.PaymentCreating) || locked.ExternalPaymentID != nil {
			return nil
		}
		current, err := q.EffectiveAttempt(ctx, paymentID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && current.ID != attemptID) {
			return nil
		}
		if err != nil {
			return err
		}
		return s.renewAttempt(ctx, q, paymentID, now)
	})
}

func (s *Service) renewAttempt(ctx context.Context, q *store.Queries, paymentID uuid.UUID, now time.Time) error {
	if _, err := q.SupersedeEffectiveAttempt(ctx, store.SupersedeEffectiveAttemptParams{PaymentID: paymentID, Now: &now}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return q.EnsureEffectiveAttempt(ctx, store.EnsureEffectiveAttemptParams{ID: s.d.NewID(), PaymentID: paymentID, Now: now})
}

func (s *Service) anomalyPayment(ctx context.Context, paymentID uuid.UUID, reason, detail string) (createResult, error) {
	s.d.Logger.ErrorContext(ctx, "payment：建立付款進 ANOMALY，待人工核對 provider", "payment_id", paymentID.String(), "reason", reason, "external_id", detail)
	var row store.PaymentPayment
	err := s.inShortTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		r, err := q.AnomalyPayment(ctx, store.AnomalyPaymentParams{ID: paymentID, Reason: &reason, Now: s.d.Now().UTC()})
		if errors.Is(err, pgx.ErrNoRows) {
			row, err = q.PaymentByID(ctx, paymentID)
			return err
		}
		if err != nil {
			return err
		}
		row = r
		s.d.Logger.ErrorContext(ctx, "payment：付款進 ANOMALY，待人工核對 provider", "payment_id", r.ID.String(), "reason", withDetail(reason, detail))
		return nil
	})
	return createResult{row: row}, err
}

func (s *Service) rebind(ctx context.Context, paymentID uuid.UUID, provider string, now time.Time) (store.PaymentPayment, error) {
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	var row store.PaymentPayment
	err := s.d.DB.InTx(wctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		r, err := q.RebindCreatingPayment(ctx, store.RebindCreatingPaymentParams{ID: paymentID, Provider: provider, Now: now})
		if errors.Is(err, pgx.ErrNoRows) {
			r, err = q.PaymentByID(ctx, paymentID)
			row = r
			return err
		}
		if err != nil {
			return err
		}
		row = r
		return s.renewAttempt(ctx, q, paymentID, now)
	})
	return row, err
}

func (s *Service) markCalled(ctx context.Context, paymentID uuid.UUID, now time.Time) (store.PaymentPayment, store.PaymentPaymentAttempt, error) {
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	var row store.PaymentPayment
	var attempt store.PaymentPaymentAttempt
	err := s.d.DB.InTx(wctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		var err error
		attempt, err = q.MarkAttemptCalled(ctx, store.MarkAttemptCalledParams{PaymentID: paymentID, Now: now})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		noRow := err != nil
		row, err = q.PaymentByID(ctx, paymentID)
		if err != nil {
			return err
		}
		if noRow && row.Status == string(model.PaymentCreating) {
			return fmt.Errorf("charge: 付款 %s 建立中卻沒有對應的有效嘗試", paymentID)
		}
		return nil
	})
	return row, attempt, err
}

func (s *Service) failCreate(ctx context.Context, paymentID uuid.UUID, reason string) (createResult, error) {
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	var row store.PaymentPayment
	err := s.d.DB.InTx(wctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		r, err := q.FailPaymentCreate(ctx, store.FailPaymentCreateParams{ID: paymentID, FailureReason: &reason, Now: s.d.Now().UTC()})
		if errors.Is(err, pgx.ErrNoRows) {
			r, err = q.PaymentByID(ctx, paymentID)
		}
		row = r
		return err
	})
	return createResult{row: row}, err
}

type applyResult struct {
	row     store.PaymentPayment
	written bool
	judged  bool
}

func (s *Service) applySnapshot(ctx context.Context, paymentID, attemptID uuid.UUID, provider string, snap Snapshot, startedAt time.Time) (applyResult, error) {
	q := store.New(s.d.DB.Conn(ctx))
	locked, err := q.LockPayment(ctx, paymentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return applyResult{}, nil
	}
	if err != nil {
		return applyResult{}, err
	}
	att, err := q.AttemptByID(ctx, store.AttemptByIDParams{ID: attemptID, PaymentID: paymentID})
	if errors.Is(err, pgx.ErrNoRows) {
		return applyResult{row: locked}, nil
	}
	if err != nil {
		return applyResult{}, err
	}
	if att.Provider != provider {
		s.d.Logger.WarnContext(ctx, "payment：快照來自另一個 provider 設定，丟棄", "payment_id", paymentID.String(), "attempt_provider", att.Provider, "snapshot_provider", provider)
		return applyResult{row: locked}, nil
	}
	if snap.ExternalID == "" || (att.ExternalPaymentID != nil && *att.ExternalPaymentID != snap.ExternalID) {
		return applyResult{row: locked}, fmt.Errorf("%w：外部 ID %q 與列上的不同", ErrAnomaly, snap.ExternalID)
	}
	if snap.Amount != locked.Amount {
		return applyResult{row: locked}, fmt.Errorf("%w：provider 的金額 %d 與列上的 %d 不同", ErrAnomaly, snap.Amount, locked.Amount)
	}
	if snap.Currency != locked.Currency {
		return applyResult{row: locked}, fmt.Errorf("%w：provider 的幣別 %q 與列上的 %q 不同", ErrAnomaly, snap.Currency, locked.Currency)
	}
	if !snap.State.Valid() {
		return applyResult{row: locked}, errUnknownState
	}
	if err := checkSucceededSnapshot(snap); err != nil {
		return applyResult{row: locked}, err
	}
	stored, err := q.ApplyAttemptSnapshot(ctx, store.ApplyAttemptSnapshotParams{ID: att.ID, ExternalPaymentID: snap.ExternalID, State: attemptState(snap.State), FetchedAt: &startedAt})
	if errors.Is(err, pgx.ErrNoRows) {
		return applyResult{row: locked}, nil
	}
	if err != nil {
		return applyResult{}, err
	}
	if stored.SupersededAt != nil {
		return s.applyLate(ctx, q, locked, stored, snap, startedAt)
	}
	return s.writeRow(ctx, q, locked, stored, snap, startedAt)
}

func (s *Service) writeRow(ctx context.Context, q *store.Queries, locked store.PaymentPayment, att store.PaymentPaymentAttempt, snap Snapshot, startedAt time.Time) (applyResult, error) {
	next, keep, err := Next(model.PaymentStatus(locked.Status), snap)
	if err != nil {
		return applyResult{row: locked}, err
	}
	if keep {
		if locked.Status == string(model.PaymentAnomaly) {
			s.d.Logger.ErrorContext(ctx, "payment：ANOMALY 付款收到 provider 快照，待人工核對", "payment_id", locked.ID.String(), "reason", withDetail("snapshot_on_anomaly_"+string(snap.State), snap.ExternalID))
		}
		s.d.Logger.WarnContext(ctx, "payment：provider 的快照與付款列的終局狀態衝突，不覆蓋", "payment_id", locked.ID.String(), "status", locked.Status, "snapshot_state", string(snap.State))
		return applyResult{row: locked, judged: true}, nil
	}
	params := store.ApplyPaymentIntentSnapshotParams{
		ID: locked.ID, Status: string(next), Provider: att.Provider, ExternalPaymentID: &snap.ExternalID,
		FetchedAt: &startedAt, Now: s.d.Now().UTC(),
	}
	if next == model.PaymentSucceeded {
		paidAt := snap.PaidAt.UTC()
		params.ExternalChargeID, params.PaidAt = &snap.ChargeID, &paidAt
	} else if snap.LastError != "" {
		params.LastError = &snap.LastError
	}
	written, err := q.ApplyPaymentIntentSnapshot(ctx, params)
	if err != nil {
		return applyResult{}, err
	}
	if next == model.PaymentSucceeded {
		if err := s.recordPaymentSettlement(ctx, q, written, snap); err != nil {
			if !errors.Is(err, ErrAnomaly) {
				return applyResult{}, err
			}
			s.d.Logger.WarnContext(ctx, "payment：入帳事實不可用，付款照常成功，對平等入帳事實", "payment_id", written.ID.String(), "err", err)
		}
	}
	if next != model.PaymentStatus(locked.Status) {
		orders, oerr := q.PaymentOrdersOfPayment(ctx, written.ID)
		if oerr != nil {
			return applyResult{}, oerr
		}
		err = events.Publish(ctx, s.d.Events, model.PaymentChanged{
			OccurredAt: written.UpdatedAt, PaymentID: written.ID, BuyerID: written.BuyerID, Amount: written.Amount, Orders: toPaymentOrders(orders),
			Provider: written.Provider, Status: next, Previous: model.PaymentStatus(locked.Status), PaidAt: written.PaidAt, LastError: derefString(written.LastError),
		})
		if err != nil {
			return applyResult{}, err
		}
	}
	return applyResult{row: written, written: true, judged: true}, nil
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
