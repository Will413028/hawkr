package fulfillment

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/lifecycle"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
)

const (
	sweepBatchSize = 100

	TransferResubmitGrace = 2 * time.Hour
	notFoundOrder         = "找不到這張訂單"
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

type Payments interface {
	ReleaseOrderSettlement(ctx context.Context, orderNo string) (payment.SettlementRelease, error)
	PaymentsByOrderNos(ctx context.Context, orderNos []string) ([]payment.OrderPayment, error)
}

type Calendar interface {
	Load(ctx context.Context) (*bizcalendar.Calendar, error)
}

type Deps struct {
	DB        *db.DB
	Calendar  Calendar
	Events    *events.Bus
	Jobs      jobs.Enqueuer
	Catalog   Catalog
	Coupon    Coupon
	Payments  Payments
	Workspace model.SellerWorkspace
	NewID     func() uuid.UUID
	Now       func() time.Time
	Logger    *slog.Logger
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
	case d.Workspace == nil:
		panic("ordering/fulfillment: missing Workspace")
	case d.NewID == nil:
		panic("ordering/fulfillment: missing NewID")
	case d.Now == nil:
		panic("ordering/fulfillment: missing Now")
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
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
	return apperr.FailedPrecondition("order status does not allow this operation").WithReason(apperr.ReasonOrderStatusInvalid)
}

type order struct {
	ID                 uuid.UUID
	OrderNo            string
	CheckoutID         *uuid.UUID
	SourceKind         string
	BuyerID            int64
	StoreID            int64
	Status             string
	Currency           string
	PayableAmount      int64
	VoucherID          *uuid.UUID
	HandlingDueAt      *time.Time
	ShippedAt          *time.Time
	ReceiptConfirmedAt *time.Time
	CompletionDueAt    *time.Time
}

type ShipInput struct {
	StoreID     int64
	OrderNo     string
	Carrier     model.Carrier
	CarrierName string
	TrackingNo  string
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
	carrierName := trimtext.Trim(in.CarrierName)
	tracking := trimtext.Trim(in.TrackingNo)
	if in.StoreID <= 0 || orderNo == "" {
		return ShipResult{}, apperr.NotFound(notFoundOrder)
	}
	if !in.Carrier.Valid() {
		return ShipResult{}, apperr.InvalidInputOn([]string{"carrier"}, "請選擇承運商")
	}
	var storedName *string
	if in.Carrier == model.CarrierOther {
		if n := utf8.RuneCountInString(carrierName); n < 1 || n > model.MaxShipOrderRequestCarrierNameRunes {
			return ShipResult{}, apperr.InvalidInputOn([]string{"carrier_name"}, "選擇「其他」時要填承運商名稱，最多 %d 字", model.MaxShipOrderRequestCarrierNameRunes)
		}
		storedName = &carrierName
	} else if carrierName != "" {
		return ShipResult{}, apperr.InvalidInputOn([]string{"carrier_name"}, "只有選擇「其他」時才能填承運商名稱")
	}
	if n := utf8.RuneCountInString(tracking); n < 1 || n > model.MaxShipOrderRequestTrackingNoRunes {
		return ShipResult{}, apperr.InvalidInputOn([]string{"tracking_no"}, "追蹤號碼必填，最多 %d 字", model.MaxShipOrderRequestTrackingNoRunes)
	}
	var out ShipResult
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		raw, err := q.LockOrderForFulfillmentByOrderNo(ctx, orderNo)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound(notFoundOrder)
		}
		if err != nil {
			return err
		}
		o := order(raw)
		if o.StoreID != in.StoreID {
			return apperr.NotFound(notFoundOrder)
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
			ID:          s.d.NewID(),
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
		if err := publish(ctx, s.d.Events, model.OrderShipped{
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
		}); err != nil {
			return err
		}
		return s.d.Workspace.SellerOrdersChanged(ctx, o.StoreID)
	})
	return out, err
}

func (s *Service) ConfirmReceipt(ctx context.Context, buyerID int64, orderNo string) (ConfirmReceiptResult, error) {
	orderNo = trimtext.Trim(orderNo)
	if buyerID <= 0 || orderNo == "" {
		return ConfirmReceiptResult{}, apperr.NotFound(notFoundOrder)
	}
	var out ConfirmReceiptResult
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		raw, err := q.LockOrderForFulfillmentByOrderNo(ctx, orderNo)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound(notFoundOrder)
		}
		if err != nil {
			return err
		}
		o := order(raw)
		if o.BuyerID != buyerID {
			return apperr.NotFound(notFoundOrder)
		}
		if model.Status(o.Status) != model.StatusShipped || o.CompletionDueAt == nil {
			return statusInvalid()
		}
		if o.ReceiptConfirmedAt != nil {
			out = ConfirmReceiptResult{OrderNo: o.OrderNo, Status: model.StatusShipped, ReceiptConfirmedAt: *o.ReceiptConfirmedAt, CompletionDueAt: *o.CompletionDueAt}
			return nil
		}
		now := s.d.Now().UTC()
		due := model.CompletionDueAfterReceipt(now)
		n, err := q.MarkReceiptConfirmed(ctx, store.MarkReceiptConfirmedParams{ID: o.ID, ReceiptConfirmedAt: &now, CompletionDueAt: &due})
		if err != nil {
			return err
		}
		if n != 1 {
			return statusInvalid()
		}
		out = ConfirmReceiptResult{OrderNo: o.OrderNo, Status: model.StatusShipped, ReceiptConfirmedAt: now, CompletionDueAt: due}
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
		return s.d.Workspace.SellerOrdersChanged(ctx, o.StoreID)
	})
	return out, err
}

