package fulfillment

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const (
	sweepBatchSize = 100

	TransferResubmitGrace = 2 * time.Hour

	commandOverdueAfter = 24 * time.Hour
)

var errStateChanged = errors.New("ordering: order state changed concurrently")

type Catalog interface {
	RestoreStock(ctx context.Context, key, deductKey string, items []catalog.StockItem) error
	RecordSales(ctx context.Context, orderNo string, items []catalog.SalesItem) error
}

type Coupon interface {
	Redeem(ctx context.Context, orderNo string) (coupon.RedeemResult, error)
	Release(ctx context.Context, orderNo string) (coupon.ReleaseResult, error)
}

type PendingCanceller interface {
	CancelPendingByBuyer(ctx context.Context, checkoutID *ids.CheckoutID, orderID ids.OrderID) error
}

type Payments interface {
	RefundsByRequestKeys(ctx context.Context, requestKeys []string) ([]payment.PaymentRefund, error)
	RefundByID(ctx context.Context, refundID ids.RefundID) (payment.PaymentRefund, error)
	WaiveRefund(ctx context.Context, actor adminaudit.Actor, refundID ids.RefundID, reason string) error
	ReleaseOrderSettlement(ctx context.Context, orderNo string) (payment.SettlementRelease, error)
	PaymentsByOrderNos(ctx context.Context, orderNos []string) ([]payment.OrderPayment, error)
}

type Calendar interface {
	Load(ctx context.Context) (*bizcalendar.Calendar, error)
}

type Deps struct {
	DB       *db.DB
	Calendar Calendar
	Events   *events.Bus
	Jobs     jobs.Enqueuer
	Catalog  Catalog
	Coupon   Coupon
	Payments Payments
	Pending  PendingCanceller
	NewID    func() uuid.UUID
	Now      func() time.Time
	Logger   *slog.Logger

	SweepBatchSize int32
}

type Service struct {
	d Deps
}

func New(d Deps) *Service {
	switch {
	case d.DB == nil:
		panic("ordering/fulfillment: missing DB")
	case d.Jobs == nil:
		panic("ordering/fulfillment: missing Jobs")
	case d.Calendar == nil:
		panic("ordering/fulfillment: missing Calendar")
	case d.Catalog == nil:
		panic("ordering/fulfillment: missing Catalog")
	case d.Coupon == nil:
		panic("ordering/fulfillment: missing Coupon")
	case d.Payments == nil:
		panic("ordering/fulfillment: missing Payments")
	case d.Pending == nil:
		panic("ordering/fulfillment: missing Pending")
	case d.NewID == nil:
		panic("ordering/fulfillment: missing NewID")
	case d.Now == nil:
		panic("ordering/fulfillment: missing Now")
	}
	required.Deps("fulfillment.New", map[string]bool{"Logger": d.Logger == nil})
	if d.SweepBatchSize <= 0 {
		d.SweepBatchSize = sweepBatchSize
	}
	return &Service{d: d}
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func publish[E any](ctx context.Context, bus *events.Bus, e E) error {
	if bus == nil {
		return nil
	}
	return events.Publish(ctx, bus, e)
}

func statusInvalid() error {
	return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "order status does not allow this operation").WithReason(apperr.ReasonOrderStatusInvalid)
}

type order struct {
	ID                 ids.OrderID
	OrderNo            string
	CheckoutID         *ids.CheckoutID
	SourceKind         string
	BuyerID            ids.BuyerID
	StoreID            ids.StoreID
	Status             string
	Currency           string
	PayableAmount      int64
	VoucherID          *ids.VoucherID
	HandlingDueAt      *time.Time
	ShippedAt          *time.Time
	ReceiptConfirmedAt *time.Time
	CompletionDueAt    *time.Time
}

type ShipInput struct {
	StoreID     ids.StoreID
	OrderNo     string
	Carrier     model.Carrier
	CarrierName string
	TrackingNo  string
	Actor       *delegatedactor.Actor
}

type ShipResult struct {
	OrderNo         string
	Status          model.Status
	ShippedAt       time.Time
	CompletionDueAt time.Time
}

type ConfirmReceiptResult struct {
	OrderNo            string
	Status             model.Status
	ReceiptConfirmedAt time.Time
	CompletionDueAt    time.Time
}

