package charge

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/platform/workqueue"
)

const (
	callTimeout        = 20 * time.Second
	requestCallTimeout = 10 * time.Second
	createJobDelay     = writeTimeout + requestCallTimeout + writeTimeout + 5*time.Second
	descriptionMax     = 200
	writeTimeout       = 15 * time.Second
	jobTimeout         = callTimeout + 3*writeTimeout
	maxAttempts        = 8
	sweepBatch         = 100
	eventGrace         = time.Minute
	createIdle         = 10 * time.Minute
	readIdle           = 30 * time.Minute

	IdempotencyRetention = 24 * time.Hour

	ResendWindow = 23 * time.Hour

	NotFoundWait = time.Hour

	NotFoundAfter = ResendWindow + NotFoundWait

	LookupFailureLimit = 5

	EventRetention       = 30 * 24 * time.Hour
	syncProcessor        = "payment.charge_sync"
	eventProcessor       = "payment.charge_event"
	failedRefused        = "provider_refused"
	failedAmountTooSmall = "amount_too_small"
	failedNotFound       = "provider_not_found"
	failedFullyRefunded  = "fully_refunded"
)

const _ = uint64(IdempotencyRetention - ResendWindow - 1)

type Deps struct {
	DB       *db.DB
	Events   *events.Bus
	Jobs     jobs.Enqueuer
	Inbox    *inbox.Inbox
	Provider Provider

	Audit  *adminaudit.Log
	Now    func() time.Time
	Logger *slog.Logger

	NewID func() uuid.UUID
}

type Service struct {
	d           Deps
	settleQueue *workqueue.Queue[ids.PaymentOrderID]
}

func detachedWrite(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(db.WithLockWait(context.WithoutCancel(ctx), writeTimeout), writeTimeout)
}

func New(d Deps) *Service {
	if d.DB == nil || d.Events == nil || d.Jobs == nil || d.Now == nil || d.Logger == nil {
		panic("payment/charge: missing dependency")
	}
	if d.Provider != nil && (d.Inbox == nil || d.Audit == nil) {
		panic("payment/charge: Inbox and Audit are required with a provider")
	}
	if d.NewID == nil {
		d.NewID = uuid.NewV7
	}
	s := &Service{d: d}
	s.settleQueue = workqueue.New(settleQueueConfig, workqueue.Deps[ids.PaymentOrderID]{
		Store: settleStore{db: d.DB}, Tx: d.DB, Now: d.Now, NewID: d.NewID, Logger: d.Logger,
	})
	if d.Provider != nil {
		d.Inbox.Register(inbox.Source{Provider: d.Provider.Name(), Retention: EventRetention, Handle: s.handleEvent})
	}
	return s
}

func (s *Service) Configured() bool { return s.d.Provider != nil }

func (s *Service) requireProvider(ctx context.Context) error {
	if s.d.Provider == nil {
		return apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentProviderNotConfigured(uitext.LocaleFrom(ctx)))
	}
	return nil
}

var errInTransaction = errors.New("charge: 會呼叫 provider 的方法不能在 transaction 內呼叫")

func (s *Service) CreatePayment(ctx context.Context, buyerID ids.BuyerID, orders []Order) (model.Payment, error) {
	if err := s.requireProvider(ctx); err != nil {
		return model.Payment{}, err
	}
	if _, ok := db.TxFrom(ctx); ok {
		return model.Payment{}, errInTransaction
	}
	if err := model.Positive(buyerID); err != nil {
		return model.Payment{}, err
	}
	if len(orders) == 0 {
		return model.Payment{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "at least one order is required")
	}
	seen := make(map[string]struct{}, len(orders))
	for _, order := range orders {
		if _, dup := seen[order.OrderNo]; dup {
			return model.Payment{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "duplicate order number")
		}
		seen[order.OrderNo] = struct{}{}
		if order.BuyerID != buyerID {
			return model.Payment{}, apperr.ForUser(apperr.KindNotFound, text.PaymentOrderNotFound(uitext.LocaleFrom(ctx)))
		}
	}
	row, err := s.ensureRow(ctx, buyerID, orders)
	if err != nil {
		return model.Payment{}, err
	}
	if row.Status == string(model.PaymentCreating) {
		return s.createInRequest(ctx, row)
	}
	if err := amountTooSmallRefusal(row); err != nil {
		return model.Payment{}, err
	}
	return s.view(ctx, row)
}

