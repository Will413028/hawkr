package lifecycle

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/grouppaid"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
)

const (
	cancelBatchSize       = 100
	maxGroupCancelRetries = 3
)

var errGroupStateChanged = errors.New("ordering: pending group state changed concurrently")

type Calendar interface {
	Load(ctx context.Context) (*bizcalendar.Calendar, error)
}

type Catalog interface {
	RestoreStock(ctx context.Context, key, deductKey string, items []catalog.StockItem) error
}

type Coupon interface {
	Release(ctx context.Context, orderNo string) (coupon.ReleaseResult, error)
}

type Payments interface {
	CreatePayment(ctx context.Context, buyerID ids.BuyerID, orders []payment.PaymentOrder) (payment.Payment, error)
	CreatePaymentRefund(ctx context.Context, in payment.RefundRequest) (payment.PaymentRefund, error)
	CloseOrderPayment(ctx context.Context, orderNo string) (bool, error)
}

type Deps struct {
	DB       *db.DB
	Events   *events.Bus
	Jobs     jobs.Enqueuer
	Calendar Calendar
	Catalog  Catalog
	Coupon   Coupon
	Payments Payments
	NewID    func() uuid.UUID
	Now      func() time.Time
	Logger   *slog.Logger
}

type repo interface {
	InTx(ctx context.Context, fn func(context.Context) error) error
	ListOrdersForPayment(ctx context.Context, orderNos []string) ([]store.ListOrdersForPaymentRow, error)
	GetOrderForUpdateByOrderNo(ctx context.Context, orderNo string) (store.GetOrderForUpdateByOrderNoRow, error)
	MarkOrderPaid(ctx context.Context, arg store.MarkOrderPaidParams) (int64, error)
	ListExpiredPendingOrders(ctx context.Context, arg store.ListExpiredPendingOrdersParams) ([]store.ListExpiredPendingOrdersRow, error)
	ListPendingOrdersByStoreID(ctx context.Context, arg store.ListPendingOrdersByStoreIDParams) ([]store.ListPendingOrdersByStoreIDRow, error)
	ListPendingOrdersByCheckoutID(ctx context.Context, checkoutID *ids.CheckoutID) ([]store.ListPendingOrdersByCheckoutIDRow, error)
	GetPendingOrderByID(ctx context.Context, id ids.OrderID) (store.GetPendingOrderByIDRow, error)
	ListCatalogItemsByOrderIDs(ctx context.Context, orderIDs []ids.OrderID) ([]store.ListCatalogItemsByOrderIDsRow, error)
	CancelPendingOrdersByIDs(ctx context.Context, arg store.CancelPendingOrdersByIDsParams) ([]store.CancelPendingOrdersByIDsRow, error)
	InsertCancellation(ctx context.Context, arg store.InsertCancellationParams) error
	ReopenCancellationRefund(ctx context.Context, orderID ids.OrderID) error
	MarkRefundAccepted(ctx context.Context, arg store.MarkRefundAcceptedParams) error
	PublishOrderPaid(ctx context.Context, evt model.OrderPaid) error
	PublishSellerOrdersChanged(ctx context.Context, storeID ids.StoreID) error
	PublishOrderCancelled(ctx context.Context, evt model.OrderCancelled) error
	PublishCheckoutPaid(ctx context.Context, checkoutID ids.CheckoutID, paidAt time.Time) error
}

type pgRepo struct {
	db     *db.DB
	events *events.Bus
}

func (r pgRepo) q(ctx context.Context) *store.Queries { return store.New(r.db.Conn(ctx)) }

func (r pgRepo) InTx(ctx context.Context, fn func(context.Context) error) error {
	return r.db.InTx(ctx, fn)
}

func (r pgRepo) ListOrdersForPayment(ctx context.Context, orderNos []string) ([]store.ListOrdersForPaymentRow, error) {
	return r.q(ctx).ListOrdersForPayment(ctx, orderNos)
}

func (r pgRepo) GetOrderForUpdateByOrderNo(ctx context.Context, orderNo string) (store.GetOrderForUpdateByOrderNoRow, error) {
	return r.q(ctx).GetOrderForUpdateByOrderNo(ctx, orderNo)
}

func (r pgRepo) ReopenCancellationRefund(ctx context.Context, orderID ids.OrderID) error {
	return r.q(ctx).ReopenCancellationRefund(ctx, orderID)
}