func (s *Service) ShipOrder(ctx context.Context, in ShipInput) (ShipResult, error) {
	orderNo := trimtext.Trim(in.OrderNo)
	if in.StoreID.IsZero() || orderNo == "" {
		return ShipResult{}, orderNotFound(ctx)
	}
	details, err := model.NewCarrierDetails(uitext.LocaleFrom(ctx), in.Carrier, in.CarrierName, in.TrackingNo)
	if err != nil {
		return ShipResult{}, err
	}
	storedName, tracking := details.StoredName, details.TrackingNo
	var out ShipResult
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		raw, err := q.LockOrderForFulfillmentByOrderNo(ctx, orderNo)
		if errors.Is(err, pgx.ErrNoRows) {
			return orderNotFound(ctx)
		}
		if err != nil {
			return err
		}
		o := order(raw)
		if o.StoreID != in.StoreID {
			return orderNotFound(ctx)
		}
		if model.Status(o.Status) != model.StatusPaid {
			return statusInvalid()
		}
		now := s.d.Now().UTC()
		transitMax, err := q.MaxTransitDaysByOrderID(ctx, o.ID)
		if err != nil {
			return err
		}
		cal, err := s.d.Calendar.Load(ctx)
		if err != nil {
			return err
		}
		due, ok := model.CompletionDueAfterShipment(cal, now, int(transitMax))
		if !ok {
			s.d.Logger.ErrorContext(ctx, "ordering.calendar_not_covering_completion", "order_no", o.OrderNo, "transit_days_max", transitMax)
			return fmt.Errorf("ordering: calendar does not cover completion deadline for order %s", o.OrderNo)
		}
		if err := q.InsertShipment(ctx, store.InsertShipmentParams{
			ID:          ids.New[ids.ShipmentID](s.d.NewID),
			OrderID:     o.ID,
			CarrierCode: string(in.Carrier),
			CarrierName: storedName,
			TrackingNo:  tracking,
			ShippedAt:   now,
		}); err != nil {
			return err
		}
		n, err := q.MarkOrderShipped(ctx, store.MarkOrderShippedParams{ID: o.ID, ShippedAt: &now, CompletionDueAt: &due})
		if err != nil {
			return err
		}
		if n != 1 {
			return statusInvalid()
		}
		out = ShipResult{OrderNo: o.OrderNo, Status: model.StatusShipped, ShippedAt: now, CompletionDueAt: due}
		if err := delegatedactor.Publish(ctx, s.d.Events, model.OrderShipped{
			OrderID:         o.ID,
			OrderNo:         o.OrderNo,
			CheckoutID:      o.CheckoutID,
			BuyerID:         o.BuyerID,
			StoreID:         o.StoreID,
			Carrier:         in.Carrier,
			CarrierName:     storedName,
			TrackingNo:      tracking,
			ShippedAt:       now,
			CompletionDueAt: due,
			Actor:           in.Actor,
		}, in.Actor); err != nil {
			return err
		}
		return model.PublishSellerOrdersChanged(ctx, s.d.Events, o.StoreID)
	})
	return out, err
}

func (s *Service) ConfirmReceipt(ctx context.Context, buyerID ids.BuyerID, orderNo string) (ConfirmReceiptResult, error) {
	orderNo = trimtext.Trim(orderNo)
	if buyerID.IsZero() || orderNo == "" {
		return ConfirmReceiptResult{}, orderNotFound(ctx)
	}
	var out ConfirmReceiptResult
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		raw, err := q.LockOrderForFulfillmentByOrderNo(ctx, orderNo)
		if errors.Is(err, pgx.ErrNoRows) {
			return orderNotFound(ctx)
		}
		if err != nil {
			return err
		}
		o := order(raw)
		if o.BuyerID != buyerID {
			return orderNotFound(ctx)
		}
		if model.Status(o.Status) != model.StatusShipped || o.CompletionDueAt == nil {
			return statusInvalid()
		}
		if o.ReceiptConfirmedAt != nil {
			out = ConfirmReceiptResult{OrderNo: o.OrderNo, Status: model.StatusShipped, ReceiptConfirmedAt: *o.ReceiptConfirmedAt, CompletionDueAt: *o.CompletionDueAt}
			return nil
		}
		now := s.d.Now().UTC()
		due := model.CompletionDue(model.CompletionReceiptConfirmed, model.CompletionFacts{At: now})
		n, err := q.MarkReceiptConfirmed(ctx, store.MarkReceiptConfirmedParams{ID: o.ID, ReceiptConfirmedAt: &now, CompletionDueAt: &due})
		if err != nil {
			return err
		}
		if n != 1 {
			return statusInvalid()
		}
		out = ConfirmReceiptResult{OrderNo: o.OrderNo, Status: model.StatusShipped, ReceiptConfirmedAt: now, CompletionDueAt: due}
		if err := s.withdrawNotReceived(ctx, o, now); err != nil {
			return err
		}
		if err := publish(ctx, s.d.Events, model.OrderReceiptConfirmed{
			OrderID:         o.ID,
			OrderNo:         o.OrderNo,
			CheckoutID:      o.CheckoutID,
			BuyerID:         o.BuyerID,
			StoreID:         o.StoreID,
			ConfirmedAt:     now,
			CompletionDueAt: due,
		}); err != nil {
			return err
		}
		return model.PublishSellerOrdersChanged(ctx, s.d.Events, o.StoreID)
	})
	return out, err
}

