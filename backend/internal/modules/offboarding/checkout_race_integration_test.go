//go:build integration

package offboarding

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestAnOrderPlacedWhileTheAccountIsBeingDeletedIsNeverOrphaned(t *testing.T) {
	t.Parallel()
	for _, side := range []string{"buyer order", "store order"} {
		t.Run(side, func(t *testing.T) {
			f := setup(t)
			ctx := context.Background()
			id, buyerID := f.account(t)
			store := f.store(t, id)

			held, release, checkout := make(chan struct{}), make(chan struct{}), make(chan error, 1)
			open := sync.OnceFunc(func() { close(release) })
			defer open()
			go func() {
				checkout <- f.db.InTx(ctx, func(ctx context.Context) error {
					if side == "buyer order" {
						if err := f.buyer.LockActive(ctx, buyerID); err != nil {
							return err
						}
					} else if err := f.seller.LockOpen(ctx, []ids.StoreID{store.StoreID}); apperr.KindOf(err) != apperr.KindFailedPrecondition && err != nil {
						return err
					}
					close(held)
					<-release
					return nil
				})
			}()
			<-held

			var state State
			deletion := make(chan error, 1)
			go func() {
				var err error
				state, err = f.module.Request(ctx, RequestInput{AccountID: id, Requester: AccountOwner})
				deletion <- err
			}()
			deadline := time.Now().Add(10 * time.Second)
			for {
				var waiting int
				if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'").Scan(&waiting); err != nil {
					t.Fatal(err)
				}
				if waiting > 0 {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("the deletion never waited for the checkout")
				}
				time.Sleep(10 * time.Millisecond)
			}

			f.orders.mu.Lock()
			f.orders.open, f.orders.storeOpen = side == "buyer order", side == "store order"
			f.orders.mu.Unlock()
			open()
			if err := <-checkout; err != nil {
				t.Fatal(err)
			}
			if err := <-deletion; err != nil || state != PendingOrders {
				t.Fatalf("state=%s err=%v", state, err)
			}
			if got := f.storeStatus(t, store.StoreID); got != seller.Closing {
				t.Fatalf("store=%s", got)
			}
		})
	}
}