func (r pgRepo) MarkRefundAccepted(ctx context.Context, arg store.MarkRefundAcceptedParams) error {
	return r.q(ctx).MarkRefundAccepted(ctx, arg)
}

func (r pgRepo) MarkOrderPaid(ctx context.Context, arg store.MarkOrderPaidParams) (int64, error) {
	return r.q(ctx).MarkOrderPaid(ctx, arg)
}

func (r pgRepo) ListExpiredPendingOrders(ctx context.Context, arg store.ListExpiredPendingOrdersParams) ([]store.ListExpiredPendingOrdersRow, error) {
	return r.q(ctx).ListExpiredPendingOrders(ctx, arg)
}

func (r pgRepo) ListPendingOrdersByStoreID(ctx context.Context, arg store.ListPendingOrdersByStoreIDParams) ([]store.ListPendingOrdersByStoreIDRow, error) {
	return r.q(ctx).ListPendingOrdersByStoreID(ctx, arg)
}

func (r pgRepo) ListPendingOrdersByCheckoutID(ctx context.Context, checkoutID *ids.CheckoutID) ([]store.ListPendingOrdersByCheckoutIDRow, error) {
	return r.q(ctx).ListPendingOrdersByCheckoutID(ctx, checkoutID)
}

func (r pgRepo) GetPendingOrderByID(ctx context.Context, id ids.OrderID) (store.GetPendingOrderByIDRow, error) {
	return r.q(ctx).GetPendingOrderByID(ctx, id)
}

func (r pgRepo) ListCatalogItemsByOrderIDs(ctx context.Context, orderIDs []ids.OrderID) ([]store.ListCatalogItemsByOrderIDsRow, error) {
	return r.q(ctx).ListCatalogItemsByOrderIDs(ctx, ids.UUIDs(orderIDs))
}

func (r pgRepo) CancelPendingOrdersByIDs(ctx context.Context, arg store.CancelPendingOrdersByIDsParams) ([]store.CancelPendingOrdersByIDsRow, error) {
	return r.q(ctx).CancelPendingOrdersByIDs(ctx, arg)
}

func (r pgRepo) InsertCancellation(ctx context.Context, arg store.InsertCancellationParams) error {
	return r.q(ctx).InsertCancellation(ctx, arg)
}

func (r pgRepo) PublishSellerOrdersChanged(ctx context.Context, storeID ids.StoreID) error {
	return model.PublishSellerOrdersChanged(ctx, r.events, storeID)
}

func (r pgRepo) PublishOrderPaid(ctx context.Context, evt model.OrderPaid) error {
	if r.events == nil {
		return nil
	}
	return events.Publish(ctx, r.events, evt)
}

func (r pgRepo) PublishCheckoutPaid(ctx context.Context, checkoutID ids.CheckoutID, paidAt time.Time) error {
	return grouppaid.Publish(ctx, r.db, r.events, checkoutID, paidAt)
}

func (r pgRepo) PublishOrderCancelled(ctx context.Context, evt model.OrderCancelled) error {
	if r.events == nil {
		return nil
	}
	return events.Publish(ctx, r.events, evt)
}

type Service struct {
	d    Deps
	repo repo
}

func New(d Deps) *Service {
	if d.DB == nil {
		panic("ordering/lifecycle: missing DB")
	}
	return newWithRepo(d, pgRepo{db: d.DB, events: d.Events})
}

func newWithRepo(d Deps, r repo) *Service {
	switch {
	case r == nil:
		panic("ordering/lifecycle: missing repo")
	case d.Jobs == nil:
		panic("ordering/lifecycle: missing Jobs")
	case d.Calendar == nil:
		panic("ordering/lifecycle: missing Calendar")
	case d.Catalog == nil:
		panic("ordering/lifecycle: missing Catalog")
	case d.Coupon == nil:
		panic("ordering/lifecycle: missing Coupon")
	case d.Payments == nil:
		panic("ordering/lifecycle: missing Payments")
	case d.NewID == nil:
		panic("ordering/lifecycle: missing NewID")
	case d.Now == nil:
		panic("ordering/lifecycle: missing Now")
	}
	required.Deps("lifecycle.newWithRepo", map[string]bool{"Logger": d.Logger == nil})
	return &Service{d: d, repo: r}
}

