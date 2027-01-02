package aftersales

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/lifecycle"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

var (
	errStateChanged = errors.New("ordering/aftersales: state changed concurrently")
	errReplayed     = errors.New("ordering/aftersales: request already applied")
)

type Media interface {
	Confirm(ctx context.Context, uploader media.Uploader, token string, want media.Visibility) (media.ConfirmedAsset, error)
	MarkDeleted(ctx context.Context, assetIDs []ids.AssetID) error
	ReadSecure(ctx context.Context, assetID ids.AssetID) (io.ReadCloser, string, error)
}

type Stores interface {
	Store(ctx context.Context, storeID ids.StoreID) (seller.Store, error)
}

type Calendar interface {
	Load(ctx context.Context) (*bizcalendar.Calendar, error)
}

type RecipientNormalizer func(uitext.Locale, model.ShippingRecipient) (model.ShippingRecipient, error)

type Deps struct {
	DB        *db.DB
	Calendar  Calendar
	Events    *events.Bus
	Jobs      jobs.Enqueuer
	Media     Media
	Stores    Stores
	Normalize RecipientNormalizer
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
		panic("ordering/aftersales: missing DB")
	case d.Calendar == nil:
		panic("ordering/aftersales: missing Calendar")
	case d.Events == nil:
		panic("ordering/aftersales: missing Events")
	case d.Jobs == nil:
		panic("ordering/aftersales: missing Jobs")
	case d.Media == nil:
		panic("ordering/aftersales: missing Media")
	case d.Stores == nil:
		panic("ordering/aftersales: missing Stores")
	case d.Normalize == nil:
		panic("ordering/aftersales: missing Normalize")
	case d.NewID == nil:
		panic("ordering/aftersales: missing NewID")
	case d.Now == nil:
		panic("ordering/aftersales: missing Now")
	}
	required.Deps("aftersales.New", map[string]bool{"Logger": d.Logger == nil})
	return &Service{d: d}
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func (s *Service) now() time.Time { return s.d.Now().UTC() }

type order = store.LockOrderForFulfillmentByIDRow

type viewer func(buyerID ids.BuyerID, storeID ids.StoreID) bool

func buyerIs(id ids.BuyerID) viewer {
	return func(buyerID ids.BuyerID, _ ids.StoreID) bool { return !id.IsZero() && buyerID == id }
}

func storeIs(id ids.StoreID) viewer {
	return func(_ ids.BuyerID, storeID ids.StoreID) bool { return !id.IsZero() && storeID == id }
}

func (s *Service) afterSaleRef(ctx context.Context, id uuid.UUID, owns viewer) (store.GetAfterSaleOrderRow, error) {
	ref, err := s.q(ctx).GetAfterSaleOrder(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ref, afterSaleNotFound(ctx)
	}
	if err != nil {
		return ref, err
	}
	if !owns(ref.BuyerID, ref.StoreID) {
		return ref, afterSaleNotFound(ctx)
	}
	return ref, nil
}

func (s *Service) orderRef(ctx context.Context, orderNo string, owns viewer) (store.GetOrderForFulfillmentByOrderNoRow, error) {
	o, err := s.q(ctx).GetOrderForFulfillmentByOrderNo(ctx, orderNo)
	if errors.Is(err, pgx.ErrNoRows) {
		return o, orderNotFound(ctx)
	}
	if err != nil {
		return o, err
	}
	if !owns(o.BuyerID, o.StoreID) {
		return o, orderNotFound(ctx)
	}
	return o, nil
}

func (s *Service) lockOrder(ctx context.Context, id ids.OrderID) (order, error) {
	return s.q(ctx).LockOrderForFulfillmentByID(ctx, id)
}

func (s *Service) lockReturn(ctx context.Context, id ids.ReturnRequestID) (store.LockReturnRequestRow, error) {
	r, err := s.q(ctx).LockReturnRequest(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, afterSaleNotFound(ctx)
	}
	return r, err
}

func (s *Service) lockReport(ctx context.Context, id ids.NotReceivedReportID) (store.LockNotReceivedReportRow, error) {
	r, err := s.q(ctx).LockNotReceivedReport(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, afterSaleNotFound(ctx)
	}
	return r, err
}

type lockedCase struct {
	request *store.LockReturnRequestRow
	report  *store.LockNotReceivedReportRow
}

func (s *Service) lockCase(ctx context.Context, id ids.AfterSaleCaseID) (lockedCase, error) {
	r, err := s.q(ctx).LockReturnRequest(ctx, ids.From[ids.ReturnRequestID](id.UUID()))
	if err == nil {
		return lockedCase{request: &r}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return lockedCase{}, err
	}
	report, err := s.lockReport(ctx, ids.From[ids.NotReceivedReportID](id.UUID()))
	if err != nil {
		return lockedCase{}, err
	}
	return lockedCase{report: &report}, nil
}