const MaxPaymentOrders = model.MaxCreatePaymentRequestOrderNos

var errOrderTaken = errors.New("charge: 訂單已屬於另一筆付款")

func (s *Service) ensureRow(ctx context.Context, buyerID ids.BuyerID, orders []Order) (store.PaymentPayment, error) {
	for attempt := 0; ; attempt++ {
		row, err := s.ensureRowOnce(ctx, buyerID, orders)
		if errors.Is(err, errOrderTaken) && attempt == 0 {
			continue
		}
		return row, err
	}
}

func (s *Service) ensureRowOnce(ctx context.Context, buyerID ids.BuyerID, orders []Order) (store.PaymentPayment, error) {
	l := uitext.LocaleFrom(ctx)
	var row store.PaymentPayment
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		now := s.d.Now().UTC()
		existing, err := existingGroup(ctx, q, orders)
		if err != nil {
			return err
		}
		if existing == nil {
			for _, order := range orders {
				if err := orderRefusal(l, order); err != nil {
					return err
				}
			}
			if err := sameCurrency(l, orders); err != nil {
				return err
			}
			paymentID := ids.New[ids.PaymentID](s.d.NewID)
			if err := q.InsertPayment(ctx, newPaymentParams(paymentID, buyerID, orders, s.d.Provider.Name(), now)); err != nil {
				return err
			}
			for _, order := range orders {
				n, err := q.InsertPaymentOrder(ctx, store.InsertPaymentOrderParams{ID: ids.New[ids.PaymentOrderID](s.d.NewID), PaymentID: paymentID, OrderNo: order.OrderNo, StoreID: order.StoreID, Amount: order.Amount, Currency: order.Currency, Now: now})
				if err != nil {
					return err
				}
				if n == 0 {
					return errOrderTaken
				}
			}
			existing = &existingPayment{paymentID: paymentID}
		}
		row, err = q.PaymentByID(ctx, existing.paymentID)
		if err != nil {
			return err
		}
		if row.Status == string(model.PaymentSucceeded) {
			return nil
		}
		for _, order := range orders {
			if err := orderRefusal(l, order); err != nil {
				return err
			}
		}
		stored, err := q.PaymentOrdersOfPayment(ctx, row.ID)
		if err != nil {
			return err
		}
		if row.Status == string(model.PaymentCreateFailed) || row.Status == string(model.PaymentCanceled) {
			row, err = q.ResetPayment(ctx, store.ResetPaymentParams{
				ID: row.ID, BuyerID: buyerID, Amount: totalOf(orders), Provider: s.d.Provider.Name(), Description: paymentDescription(orders[0]), Now: now,
			})
			if err != nil {
				return err
			}
			if err := s.renewAttempt(ctx, q, row.ID, now); err != nil {
				return err
			}
			byNo := make(map[string]store.PaymentPaymentOrder, len(stored))
			for _, o := range stored {
				byNo[o.OrderNo] = o
			}
			for _, order := range orders {
				if _, err := q.UpdatePaymentOrderTerms(ctx, store.UpdatePaymentOrderTermsParams{ID: byNo[order.OrderNo].ID, StoreID: order.StoreID, Amount: order.Amount}); err != nil {
					return err
				}
			}
			stored, err = q.PaymentOrdersOfPayment(ctx, row.ID)
			if err != nil {
				return err
			}
		}
		if row.BuyerID != buyerID || !sameTerms(stored, orders) {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentOrderChanged(l))
		}
		if row.Status == string(model.PaymentCreating) {
			if err := q.EnsureEffectiveAttempt(ctx, store.EnsureEffectiveAttemptParams{ID: ids.New[ids.PaymentAttemptID](s.d.NewID), PaymentID: row.ID, Now: now}); err != nil {
				return err
			}
			return enqueueCreateAt(ctx, s.d.Jobs, row.ID, now.Add(createJobDelay))
		}
		return nil
	})
	return row, err
}

type existingPayment struct{ paymentID ids.PaymentID }

