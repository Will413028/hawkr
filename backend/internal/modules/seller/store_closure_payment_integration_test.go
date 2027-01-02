//go:build integration

package seller_test

import (
	"context"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/block"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (f *fixture) paymentSeesClosed(t *testing.T, storeID ids.StoreID) bool {
	t.Helper()
	return sellerfixture.PaymentSeesClosed(t, f.db, storeID)
}

func (f *fixture) paymentClosedAtMatches(t *testing.T, storeID ids.StoreID) bool {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM payment.closed_stores c JOIN seller.stores s ON s.store_id = c.store_id AND s.current_closed_at = c.closed_at WHERE c.store_id = $1", storeID) == 1
}

func (f *fixture) failPaymentStoreState(t *testing.T, operation string) {
	t.Helper()
	sellerfixture.FailPaymentStoreState(t, f.db, operation)
}

func (f *fixture) ownerClose(ctx context.Context, accountID ids.AccountID, storeID ids.StoreID) error {
	if _, err := f.module.CloseCurrent(ctx, accountID); err != nil {
		return err
	}
	return f.db.InTx(ctx, func(ctx context.Context) error {
		_, err := f.module.CloseIfClosing(ctx, storeID)
		return err
	})
}

func (f *fixture) closeForDeletion(ctx context.Context, accountID ids.AccountID, storeID ids.StoreID) error {
	return f.db.InTx(ctx, func(ctx context.Context) error {
		if _, err := f.identity.LockAccount(ctx, accountID); err != nil {
			return err
		}
		if err := f.module.BeginDeletion(ctx, storeID); err != nil {
			return err
		}
		return f.module.CloseForDeletion(ctx, storeID)
	})
}

func TestEveryCloseRecordsTheClosureInPayment(t *testing.T) {
	t.Parallel()
	for name, closeStore := range map[string]func(t *testing.T, f *fixture) ids.StoreID{
		"owner": func(t *testing.T, f *fixture) ids.StoreID {
			accountID, s := f.open(t)
			must(t, f.ownerClose(context.Background(), accountID, s.StoreID))
			return s.StoreID
		},
		"termination": func(t *testing.T, f *fixture) ids.StoreID {
			_, s, _ := f.terminated(t, GroundCeasedBusiness)
			return s.StoreID
		},
		"account deletion": func(t *testing.T, f *fixture) ids.StoreID {
			accountID, s := f.open(t)
			must(t, f.closeForDeletion(context.Background(), accountID, s.StoreID))
			return s.StoreID
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			storeID := closeStore(t, f)
			if f.storeRow(t, storeID).Status != Closed || !f.paymentClosedAtMatches(t, storeID) {
				t.Fatalf("payment 沒有記下關店與同一個關店時間")
			}
		})
	}
}

func TestReopeningClearsTheClosureInPayment(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, s, m := f.terminated(t, GroundCeasedBusiness)
	if !f.paymentSeesClosed(t, s.StoreID) {
		t.Fatal("終止後 payment 沒有關店紀錄")
	}
	f.revoke(t, m)
	if f.storeRow(t, s.StoreID).Status != Active || f.paymentSeesClosed(t, s.StoreID) {
		t.Fatal("恢復營業後 payment 還把店家當成關閉")
	}
}

func TestACloseRollsBackWhenPaymentCannotRecordIt(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	closed := record[StoreClosed](f)
	accountID, s := f.open(t)
	f.failPaymentStoreState(t, "INSERT")
	if err := f.ownerClose(ctx, accountID, s.StoreID); err == nil {
		t.Fatal("payment 寫不進去時關店要失敗")
	}
	if got := f.storeRow(t, s.StoreID); got.Status != Closing || got.Closure != nil || !f.isSeller(t, accountID) || len(closed.all()) != 0 {
		t.Fatalf("整個關店要回滾：%+v closed=%+v", got, closed.all())
	}
}

func TestAnErasableBuyerQueuesTheClearingOfThatBuyersBlocks(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.resetJobs(t)
	must(t, f.db.InTx(context.Background(), func(ctx context.Context) error {
		return f.module.OnBuyerErasable(ctx, buyer.BuyerErasable{BuyerID: idfixture.Buyer(31), AccountID: idfixture.Account(99)})
	}))
	if len(f.jobs.args) != 1 || f.jobs.args[0] != (block.ClearArgs{BuyerID: idfixture.Buyer(31)}) || f.riverJobs(t) != 0 {
		t.Fatalf("jobs=%+v river=%d", f.jobs.args, f.riverJobs(t))
	}
}