func (s *Service) withdrawNotReceived(ctx context.Context, o order, now time.Time) error {
	q := s.q(ctx)
	id, err := q.GetOpenNotReceivedReportID(ctx, o.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	n, err := q.WithdrawNotReceivedReport(ctx, store.WithdrawNotReceivedReportParams{ID: id, At: &now})
	if err != nil {
		return err
	}
	if n != 1 {
		return errStateChanged
	}
	money, err := q.GetOrderRefundable(ctx, o.ID)
	if err != nil {
		return err
	}
	return publish(ctx, s.d.Events, model.AfterSaleWithdrawn{
		AfterSaleFacts: model.AfterSaleFacts{
			AfterSaleID: id.UUID(), OrderID: o.ID, OrderNo: o.OrderNo, BuyerID: o.BuyerID, StoreID: o.StoreID, Currency: o.Currency,
			Amount: money.Refundable, At: now, Auto: true,
		},
		Type: model.AfterSaleNotReceived,
	})
}

func (s *Service) CancelOverdueUnshipped(ctx context.Context) error {
	now := s.d.Now().UTC()
	var errs []error
	var after ids.OrderID
	for {
		ids, err := s.q(ctx).ListOverdueUnshippedOrderIDs(ctx, store.ListOverdueUnshippedOrderIDsParams{Now: &now, AfterID: after, BatchSize: sweepBatchSize})
		if err != nil {
			return errors.Join(append(errs, err)...)
		}
		for _, id := range ids {
			if err := s.CancelOverdueOrder(ctx, id); err != nil {
				errs = append(errs, fmt.Errorf("order %s: %w", id, err))
			}
		}
		if len(ids) < sweepBatchSize {
			return errors.Join(errs...)
		}
		after = ids[len(ids)-1]
	}
}

func (s *Service) CancelOverdueOrder(ctx context.Context, id ids.OrderID) error {
	now := s.d.Now().UTC()
	raw, err := s.q(ctx).GetOrderForFulfillmentByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	o := order(raw)
	if model.Status(o.Status) != model.StatusPaid || o.HandlingDueAt == nil || o.HandlingDueAt.After(now) {
		return nil
	}
	err = s.cancelPaid(ctx, o, paidCancel{role: model.RoleSystem, reason: model.CancelReasonHandlingOverdue, overdueAt: &now, at: now})
	if errors.Is(err, errStateChanged) {
		return nil
	}
	return err
}

func (s *Service) CompleteDueOrders(ctx context.Context) error {
	now := s.d.Now().UTC()
	var errs []error
	var after ids.OrderID
	for {
		ids, err := s.q(ctx).ListCompletionDueOrderIDs(ctx, store.ListCompletionDueOrderIDsParams{Now: &now, AfterID: after, BatchSize: sweepBatchSize})
		if err != nil {
			return errors.Join(append(errs, err)...)
		}
		for _, id := range ids {
			if err := s.CompleteOrder(ctx, id); err != nil {
				errs = append(errs, fmt.Errorf("order %s: %w", id, err))
			}
		}
		if len(ids) < sweepBatchSize {
			return errors.Join(errs...)
		}
		after = ids[len(ids)-1]
	}
}

func (s *Service) fullyRefunded(ctx context.Context, o order) (bool, error) {
	return s.q(ctx).IsOrderFullyRefunded(ctx, o.ID)
}

func (s *Service) CompleteOrder(ctx context.Context, id ids.OrderID) error {
	now := s.d.Now().UTC()
	raw, err := s.q(ctx).GetOrderForFulfillmentByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	o := order(raw)
	if !completable(o, now) {
		return nil
	}
	refunded, err := s.fullyRefunded(ctx, o)
	if err != nil {
		return err
	}
	var sales []catalog.SalesItem
	if !refunded {
		rows, err := s.q(ctx).ListSalesItemsByOrderID(ctx, o.ID)
		if err != nil {
			return err
		}
		for _, r := range rows {
			if r.ProductID == nil {
				continue
			}
			qty, err := model.QuantityToInt32(r.Quantity)
			if err != nil {
				return err
			}
			sales = append(sales, catalog.SalesItem{ProductID: *r.ProductID, Quantity: qty})
		}
	}
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if len(sales) > 0 {
			if err := s.d.Catalog.RecordSales(ctx, o.OrderNo, sales); err != nil {
				return err
			}
		}
		if o.VoucherID != nil {
			var err error
			if refunded {
				_, err = s.d.Coupon.Release(ctx, o.OrderNo)
			} else {
				_, err = s.d.Coupon.Redeem(ctx, o.OrderNo)
			}
			if err != nil {
				return err
			}
		}
		q := s.q(ctx)
		lockedRaw, err := q.LockOrderForFulfillmentByID(ctx, o.ID)
		if err != nil {
			return err
		}
		locked := order(lockedRaw)
		if !completable(locked, now) {
			return errStateChanged
		}
		open, err := q.HasOpenAfterSale(ctx, locked.ID)
		if err != nil {
			return err
		}
		if open != nil && *open {
			return errStateChanged
		}
		stillRefunded, err := s.fullyRefunded(ctx, locked)
		if err != nil {
			return err
		}
		if stillRefunded != refunded {
			return errStateChanged
		}
		n, err := q.MarkOrderCompleted(ctx, store.MarkOrderCompletedParams{ID: locked.ID, CompletedAt: &now})
		if err != nil {
			return err
		}
		if n != 1 {
			return errStateChanged
		}
		if !refunded && locked.PayableAmount > 0 {
			args := SubmitTransferArgs{OrderNo: locked.OrderNo}
			opts := args.InsertOpts()
			if err := s.d.Jobs.Enqueue(ctx, args, &opts); err != nil {
				return err
			}
		}
		if err := publish(ctx, s.d.Events, model.OrderCompleted{
			OrderID:       locked.ID,
			OrderNo:       locked.OrderNo,
			CheckoutID:    locked.CheckoutID,
			BuyerID:       locked.BuyerID,
			StoreID:       locked.StoreID,
			Currency:      locked.Currency,
			PayableAmount: locked.PayableAmount,
			CompletedAt:   now,
			FullyRefunded: refunded,
		}); err != nil {
			return err
		}
		return model.PublishSellerOrdersChanged(ctx, s.d.Events, locked.StoreID)
	})
	if errors.Is(err, errStateChanged) {
		return nil
	}
	return err
}