func existingGroup(ctx context.Context, q *store.Queries, orders []Order) (*existingPayment, error) {
	l := uitext.LocaleFrom(ctx)
	var paymentID ids.PaymentID
	found := 0
	for _, order := range orders {
		o, err := q.PaymentOrderByOrderNo(ctx, order.OrderNo)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if found > 0 && o.PaymentID != paymentID {
			return nil, apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentOrdersInOtherPayments(l))
		}
		paymentID = o.PaymentID
		found++
	}
	if found == 0 {
		return nil, nil
	}
	stored, err := q.PaymentOrdersOfPayment(ctx, paymentID)
	if err != nil {
		return nil, err
	}
	if found != len(orders) || len(stored) != len(orders) {
		return nil, apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentOrdersPaymentMismatch(l))
	}
	return &existingPayment{paymentID: paymentID}, nil
}

func sameTerms(stored []store.PaymentPaymentOrder, orders []Order) bool {
	byNo := make(map[string]store.PaymentPaymentOrder, len(stored))
	for _, o := range stored {
		byNo[o.OrderNo] = o
	}
	for _, order := range orders {
		o, ok := byNo[order.OrderNo]
		if !ok || o.StoreID != order.StoreID || o.Amount != order.Amount || o.Currency != order.Currency {
			return false
		}
	}
	return len(stored) == len(orders)
}

func paymentDescription(order Order) string {
	d := strings.TrimSpace(order.Description)
	if d == "" {
		return order.OrderNo
	}
	if utf8.RuneCountInString(d) > descriptionMax {
		d = strings.TrimSpace(string([]rune(d)[:descriptionMax]))
	}
	return d
}

func orderRefusal(l uitext.Locale, order Order) error {
	if !order.Payable {
		return apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentOrderNotPayable(l))
	}
	if order.Amount <= 0 {
		return apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentZeroAmountOrder(l))
	}
	if order.Currency == "" {
		return apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentOrderWithoutCurrency(l))
	}
	return nil
}

func sameCurrency(l uitext.Locale, orders []Order) error {
	for _, o := range orders[1:] {
		if o.Currency != orders[0].Currency {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.PaymentMixedCurrencies(l))
		}
	}
	return nil
}

func (s *Service) createInRequest(ctx context.Context, row store.PaymentPayment) (model.Payment, error) {
	res, err := s.create(ctx, row.ID, requestCallTimeout)
	if err != nil {
		s.d.Logger.WarnContext(ctx, "payment.intent_pending", "payment_id", row.ID.String(), "error", err)
		latest, rerr := store.New(s.d.DB.Conn(ctx)).PaymentByID(ctx, row.ID)
		if rerr != nil {
			return model.Payment{}, rerr
		}
		res = createResult{row: latest}
	}
	if res.clientSecret == "" && res.row.Status == string(model.PaymentAwaitingPayment) {
		out, verr := s.view(ctx, res.row)
		if verr == nil {
			return out, nil
		}
		s.d.Logger.WarnContext(ctx, "payment.client_secret_unreadable", "payment_id", row.ID.String(), "error", verr)
	}
	if err := amountTooSmallRefusal(res.row); err != nil {
		return model.Payment{}, err
	}
	return s.toModelWithOrders(ctx, res.row, res.clientSecret)
}

func amountTooSmallRefusal(row store.PaymentPayment) error {
	if row.Status == string(model.PaymentCreateFailed) && row.FailureReason != nil && *row.FailureReason == failedAmountTooSmall {
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the amount is below the provider minimum").WithReason(apperr.ReasonPaymentAmountTooSmall)
	}
	return nil
}

func (s *Service) GetPayment(ctx context.Context, buyerID ids.BuyerID, orderNo string) (model.Payment, error) {
	if err := s.requireProvider(ctx); err != nil {
		return model.Payment{}, err
	}
	if _, ok := db.TxFrom(ctx); ok {
		return model.Payment{}, errInTransaction
	}
	if err := model.Positive(buyerID); err != nil {
		return model.Payment{}, err
	}
	row, err := store.New(s.d.DB.Conn(ctx)).PaymentByOrderNo(ctx, strings.TrimSpace(orderNo))
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.BuyerID != buyerID) {
		return model.Payment{}, apperr.ForUser(apperr.KindNotFound, text.PaymentPaymentNotFound(uitext.LocaleFrom(ctx)))
	}
	if err != nil {
		return model.Payment{}, err
	}
	return s.view(ctx, row)
}