func (s *Service) onReturn(ctx context.Context, id ids.ReturnRequestID, owns viewer, fn func(ctx context.Context, o order, r store.LockReturnRequestRow) error) error {
	ref, err := s.afterSaleRef(ctx, id.UUID(), owns)
	if err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		o, err := s.lockOrder(ctx, ref.OrderID)
		if err != nil {
			return err
		}
		r, err := s.lockReturn(ctx, id)
		if err != nil {
			return err
		}
		return fn(ctx, o, r)
	})
}

func (s *Service) onReport(ctx context.Context, id ids.NotReceivedReportID, owns viewer, fn func(ctx context.Context, o order, r store.LockNotReceivedReportRow) error) error {
	ref, err := s.afterSaleRef(ctx, id.UUID(), owns)
	if err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		o, err := s.lockOrder(ctx, ref.OrderID)
		if err != nil {
			return err
		}
		r, err := s.lockReport(ctx, id)
		if err != nil {
			return err
		}
		return fn(ctx, o, r)
	})
}

func (s *Service) facts(o order, afterSaleID uuid.UUID, now time.Time) model.AfterSaleFacts {
	return model.AfterSaleFacts{AfterSaleID: afterSaleID, OrderID: o.ID, OrderNo: o.OrderNo, BuyerID: o.BuyerID, StoreID: o.StoreID, Currency: o.Currency, At: now}
}

func (s *Service) openFacts(ctx context.Context, o order, afterSaleID uuid.UUID, now time.Time) (model.AfterSaleFacts, error) {
	facts := s.facts(o, afterSaleID, now)
	amount, err := s.refundable(ctx, o)
	facts.Amount = amount
	return facts, err
}

func publish[E any](ctx context.Context, s *Service, o order, e E) error {
	if err := events.Publish(ctx, s.d.Events, e); err != nil {
		return err
	}
	return model.PublishSellerOrdersChanged(ctx, s.d.Events, o.StoreID)
}

func changed(n int64, err error) error {
	if err != nil {
		return err
	}
	if n != 1 {
		return errStateChanged
	}
	return nil
}

func (s *Service) extendCompletion(ctx context.Context, o order, trigger model.CompletionTrigger, now time.Time) error {
	if o.CompletionDueAt == nil {
		return errStateChanged
	}
	due := model.CompletionDue(trigger, model.CompletionFacts{At: now, Current: *o.CompletionDueAt})
	return changed(s.q(ctx).SetCompletionDue(ctx, store.SetCompletionDueParams{ID: o.ID, CompletionDueAt: &due}))
}

func (s *Service) enqueueRefund(ctx context.Context, o order, amount int64, requestKey string) error {
	if amount <= 0 {
		return nil
	}
	args := lifecycle.SubmitRefundArgs{OrderNo: o.OrderNo, Amount: amount, RequestKey: requestKey}
	opts := args.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, args, &opts)
}

func (s *Service) transitEnd(ctx context.Context, o order, from time.Time) (time.Time, error) {
	days, err := s.q(ctx).MaxTransitDaysByOrderID(ctx, o.ID)
	if err != nil {
		return time.Time{}, err
	}
	cal, err := s.d.Calendar.Load(ctx)
	if err != nil {
		return time.Time{}, err
	}
	end, covered := model.TransitEnd(cal, from, int(days))
	if !covered {
		s.d.Logger.ErrorContext(ctx, "ordering.calendar_not_covering_after_sale", "order_no", o.OrderNo, "transit_days_max", days)
	}
	return end, nil
}

func statusInvalid() error {
	return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "after-sale status does not allow this operation").WithReason(apperr.ReasonAfterSaleStatusInvalid)
}

func notAllowed() error {
	return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the order does not accept this after-sale request").WithReason(apperr.ReasonAfterSaleNotAllowed)
}

func limitReached() error {
	return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "this order has used all of its after-sale requests").WithReason(apperr.ReasonAfterSaleLimitReached)
}

func alreadyOpen() error {
	return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the order already has an open after-sale request").WithReason(apperr.ReasonAfterSaleAlreadyOpen)
}

func orderNotFound(ctx context.Context) error {
	return apperr.ForUser(apperr.KindNotFound, text.OrderingOrderNotFound(uitext.LocaleFrom(ctx)))
}

func afterSaleNotFound(ctx context.Context) error {
	return model.Missing(model.ErrAfterSaleNotFound, apperr.ForUser(apperr.KindNotFound, text.OrderingAfterSaleNotFound(uitext.LocaleFrom(ctx))))
}