func completable(o order, now time.Time) bool {
	return model.Status(o.Status) == model.StatusShipped && o.CompletionDueAt != nil && !o.CompletionDueAt.After(now)
}

func (s *Service) SubmitTransfer(ctx context.Context, orderNo string) error {
	if _, err := s.d.Payments.ReleaseOrderSettlement(ctx, orderNo); err != nil {
		return err
	}
	return s.markTransfersAccepted(ctx, []string{orderNo})
}

func (s *Service) markTransfersAccepted(ctx context.Context, orderNos []string) error {
	if len(orderNos) == 0 {
		return nil
	}
	return s.q(ctx).MarkTransfersAccepted(ctx, store.MarkTransfersAcceptedParams{AcceptedAt: s.d.Now().UTC(), OrderNos: orderNos})
}

func (s *Service) ResubmitUnreleasedTransfers(ctx context.Context, before uuid.UUID) (*uuid.UUID, error) {
	next, err := s.resubmitTransfersPage(ctx, before)
	if next != nil {
		return next, err
	}
	return nil, errors.Join(err, s.reportUnacceptedTransfers(ctx))
}

func (s *Service) reportUnacceptedTransfers(ctx context.Context) error {
	row, err := s.q(ctx).UnacceptedTransfers(ctx, s.d.Now().UTC().Add(-commandOverdueAfter))
	if err != nil || row.Total == 0 {
		return err
	}
	s.d.Logger.ErrorContext(ctx, "ordering.transfer_command_overdue", "count", row.Total, "oldest_committed_at", row.Oldest)
	return nil
}