func (s *Service) view(ctx context.Context, row store.PaymentPayment) (model.Payment, error) {
	out, err := s.toModelWithOrders(ctx, row, "")
	if err != nil {
		return model.Payment{}, err
	}
	if row.Status != string(model.PaymentAwaitingPayment) || row.ExternalPaymentID == nil || row.Provider != s.d.Provider.Name() {
		return out, nil
	}
	callCtx, cancel := context.WithTimeout(ctx, requestCallTimeout)
	defer cancel()
	snap, err := s.d.Provider.GetPayment(callCtx, *row.ExternalPaymentID)
	if err != nil {
		return model.Payment{}, apperr.WithCause(apperr.ForUser(apperr.KindUnavailable, text.PaymentPaymentInfoUnavailable(uitext.LocaleFrom(ctx))), err)
	}
	if snap.State != StateAwaitingPayment {
		if err := s.d.DB.InTx(ctx, func(ctx context.Context) error { return enqueueSync(ctx, s.d.Jobs, row.ID) }); err != nil {
			return model.Payment{}, err
		}
		return out, nil
	}
	out.ClientSecret = snap.ClientSecret
	return out, nil
}

func (s *Service) toModelWithOrders(ctx context.Context, r store.PaymentPayment, clientSecret string) (model.Payment, error) {
	orders, err := store.New(s.d.DB.Conn(ctx)).PaymentOrdersOfPayment(ctx, r.ID)
	if err != nil {
		return model.Payment{}, err
	}
	return toModel(r, orders, clientSecret), nil
}

func toPaymentOrders(rows []store.PaymentPaymentOrder) []model.PaymentOrder {
	out := make([]model.PaymentOrder, len(rows))
	for i, o := range rows {
		out[i] = model.PaymentOrder{ID: o.ID, OrderNo: o.OrderNo, StoreID: o.StoreID, Amount: o.Amount, Currency: o.Currency}
	}
	return out
}

func toModel(r store.PaymentPayment, orders []store.PaymentPaymentOrder, clientSecret string) model.Payment {
	p := model.Payment{
		ID: r.ID, BuyerID: r.BuyerID, Amount: r.Amount, Currency: r.Currency, Provider: r.Provider,
		Status: model.PaymentStatus(r.Status), PaidAt: r.PaidAt, CreatedAt: r.CreatedAt, ClientSecret: clientSecret, Orders: toPaymentOrders(orders),
	}
	if r.LastError != nil {
		p.LastError = *r.LastError
	}
	return p
}

func (s *Service) handleEvent(ctx context.Context, e inbox.Event) error {
	if id, ok := disputeOfRoute(e.RouteKey); ok {
		return enqueueDisputeSync(ctx, s.d.Jobs, id)
	}
	outcome, err := s.queueRoute(ctx, e.Provider, e.RouteKey)
	if err != nil || outcome != routeUnknown {
		return err
	}
	return s.d.Inbox.MarkProcessed(ctx, e.Provider, e.EventID, eventProcessor)
}

type routeOutcome int

const (
	routeUnknown routeOutcome = iota
	routeSynced
	routeAdopted
)

func (s *Service) queueRoute(ctx context.Context, provider, route string) (routeOutcome, error) {
	q := store.New(s.d.DB.Conn(ctx))
	if external, ok := refundOfRoute(route); ok {
		attempt, err := q.RefundAttemptByExternal(ctx, store.RefundAttemptByExternalParams{Provider: provider, ExternalRefundID: &external})
		if errors.Is(err, pgx.ErrNoRows) {
			return routeAdopted, enqueueRefundAdopt(ctx, s.d.Jobs, external)
		}
		if err != nil {
			return routeUnknown, err
		}
		return routeSynced, enqueueRefundSync(ctx, s.d.Jobs, attempt.RefundID)
	}
	row, err := q.PaymentByExternal(ctx, store.PaymentByExternalParams{Provider: provider, ExternalPaymentID: &route})
	if errors.Is(err, pgx.ErrNoRows) {
		return routeUnknown, nil
	}
	if err != nil {
		return routeUnknown, err
	}
	return routeSynced, enqueueSync(ctx, s.d.Jobs, row.ID)
}
