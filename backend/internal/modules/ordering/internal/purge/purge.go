package purge

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

const (
	Retention = 180 * 24 * time.Hour

	batchSize = 100
)

var errKeep = errors.New("ordering/purge: order is not due")

type Payments interface {
	PaymentsByOrderNos(ctx context.Context, orderNos []string) ([]payment.OrderPayment, error)
	RefundClosureByOrderNos(ctx context.Context, orderNos []string) ([]payment.OrderRefundClosure, error)
	DisputesByOrderNos(ctx context.Context, orderNos []string) ([]payment.OrderDisputes, error)
}

type Refunds interface {
	OrderRefunds(ctx context.Context, orders []model.Order) (map[uuid.UUID][]model.OrderRefund, error)
}

type Evidence interface {
	ReleaseOrderEvidence(ctx context.Context, orderID uuid.UUID) error
}

type Buyers interface {
	AccountIDByBuyerID(ctx context.Context, buyerID int64) (int64, error)
}

type Stores interface {
	Store(ctx context.Context, storeID int64) (seller.Store, error)
}

type Deps struct {
	DB       *db.DB
	Events   *events.Bus
	Jobs     jobs.Enqueuer
	Payments Payments
	Refunds  Refunds
	Evidence Evidence
	Buyers   Buyers
	Stores   Stores
	Now      func() time.Time
	Logger   *slog.Logger

	BatchSize int32
}

type Service struct {
	d    Deps
	pres *preservation.Registry
}

func New(d Deps) *Service {
	switch {
	case d.DB == nil:
		panic("ordering/purge: missing DB")
	case d.Events == nil:
		panic("ordering/purge: missing Events")
	case d.Jobs == nil:
		panic("ordering/purge: missing Jobs")
	case d.Payments == nil:
		panic("ordering/purge: missing Payments")
	case d.Refunds == nil:
		panic("ordering/purge: missing Refunds")
	case d.Evidence == nil:
		panic("ordering/purge: missing Evidence")
	case d.Buyers == nil:
		panic("ordering/purge: missing Buyers")
	case d.Stores == nil:
		panic("ordering/purge: missing Stores")
	case d.Now == nil:
		panic("ordering/purge: missing Now")
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	if d.BatchSize <= 0 {
		d.BatchSize = batchSize
	}
	return &Service{d: d, pres: preservation.New(d.DB, d.Now)}
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func (s *Service) MarkBuyerDeleted(ctx context.Context, buyerID int64, at time.Time) error {
	_, err := s.q(ctx).MarkBuyerOrdersDeleted(ctx, store.MarkBuyerOrdersDeletedParams{BuyerID: buyerID, DeletedAt: at.UTC()})
	return err
}

func (s *Service) EnqueueErase(ctx context.Context, buyerID int64) error {
	args := PersonalDataArgs{BuyerID: buyerID}
	opts := args.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, args, &opts)
}

func (s *Service) held(ctx context.Context, o store.OrderingOrder) (bool, error) {
	held, err := s.pres.HeldParties(ctx, preservation.PartyAccounts{Buyer: s.d.Buyers.AccountIDByBuyerID, Store: s.storeAccount}, []int64{o.BuyerID}, []int64{o.StoreID}, s.d.Now().UTC())
	if err != nil {
		return false, fmt.Errorf("purge: read holds: %w", err)
	}
	return held.Buyers[o.BuyerID] || held.Stores[o.StoreID], nil
}

func (s *Service) storeAccount(ctx context.Context, storeID int64) (int64, error) {
	st, err := s.d.Stores.Store(ctx, storeID)
	return st.AccountID, err
}

func (s *Service) ClearedQuoteAcceptances(ctx context.Context, acceptanceIDs []uuid.UUID) ([]uuid.UUID, error) {
	cleared, err := s.q(ctx).ListClearedQuoteAcceptances(ctx, acceptanceIDs)
	if err != nil {
		return nil, fmt.Errorf("purge: list cleared quote acceptances: %w", err)
	}
	return cleared, nil
}

func (s *Service) PurgePage(ctx context.Context, buyerID int64, after uuid.UUID) (*uuid.UUID, error) {
	rows, err := s.q(ctx).ListPurgeCandidates(ctx, store.ListPurgeCandidatesParams{
		AfterID: after, BuyerID: buyerID, EndedUntil: s.d.Now().UTC().Add(-Retention), BatchSize: s.d.BatchSize,
	})
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	candidates := make([]store.OrderingOrder, len(rows))
	for i, r := range rows {
		candidates[i] = r.OrderingOrder
	}
	due, err := s.due(ctx, candidates)
	if err != nil {
		return nil, err
	}
	var errs []error
	for _, o := range due {
		if err := s.clear(ctx, o); err != nil {
			s.d.Logger.ErrorContext(ctx, "ordering.purge_failed", "order_no", o.OrderNo, "error", err)
			errs = append(errs, fmt.Errorf("order %s: %w", o.OrderNo, err))
		}
	}
	if len(rows) < int(s.d.BatchSize) {
		return nil, errors.Join(errs...)
	}
	return &rows[len(rows)-1].OrderingOrder.ID, errors.Join(errs...)
}

func (s *Service) clear(ctx context.Context, o store.OrderingOrder) error {
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if err := s.d.Evidence.ReleaseOrderEvidence(ctx, o.ID); err != nil {
			return err
		}
		q := s.q(ctx)
		if o.CheckoutID != nil {
			if _, err := q.LockCheckout(ctx, *o.CheckoutID); err != nil {
				return err
			}
		}
		locked, err := q.LockOrderForPurge(ctx, o.ID)
		if err != nil {
			return err
		}
		due, err := s.due(ctx, []store.OrderingOrder{locked.OrderingOrder})
		if err != nil {
			return err
		}
		if len(due) == 0 {
			return errKeep
		}
		held, err := s.held(ctx, locked.OrderingOrder)
		if err != nil {
			return err
		}
		if held {
			return errKeep
		}
		left, err := q.ListOrderAfterSaleAssets(ctx, o.ID)
		if err != nil {
			return err
		}
		if len(left) > 0 {
			return errKeep
		}
		now := s.d.Now().UTC()
		cleared, err := q.ClearOrderPersonalData(ctx, store.ClearOrderPersonalDataParams{ID: o.ID, ClearedAt: now})
		if err != nil {
			return err
		}
		if cleared == 0 {
			return errKeep
		}
		if err := q.ClearReturnRequestPersonalData(ctx, o.ID); err != nil {
			return err
		}
		if err := q.ClearNotReceivedPersonalData(ctx, o.ID); err != nil {
			return err
		}
		if o.CheckoutID != nil {
			if err := q.ClearCheckoutRequestHash(ctx, *o.CheckoutID); err != nil {
				return err
			}
		}
		return events.Publish(ctx, s.d.Events, model.OrderPersonalDataCleared{
			OrderID: o.ID, OrderNo: o.OrderNo, QuoteAcceptanceID: o.QuoteAcceptanceID, OccurredAt: now,
		})
	})
	if errors.Is(err, errKeep) {
		return nil
	}
	return err
}