func (s *Service) resubmitTransfersPage(ctx context.Context, before uuid.UUID) (*uuid.UUID, error) {
	until := s.d.Now().UTC().Add(-TransferResubmitGrace)
	rows, err := s.q(ctx).ListTransferResubmitCandidates(ctx, store.ListTransferResubmitCandidatesParams{
		CompletedUntil: &until, BeforeID: ids.From[ids.OrderID](newestFirst(before)), BatchSize: s.d.SweepBatchSize,
	})
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	next := s.nextPage(len(rows), rows[len(rows)-1].ID.UUID())
	var notDue []ids.OrderID
	var orderNos []string
	for _, r := range rows {
		if r.FullyRefunded {
			notDue = append(notDue, r.ID)
		} else {
			orderNos = append(orderNos, r.OrderNo)
		}
	}
	var errs []error
	if err := s.markFullyRefundedTransfers(ctx, notDue); err != nil {
		errs = append(errs, err)
	}
	payments, err := s.paymentsForTransfer(ctx, orderNos)
	if err != nil {
		return next, errors.Join(append(errs, err)...)
	}
	var accepted []string
	for _, p := range payments {
		if p.Order.ReleasedAt != nil {
			accepted = append(accepted, p.Order.OrderNo)
			continue
		}
		args := SubmitTransferArgs{OrderNo: p.Order.OrderNo}
		opts := args.InsertOpts()
		if err := s.d.Jobs.Enqueue(ctx, args, &opts); err != nil {
			errs = append(errs, fmt.Errorf("order %s: %w", p.Order.OrderNo, err))
		}
	}
	if err := s.markTransfersAccepted(ctx, accepted); err != nil {
		errs = append(errs, err)
	}
	return next, errors.Join(errs...)
}

func (s *Service) paymentsForTransfer(ctx context.Context, orderNos []string) ([]payment.OrderPayment, error) {
	if len(orderNos) == 0 {
		return nil, nil
	}
	return s.d.Payments.PaymentsByOrderNos(ctx, orderNos)
}

func (s *Service) markFullyRefundedTransfers(ctx context.Context, orderIDs []ids.OrderID) error {
	if len(orderIDs) == 0 {
		return nil
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if _, err := s.q(ctx).LockOrdersForTransferMark(ctx, ids.UUIDs(orderIDs)); err != nil {
			return err
		}
		return s.q(ctx).MarkFullyRefundedTransfers(ctx, store.MarkFullyRefundedTransfersParams{AcceptedAt: s.d.Now().UTC(), OrderIds: ids.UUIDs(orderIDs)})
	})
}

func (s *Service) WarnHandlingDue(ctx context.Context) error {
	now := s.d.Now().UTC()
	var cal *bizcalendar.Calendar
	var errs []error
	var after ids.OrderID
	for {
		rows, err := s.q(ctx).ListHandlingWarningCandidates(ctx, store.ListHandlingWarningCandidatesParams{Now: &now, AfterID: after, BatchSize: sweepBatchSize})
		if err != nil {
			return errors.Join(append(errs, err)...)
		}
		for _, r := range rows {
			if cal == nil {
				if cal, err = s.d.Calendar.Load(ctx); err != nil {
					return errors.Join(append(errs, err)...)
				}
			}
			warnAt, ok := model.HandlingWarningAt(cal, *r.PaidAt, *r.HandlingDueAt)
			if !ok || warnAt.After(now) {
				continue
			}
			if err := s.warnHandlingDue(ctx, r, warnAt, now); err != nil {
				errs = append(errs, fmt.Errorf("order %s: %w", r.ID, err))
			}
		}
		if len(rows) < sweepBatchSize {
			return errors.Join(errs...)
		}
		after = rows[len(rows)-1].ID
	}
}

func (s *Service) warnHandlingDue(ctx context.Context, r store.ListHandlingWarningCandidatesRow, warnAt, now time.Time) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		n, err := s.q(ctx).MarkHandlingWarned(ctx, store.MarkHandlingWarnedParams{ID: r.ID, WarnedAt: &now})
		if err != nil {
			return err
		}
		if n != 1 {
			return nil
		}
		return publish(ctx, s.d.Events, model.OrderHandlingDueSoon{
			OrderID:       r.ID,
			OrderNo:       r.OrderNo,
			StoreID:       r.StoreID,
			HandlingDueAt: *r.HandlingDueAt,
			WarnAt:        warnAt,
		})
	})
}

func orderNotFound(ctx context.Context) error {
	return apperr.ForUser(apperr.KindNotFound, text.OrderingOrderNotFound(uitext.LocaleFrom(ctx)))
}