func (s *Service) CancelOverdueUnshipped(ctx context.Context) error {
	now := s.d.Now().UTC()
	var errs []error
	var after uuid.UUID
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

func (s *Service) CancelOverdueOrder(ctx context.Context, id uuid.UUID) error {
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
	var stock []catalog.StockItem
	if model.SourceKind(o.SourceKind) == model.SourceCatalog && o.CheckoutID != nil {
		rows, err := s.q(ctx).ListCatalogItemsByOrderIDs(ctx, []uuid.UUID{o.ID})
		if err != nil {
			return err
		}
		for _, r := range rows {
			if r.SkuID == nil {
				continue
			}
			qty, err := model.QuantityToInt32(r.Quantity)
			if err != nil {
				return err
			}
			stock = append(stock, catalog.StockItem{SkuID: *r.SkuID, Quantity: qty})
		}
	}
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if len(stock) > 0 {
			deductKey := fmt.Sprintf("checkout:%s:store:%d", *o.CheckoutID, o.StoreID)
			if err := s.d.Catalog.RestoreStock(ctx, "cancel:"+o.ID.String(), deductKey, stock); err != nil {
				return err
			}
		}
		if o.VoucherID != nil {
			if _, err := s.d.Coupon.Release(ctx, o.OrderNo); err != nil {
				return err
			}
		}
		q := s.q(ctx)
		n, err := q.CancelOverdueOrder(ctx, store.CancelOverdueOrderParams{ID: o.ID, CancelledAt: &now, Now: &now})
		if err != nil {
			return err
		}
		if n != 1 {
			return errStateChanged
		}
		cancellationID := s.d.NewID()
		reason := string(model.CancelReasonHandlingOverdue)
		if err := q.InsertCancellation(ctx, store.InsertCancellationParams{
			ID:         cancellationID,
			OrderID:    o.ID,
			Role:       string(model.RoleSystem),
			ReasonCode: &reason,
			CreatedAt:  now,
		}); err != nil {
			return err
		}
		if err := publish(ctx, s.d.Events, model.OrderCancelled{
			OrderID:     o.ID,
			OrderNo:     o.OrderNo,
			CheckoutID:  o.CheckoutID,
			BuyerID:     o.BuyerID,
			StoreID:     o.StoreID,
			Role:        model.RoleSystem,
			ReasonCode:  model.CancelReasonHandlingOverdue,
			CancelledAt: now,

			GroupOrderNos: []string{o.OrderNo},
		}); err != nil {
			return err
		}
		if err := s.d.Workspace.SellerOrdersChanged(ctx, o.StoreID); err != nil {
			return err
		}
		if o.PayableAmount <= 0 {
			return nil
		}
		args := lifecycle.SubmitRefundArgs{
			OrderNo:    o.OrderNo,
			Amount:     o.PayableAmount,
			RequestKey: "cancel:" + cancellationID.String(),
		}
		opts := args.InsertOpts()
		return s.d.Jobs.Enqueue(ctx, args, &opts)
	})
	if errors.Is(err, errStateChanged) {
		return nil
	}
	return err
}

func (s *Service) CompleteDueOrders(ctx context.Context) error {
	now := s.d.Now().UTC()
	var errs []error
	var after uuid.UUID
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
	v, err := s.q(ctx).IsOrderFullyRefunded(ctx, store.IsOrderFullyRefundedParams{OrderID: o.ID, PayableAmount: o.PayableAmount})
	if err != nil {
		return false, err
	}
	return v != nil && *v, nil
}

func (s *Service) CompleteOrder(ctx context.Context, id uuid.UUID) error {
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
		return s.d.Workspace.SellerOrdersChanged(ctx, locked.StoreID)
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
	_, err := s.d.Payments.ReleaseOrderSettlement(ctx, orderNo)
	return err
}

func (s *Service) ResubmitUnreleasedTransfers(ctx context.Context) error {
	now := s.d.Now().UTC()
	until := now.Add(-TransferResubmitGrace)
	var errs []error
	var after uuid.UUID
	for {
		rows, err := s.q(ctx).ListTransferResubmitCandidates(ctx, store.ListTransferResubmitCandidatesParams{
			CompletedUntil: &until, AfterID: after, BatchSize: sweepBatchSize,
		})
		if err != nil {
			return errors.Join(append(errs, err)...)
		}
		if len(rows) > 0 {
			orderNos := make([]string, len(rows))
			for i, r := range rows {
				orderNos[i] = r.OrderNo
			}
			payments, err := s.d.Payments.PaymentsByOrderNos(ctx, orderNos)
			if err != nil {
				return errors.Join(append(errs, err)...)
			}
			for _, p := range payments {
				if p.Order.ReleasedAt != nil {
					continue
				}
				args := SubmitTransferArgs{OrderNo: p.Order.OrderNo}
				opts := args.InsertOpts()
				if err := s.d.Jobs.Enqueue(ctx, args, &opts); err != nil {
					errs = append(errs, fmt.Errorf("order %s: %w", p.Order.OrderNo, err))
				}
			}
		}
		if len(rows) < sweepBatchSize {
			return errors.Join(errs...)
		}
		after = rows[len(rows)-1].ID
	}
}

func (s *Service) WarnHandlingDue(ctx context.Context) error {
	now := s.d.Now().UTC()
	var cal *bizcalendar.Calendar
	var errs []error
	var after uuid.UUID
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
