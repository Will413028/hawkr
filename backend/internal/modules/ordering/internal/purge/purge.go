package purge

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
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
	OrderRefunds(ctx context.Context, orders []model.Order) (map[ids.OrderID][]model.OrderRefund, error)
}

type Evidence interface {
	ReleaseOrderEvidence(ctx context.Context, orderID ids.OrderID) error
}

type Deps struct {
	DB       *db.DB
	Events   *events.Bus
	Jobs     jobs.Enqueuer
	Payments Payments
	Refunds  Refunds
	Evidence Evidence
	Parties  retention.PartyAccounts
	Now      func() time.Time
	Logger   *slog.Logger

	BatchSize    int32
	Preservation *preservation.Module
}

type Service struct {
	d    Deps
	gate retention.Gate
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
	case d.Parties.Buyers == nil || d.Parties.Stores == nil:
		panic("ordering/purge: missing Parties")
	case d.Now == nil:
		panic("ordering/purge: missing Now")
	}
	required.Deps("purge.New", map[string]bool{"Logger": d.Logger == nil})
	if d.BatchSize <= 0 {
		d.BatchSize = batchSize
	}
	return &Service{d: d, gate: retention.NewGate(d.Preservation, d.Parties)}
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func (s *Service) MarkBuyerDeleted(ctx context.Context, buyerID ids.BuyerID, at time.Time) error {
	if _, err := s.q(ctx).MarkBuyerOrdersDeleted(ctx, store.MarkBuyerOrdersDeletedParams{BuyerID: buyerID, DeletedAt: at.UTC()}); err != nil {
		return err
	}
	return s.enqueue(ctx, VisibilityArgs{BuyerID: buyerID})
}

func (s *Service) EnqueueErase(ctx context.Context, buyerID ids.BuyerID) error {
	return s.enqueue(ctx, PersonalDataArgs{BuyerID: buyerID})
}

func (s *Service) enqueue(ctx context.Context, args interface {
	river.JobArgs
	river.JobArgsWithInsertOpts
},
) error {
	opts := args.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, args, &opts)
}

var personalDataHolds = retention.Policy[store.OrderingOrder]{
	Job:    KindPurgePersonalData,
	Buyers: func(o store.OrderingOrder) []ids.BuyerID { return retention.Self(o.BuyerID) },
	Stores: func(o store.OrderingOrder) []ids.StoreID { return retention.Self(o.StoreID) },
}

func (s *Service) ClearedQuoteAcceptances(ctx context.Context, acceptanceIDs []ids.QuoteAcceptanceID) ([]ids.QuoteAcceptanceID, error) {
	cleared, err := s.q(ctx).ListClearedQuoteAcceptances(ctx, ids.UUIDs(acceptanceIDs))
	if err != nil {
		return nil, fmt.Errorf("purge: list cleared quote acceptances: %w", err)
	}
	return ids.FromSlice[ids.QuoteAcceptanceID](cleared), nil
}

func (s *Service) PurgePage(ctx context.Context, buyerID ids.BuyerID, after uuid.UUID) (*uuid.UUID, error) {
	rows, err := s.q(ctx).ListPurgeCandidates(ctx, store.ListPurgeCandidatesParams{
		AfterID: ids.From[ids.OrderID](after), BuyerID: db.NullID(buyerID.UUID()), EndedUntil: s.d.Now().UTC().Add(-Retention), BatchSize: s.d.BatchSize,
	})
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	candidates := make([]store.OrderingOrder, len(rows))
	for i, r := range rows {
		candidates[i] = r.OrderingOrder
	}
	var errs []error
	due, err := s.due(ctx, candidates)
	if err != nil {
		return nil, err
	}
	for _, o := range due {
		if err := s.clear(ctx, o); err != nil {
			s.d.Logger.WarnContext(ctx, "ordering.purge_failed", "order_no", o.OrderNo, "error", err)
			errs = append(errs, fmt.Errorf("order %s: %w", o.OrderNo, err))
		}
	}
	if len(rows) < int(s.d.BatchSize) {
		return nil, errors.Join(errs...)
	}
	next := rows[len(rows)-1].OrderingOrder.ID.UUID()
	return &next, errors.Join(errs...)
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
		releasable, err := personalDataHolds.Releasable(ctx, s.gate, locked.OrderingOrder)
		if err != nil {
			return fmt.Errorf("purge: read holds: %w", err)
		}
		if !releasable {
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