func (s *Service) OnPaymentChanged(ctx context.Context, evt payment.PaymentChanged) error {
	if evt.Status != payment.PaymentSucceeded || len(evt.Orders) == 0 {
		return nil
	}
	if evt.PaidAt == nil {
		return fmt.Errorf("ordering: succeeded payment %s carries no paid time", evt.PaymentID)
	}
	orders := slices.Clone(evt.Orders)
	slices.SortFunc(orders, func(a, b payment.PaymentOrderReceivable) int {
		return cmp.Compare(a.OrderNo, b.OrderNo)
	})
	paidAt := evt.PaidAt.UTC()
	return s.repo.InTx(ctx, func(ctx context.Context) error {
		var cal *bizcalendar.Calendar
		var paidCheckouts []ids.CheckoutID
		for _, po := range orders {
			row, err := s.repo.GetOrderForUpdateByOrderNo(ctx, po.OrderNo)
			if errors.Is(err, pgx.ErrNoRows) {
				s.d.Logger.ErrorContext(ctx, "ordering.payment_order_missing",
					"payment_id", evt.PaymentID,
					"order_no", po.OrderNo,
					"paid_amount", po.Amount,
					"paid_currency", po.Currency,
				)
				if err := s.refundLatePayment(ctx, evt.PaymentID, po); err != nil {
					return err
				}
				continue
			}
			if err != nil {
				return err
			}
			switch model.Status(row.Status) {
			case model.StatusPendingPayment:
				if po.Amount != row.PayableAmount || po.Currency != row.Currency {
					s.d.Logger.ErrorContext(ctx, "ordering.payment_amount_mismatch",
						"payment_id", evt.PaymentID,
						"order_no", po.OrderNo,
						"paid_amount", po.Amount,
						"paid_currency", po.Currency,
						"order_payable", row.PayableAmount,
						"order_currency", row.Currency,
					)
					if err := s.refundLatePayment(ctx, evt.PaymentID, po); err != nil {
						return err
					}
					continue
				}
				if cal == nil {
					cal, err = s.d.Calendar.Load(ctx)
					if err != nil {
						return err
					}
				}
				due, ok := model.BusinessDayEnd(cal, paidAt, int(row.HandlingDays))
				if !ok {
					return fmt.Errorf("ordering: calendar does not cover handling days for paid order %s", po.OrderNo)
				}
				n, err := s.repo.MarkOrderPaid(ctx, store.MarkOrderPaidParams{
					ID:            row.ID,
					PaidAt:        &paidAt,
					HandlingDueAt: &due,
				})
				if err != nil {
					return err
				}
				if n == 1 {
					if err := s.repo.PublishOrderPaid(ctx, model.OrderPaid{
						OrderID:       row.ID,
						OrderNo:       row.OrderNo,
						CheckoutID:    row.CheckoutID,
						BuyerID:       row.BuyerID,
						StoreID:       row.StoreID,
						Currency:      row.Currency,
						PayableAmount: row.PayableAmount,
						PaidAt:        paidAt,
						HandlingDueAt: due,
					}); err != nil {
						return err
					}
					if err := s.repo.PublishSellerOrdersChanged(ctx, row.StoreID); err != nil {
						return err
					}
					if row.CheckoutID != nil && !slices.Contains(paidCheckouts, *row.CheckoutID) {
						paidCheckouts = append(paidCheckouts, *row.CheckoutID)
					}
				}
			case model.StatusPaid, model.StatusShipped, model.StatusCompleted:
				continue
			case model.StatusCancelled:
				if err := s.repo.ReopenCancellationRefund(ctx, row.ID); err != nil {
					return err
				}
				if err := s.refundLatePayment(ctx, evt.PaymentID, po); err != nil {
					return err
				}
			}
		}
		for _, id := range paidCheckouts {
			if err := s.repo.PublishCheckoutPaid(ctx, id, paidAt); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) refundLatePayment(ctx context.Context, paymentID ids.PaymentID, po payment.PaymentOrderReceivable) error {
	args := SubmitRefundArgs{
		OrderNo:    po.OrderNo,
		Amount:     po.Amount,
		RequestKey: model.LatePaymentRefundKey(paymentID, po.OrderNo),
		Auto:       true,
	}
	opts := args.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, args, &opts)
}

func (s *Service) OnStoreSuspended(ctx context.Context, evt seller.StoreSuspended) error {
	if evt.StoreID.IsZero() {
		return nil
	}
	args := CancelStorePendingOrdersArgs{StoreID: evt.StoreID, SuspensionEventID: evt.EventID}
	opts := args.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, args, &opts)
}

func (s *Service) CancelExpiredPayments(ctx context.Context) error {
	now := s.d.Now().UTC()
	var failures []error
	var afterDue time.Time
	var afterID uuid.UUID
	for {
		rows, err := s.repo.ListExpiredPendingOrders(ctx, store.ListExpiredPendingOrdersParams{
			Now:               now,
			AfterPaymentDueAt: afterDue,
			AfterID:           afterID,
			BatchSize:         cancelBatchSize,
		})
		if err != nil {
			return errors.Join(append(failures, err)...)
		}
		spec := systemGroupCancel(model.CancelReasonPaymentTimeout, ids.StoreID{}, nil)
		if err := s.cancelEach(ctx, uniqueTargetsFromExpired(rows), spec, now, &failures); err != nil {
			return errors.Join(append(failures, err)...)
		}
		if len(rows) < cancelBatchSize {
			return errors.Join(failures...)
		}
		afterDue, afterID = rows[len(rows)-1].PaymentDueAt, rows[len(rows)-1].ID.UUID()
	}
}

func (s *Service) CancelStorePendingOrders(ctx context.Context, storeID ids.StoreID, suspensionEventID uuid.UUID) error {
	if storeID.IsZero() {
		return nil
	}
	var suspension *uuid.UUID
	if suspensionEventID != (uuid.UUID{}) {
		suspension = &suspensionEventID
	}
	now := s.d.Now().UTC()
	var failures []error
	var afterID ids.OrderID
	for {
		rows, err := s.repo.ListPendingOrdersByStoreID(ctx, store.ListPendingOrdersByStoreIDParams{
			StoreID:   storeID,
			AfterID:   afterID,
			BatchSize: cancelBatchSize,
		})
		if err != nil {
			return errors.Join(append(failures, err)...)
		}
		spec := systemGroupCancel(model.CancelReasonStoreSuspended, storeID, suspension)
		if err := s.cancelEach(ctx, uniqueTargetsFromStore(rows), spec, now, &failures); err != nil {
			return errors.Join(append(failures, err)...)
		}
		if len(rows) < cancelBatchSize {
			return errors.Join(failures...)
		}
		afterID = rows[len(rows)-1].ID
	}
}

func (s *Service) cancelEach(ctx context.Context, targets []cancelTarget, spec groupCancel, now time.Time, failures *[]error) error {
	for _, target := range targets {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := s.cancelPendingGroup(ctx, target, spec, now); err != nil {
			id := target.orderID.UUID()
			if target.checkoutID != nil {
				id = target.checkoutID.UUID()
			}
			s.d.Logger.WarnContext(ctx, "ordering.pending_cancel_failed", "target_id", id, "error", err)
			*failures = append(*failures, fmt.Errorf("pending cancel %s: %w", id, err))
		}
	}
	return nil
}

func (s *Service) SubmitRefund(ctx context.Context, args SubmitRefundArgs) error {
	_, err := s.d.Payments.CreatePaymentRefund(ctx, payment.RefundRequest{
		OrderNo:    args.OrderNo,
		Amount:     args.Amount,
		RequestKey: args.RequestKey,
		Auto:       args.Auto,
	})
	if err != nil {
		return err
	}
	kind, id := model.RefundCommandSource(args.RequestKey)
	return s.repo.MarkRefundAccepted(ctx, store.MarkRefundAcceptedParams{AcceptedAt: s.d.Now().UTC(), Kind: kind, ID: id, OrderNo: args.OrderNo})
}

func (s *Service) ClosePayment(ctx context.Context, orderNo string) error {
	_, err := s.d.Payments.CloseOrderPayment(ctx, orderNo)
	return err
}

type cancelTarget struct {
	checkoutID *ids.CheckoutID
	orderID    ids.OrderID
}

type pendingCandidate struct {
	id           ids.OrderID
	orderNo      string
	checkoutID   *ids.CheckoutID
	sourceKind   string
	buyerID      ids.BuyerID
	storeID      ids.StoreID
	voucherID    *ids.VoucherID
	paymentDueAt time.Time
}

func uniqueTargetsFromExpired(rows []store.ListExpiredPendingOrdersRow) []cancelTarget {
	out := make([]cancelTarget, 0, len(rows))
	seenCheckout := map[ids.CheckoutID]bool{}
	seenOrder := map[ids.OrderID]bool{}
	for _, r := range rows {
		if r.CheckoutID != nil {
			if seenCheckout[*r.CheckoutID] {
				continue
			}
			seenCheckout[*r.CheckoutID] = true
			cid := *r.CheckoutID
			out = append(out, cancelTarget{checkoutID: &cid})
			continue
		}
		if seenOrder[r.ID] {
			continue
		}
		seenOrder[r.ID] = true
		out = append(out, cancelTarget{orderID: r.ID})
	}
	return out
}

func uniqueTargetsFromStore(rows []store.ListPendingOrdersByStoreIDRow) []cancelTarget {
	out := make([]cancelTarget, 0, len(rows))
	seenCheckout := map[ids.CheckoutID]bool{}
	seenOrder := map[ids.OrderID]bool{}
	for _, r := range rows {
		if r.CheckoutID != nil {
			if seenCheckout[*r.CheckoutID] {
				continue
			}
			seenCheckout[*r.CheckoutID] = true
			cid := *r.CheckoutID
			out = append(out, cancelTarget{checkoutID: &cid})
			continue
		}
		if seenOrder[r.ID] {
			continue
		}
		seenOrder[r.ID] = true
		out = append(out, cancelTarget{orderID: r.ID})
	}
	return out
}

func (s *Service) loadCancelCandidates(ctx context.Context, target cancelTarget) ([]pendingCandidate, map[ids.OrderID][]catalog.StockItem, error) {
	var candidates []pendingCandidate
	if target.checkoutID != nil {
		rows, err := s.repo.ListPendingOrdersByCheckoutID(ctx, target.checkoutID)
		if err != nil {
			return nil, nil, err
		}
		candidates = make([]pendingCandidate, len(rows))
		for i, r := range rows {
			candidates[i] = pendingCandidate{
				id:           r.ID,
				orderNo:      r.OrderNo,
				checkoutID:   r.CheckoutID,
				sourceKind:   r.SourceKind,
				buyerID:      r.BuyerID,
				storeID:      r.StoreID,
				voucherID:    r.VoucherID,
				paymentDueAt: r.PaymentDueAt,
			}
		}
	} else {
		r, err := s.repo.GetPendingOrderByID(ctx, target.orderID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, nil
		}
		if err != nil {
			return nil, nil, err
		}
		candidates = []pendingCandidate{{
			id:           r.ID,
			orderNo:      r.OrderNo,
			checkoutID:   r.CheckoutID,
			sourceKind:   r.SourceKind,
			buyerID:      r.BuyerID,
			storeID:      r.StoreID,
			voucherID:    r.VoucherID,
			paymentDueAt: r.PaymentDueAt,
		}}
	}
	if len(candidates) == 0 {
		return nil, nil, nil
	}
	orderIDs := make([]ids.OrderID, len(candidates))
	for i, c := range candidates {
		orderIDs[i] = c.id
	}
	itemRows, err := s.repo.ListCatalogItemsByOrderIDs(ctx, orderIDs)
	if err != nil {
		return nil, nil, err
	}
	itemsByOrder := make(map[ids.OrderID][]catalog.StockItem, len(candidates))
	for _, ir := range itemRows {
		if ir.SkuID == nil {
			continue
		}
		itemsByOrder[ir.OrderID] = append(itemsByOrder[ir.OrderID], catalog.StockItem{
			SkuID:    *ir.SkuID,
			Quantity: ir.Quantity,
		})
	}
	return candidates, itemsByOrder, nil
}

type groupCancel struct {
	role             model.CancellationRole
	baseReason       model.CancellationReason
	triggeredStoreID ids.StoreID
	suspensionID     *uuid.UUID
	mustInclude      ids.OrderID
}

func systemGroupCancel(reason model.CancellationReason, triggeredStoreID ids.StoreID, suspensionID *uuid.UUID) groupCancel {
	return groupCancel{role: model.RoleSystem, baseReason: reason, triggeredStoreID: triggeredStoreID, suspensionID: suspensionID}
}

func (s *Service) CancelPendingByBuyer(ctx context.Context, checkoutID *ids.CheckoutID, orderID ids.OrderID) error {
	spec := groupCancel{role: model.RoleBuyer, baseReason: model.CancelReasonBuyerRequested, mustInclude: orderID}
	err := s.cancelPendingGroup(ctx, cancelTarget{checkoutID: checkoutID, orderID: orderID}, spec, s.d.Now().UTC())
	if errors.Is(err, errGroupStateChanged) {
		return nil
	}
	return err
}

func (s *Service) cancelPendingGroup(ctx context.Context, target cancelTarget, spec groupCancel, now time.Time) error {
	for attempt := range maxGroupCancelRetries {
		candidates, itemsByOrder, err := s.loadCancelCandidates(ctx, target)
		if err != nil || len(candidates) == 0 {
			return err
		}
		if !spec.mustInclude.IsZero() && !slices.ContainsFunc(candidates, func(c pendingCandidate) bool { return c.id == spec.mustInclude }) {
			return nil
		}
		orderIDs := make([]ids.OrderID, len(candidates))
		groupOrderNos := make([]string, len(candidates))
		for i, c := range candidates {
			orderIDs[i] = c.id
			groupOrderNos[i] = c.orderNo
		}
		slices.Sort(groupOrderNos)

		err = s.repo.InTx(ctx, func(ctx context.Context) error {
			for _, c := range candidates {
				if c.sourceKind == string(model.SourceCatalog) && c.checkoutID != nil && len(itemsByOrder[c.id]) > 0 {
					deductKey := model.StockDeductionKey(*c.checkoutID, c.storeID)
					restoreKey := "cancel:" + c.id.String()
					if err := s.d.Catalog.RestoreStock(ctx, restoreKey, deductKey, itemsByOrder[c.id]); err != nil {
						return err
					}
				}
			}
			for _, c := range candidates {
				if c.voucherID != nil {
					if _, err := s.d.Coupon.Release(ctx, c.orderNo); err != nil {
						return err
					}
				}
			}
			cancelled, err := s.repo.CancelPendingOrdersByIDs(ctx, store.CancelPendingOrdersByIDsParams{
				CancelledAt: &now,
				Ids:         ids.UUIDs(orderIDs),
			})
			if err != nil {
				return err
			}
			if len(cancelled) != len(candidates) {
				return errGroupStateChanged
			}
			for _, c := range candidates {
				reason := reasonForCandidate(c, spec.baseReason, spec.triggeredStoreID, now)
				reasonCode := string(reason)
				if err := s.repo.InsertCancellation(ctx, store.InsertCancellationParams{
					ID:         ids.New[ids.CancellationID](s.d.NewID),
					OrderID:    c.id,
					Role:       string(spec.role),
					ReasonCode: &reasonCode,
					Remark:     nil,
					CreatedAt:  now,
				}); err != nil {
					return err
				}
				if err := s.repo.PublishOrderCancelled(ctx, model.OrderCancelled{
					OrderID:     c.id,
					OrderNo:     c.orderNo,
					CheckoutID:  c.checkoutID,
					BuyerID:     c.buyerID,
					StoreID:     c.storeID,
					Role:        spec.role,
					ReasonCode:  reason,
					CancelledAt: now,

					GroupOrderNos:     groupOrderNos,
					SuspensionEventID: spec.suspensionID,
				}); err != nil {
					return err
				}
				args := ClosePaymentArgs{OrderNo: c.orderNo}
				opts := args.InsertOpts()
				if err := s.d.Jobs.Enqueue(ctx, args, &opts); err != nil {
					return err
				}
			}
			checkouts := map[ids.CheckoutID]bool{}
			for _, c := range candidates {
				if c.checkoutID != nil && !checkouts[*c.checkoutID] {
					checkouts[*c.checkoutID] = true
					if err := s.repo.PublishCheckoutPaid(ctx, *c.checkoutID, now); err != nil {
						return err
					}
				}
			}
			return nil
		})
		if err == nil {
			return nil
		}
		if !errors.Is(err, errGroupStateChanged) || attempt == maxGroupCancelRetries-1 {
			return err
		}
	}
	return nil
}

func reasonForCandidate(c pendingCandidate, baseReason model.CancellationReason, triggeredStoreID ids.StoreID, now time.Time) model.CancellationReason {
	switch baseReason {
	case model.CancelReasonStoreSuspended:
		if c.storeID == triggeredStoreID {
			return baseReason
		}
		return model.CancelReasonCheckoutGroupCancelled
	case model.CancelReasonPaymentTimeout:
		if !c.paymentDueAt.After(now) {
			return model.CancelReasonPaymentTimeout
		}
		return model.CancelReasonCheckoutGroupCancelled
	case model.CancelReasonCheckoutGroupCancelled, model.CancelReasonHandlingOverdue, model.CancelReasonSellerCancelled, model.CancelReasonBuyerRequested, model.CancelReasonStoreTerminated:
		return baseReason
	}
	return baseReason
}
