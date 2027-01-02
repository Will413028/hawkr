package lifecycle

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type sweepRepo struct {
	repo
	expired []store.ListExpiredPendingOrdersRow
	held    []store.ListPendingOrdersByStoreIDRow
	due     []store.ListExpiredPendingOrdersParams
	byStore []store.ListPendingOrdersByStoreIDParams
	loaded  []ids.OrderID
	fail    map[ids.OrderID]error
	onLoad  func()
}

func (r *sweepRepo) ListExpiredPendingOrders(_ context.Context, arg store.ListExpiredPendingOrdersParams) ([]store.ListExpiredPendingOrdersRow, error) {
	r.due = append(r.due, arg)
	if len(r.due) == 1 {
		return r.expired, nil
	}
	return nil, nil
}

func (r *sweepRepo) ListPendingOrdersByStoreID(_ context.Context, arg store.ListPendingOrdersByStoreIDParams) ([]store.ListPendingOrdersByStoreIDRow, error) {
	r.byStore = append(r.byStore, arg)
	if len(r.byStore) == 1 {
		return r.held, nil
	}
	return nil, nil
}

func (r *sweepRepo) GetPendingOrderByID(_ context.Context, id ids.OrderID) (store.GetPendingOrderByIDRow, error) {
	r.loaded = append(r.loaded, id)
	if r.onLoad != nil {
		r.onLoad()
	}
	if err := r.fail[id]; err != nil {
		return store.GetPendingOrderByIDRow{}, err
	}
	return store.GetPendingOrderByIDRow{}, pgx.ErrNoRows
}

func fullBatch() ([]store.ListExpiredPendingOrdersRow, []store.ListPendingOrdersByStoreIDRow, []ids.OrderID) {
	due := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var expired []store.ListExpiredPendingOrdersRow
	var held []store.ListPendingOrdersByStoreIDRow
	var orderIDs []ids.OrderID
	for i := range cancelBatchSize {
		id := ids.New[ids.OrderID](uuid.NewV7)
		orderIDs = append(orderIDs, id)
		expired = append(expired, store.ListExpiredPendingOrdersRow{ID: id, PaymentDueAt: due.Add(time.Duration(i) * time.Second)})
		held = append(held, store.ListPendingOrdersByStoreIDRow{ID: id})
	}
	return expired, held, orderIDs
}

func sweepService(r *sweepRepo) *Service {
	return &Service{d: Deps{Now: time.Now, Logger: slog.New(slog.DiscardHandler)}, repo: r}
}

func TestPendingCancelSweepsContinuePastAFailingOrder(t *testing.T) {
	expired, held, orderIDs := fullBatch()
	broken := errors.New("broken order")
	for name, run := range map[string]func(*Service, context.Context) error{
		"payment timeout": (*Service).CancelExpiredPayments,
		"store suspended": func(s *Service, ctx context.Context) error {
			return s.CancelStorePendingOrders(ctx, idfixture.Store(7), uuid.NewV7())
		},
	} {
		r := &sweepRepo{expired: expired, held: held, fail: map[ids.OrderID]error{orderIDs[0]: broken}}
		err := run(sweepService(r), t.Context())
		if !errors.Is(err, broken) {
			t.Fatalf("%s: err = %v, want the failure of the first order", name, err)
		}
		if !slices.Equal(r.loaded, orderIDs) {
			t.Fatalf("%s: handled %d orders, want all %d once", name, len(r.loaded), len(orderIDs))
		}
		last := orderIDs[len(orderIDs)-1]
		switch {
		case len(r.due) == 2:
			if r.due[1].AfterID != last.UUID() || !r.due[1].AfterPaymentDueAt.Equal(expired[len(expired)-1].PaymentDueAt) {
				t.Fatalf("%s: second page starts at %v %v", name, r.due[1].AfterPaymentDueAt, r.due[1].AfterID)
			}
		case len(r.byStore) == 2:
			if r.byStore[1].AfterID != last {
				t.Fatalf("%s: second page starts at %v", name, r.byStore[1].AfterID)
			}
		default:
			t.Fatalf("%s: pages = %d/%d, want a second page", name, len(r.due), len(r.byStore))
		}
	}
}

func TestPendingCancelSweepsStopWhenTheContextIsCancelled(t *testing.T) {
	expired, held, _ := fullBatch()
	for name, run := range map[string]func(*Service, context.Context) error{
		"payment timeout": (*Service).CancelExpiredPayments,
		"store suspended": func(s *Service, ctx context.Context) error {
			return s.CancelStorePendingOrders(ctx, idfixture.Store(7), uuid.NewV7())
		},
	} {
		ctx, cancel := context.WithCancel(t.Context())
		r := &sweepRepo{expired: expired, held: held, onLoad: cancel}
		if err := run(sweepService(r), ctx); !errors.Is(err, context.Canceled) {
			t.Fatalf("%s: err = %v, want context.Canceled", name, err)
		}
		if len(r.loaded) != 1 {
			t.Fatalf("%s: handled %d orders after cancellation, want 1", name, len(r.loaded))
		}
	}
}
