//go:build integration

package seller_test

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (f *fixture) waitUntilBlocked(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for f.count(t, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'") == 0 {
		if time.Now().After(deadline) {
			t.Fatal("nothing waited for a lock")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (f *fixture) lockOpen(storeIDs ...uuid.UUID) error {
	return f.db.InTx(context.Background(), func(ctx context.Context) error { return f.module.LockOpen(ctx, storeIDs) })
}

func TestACloseWaitsForTheCheckoutHoldingTheStoreAndThenStopsOrders(t *testing.T) {
	t.Parallel()
	for _, source := range []string{"owner", "termination"} {
		t.Run(source, func(t *testing.T) {
			f := setup(t)
			ctx := context.Background()
			accountID, s := f.exposable(t)
			var enter func() error
			if source == "owner" {
				enter = func() error {
					_, err := f.module.CloseCurrent(ctx, accountID)
					return err
				}
			} else {
				m := f.terminate(t, s.StoreID, GroundNotice)
				enter = func() error { return sellerfixture.EnterTermination(ctx, f.db, f.module, m, f.now) }
			}
			held, release, checkout, closing := make(chan struct{}), make(chan struct{}), make(chan error, 1), make(chan error, 1)
			open := sync.OnceFunc(func() { close(release) })
			defer open()
			go func() {
				checkout <- f.db.InTx(ctx, func(ctx context.Context) error {
					if err := f.module.LockOpen(ctx, []uuid.UUID{s.StoreID}); err != nil {
						return err
					}
					close(held)
					<-release
					return nil
				})
			}()
			<-held
			go func() { closing <- enter() }()
			f.waitUntilBlocked(t)
			open()
			must(t, <-checkout)
			must(t, <-closing)
			if got := f.storeRow(t, s.StoreID); got.Status != Closing || got.Closure != nil || !f.isSeller(t, accountID) {
				t.Fatalf("store=%+v", got)
			}
			if err := f.lockOpen(s.StoreID); apperr.KindOf(err) != apperr.KindFailedPrecondition {
				t.Fatalf("a closing store still takes orders: %v", err)
			}
			current := f.storeRow(t, s.StoreID)
			if !current.Can(CapOrderFulfill) || !current.Can(CapOrderContract) || current.Can(CapProductManage) {
				t.Fatalf("capabilities of a closing store: %+v", CapabilitiesOf(current))
			}
		})
	}
}

func TestEveryTerminationKeepsItsOwnReasonUntilItIsRevoked(t *testing.T) {
	t.Parallel()
	for _, deleting := range []bool{false, true} {
		t.Run(map[bool]string{false: "terminations only", true: "with an account deletion"}[deleting], func(t *testing.T) {
			f := setup(t)
			ctx := context.Background()
			resumed := record[StoreResumed](f)
			closingEvents := record[StoreClosing](f)
			_, s := f.open(t)
			first := f.terminate(t, s.StoreID, GroundCeasedBusiness)
			second := f.terminate(t, s.StoreID, GroundBankruptcy)
			f.enterClosing(t, first)
			f.enterClosing(t, second)
			f.enterClosing(t, second)
			if deleting {
				must(t, f.db.InTx(ctx, func(ctx context.Context) error { return f.module.BeginDeletion(ctx, s.StoreID) }))
			}
			if got := closingEvents.all(); len(got) != 1 || got[0].Reason != ClosedByTermination {
				t.Fatalf("StoreClosing=%+v", got)
			}
			f.revoke(t, second)
			if got := f.storeRow(t, s.StoreID); got.Status != Closing || len(resumed.all()) != 0 {
				t.Fatalf("one termination is still there: %s resumed=%d", got.Status, len(resumed.all()))
			}
			f.revoke(t, first)
			want, events := Active, 1
			if deleting {
				want, events = Closing, 0
			}
			if got := f.storeRow(t, s.StoreID); got.Status != want || len(resumed.all()) != events {
				t.Fatalf("status=%s resumed=%d, want %s %d", got.Status, len(resumed.all()), want, events)
			}
		})
	}
}

func TestTheOwnerWithdrawsOnlyTheirOwnClosingReason(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	_, err := f.module.CloseCurrent(ctx, accountID)
	must(t, err)
	m := f.terminate(t, s.StoreID, GroundCeasedBusiness)
	f.enterClosing(t, m)
	got, err := f.module.CancelClosing(ctx, accountID)
	must(t, err)
	if got.Status != Closing {
		t.Fatalf("the termination reason is still there: %s", got.Status)
	}
	f.revoke(t, m)
	if got := f.storeRow(t, s.StoreID); got.Status != Active {
		t.Fatalf("status=%s", got.Status)
	}
}

func TestAKYCApplicationWaitsWhileTheStoreIsClosingAndIsReviewableAfterItResumes(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _, sub := f.submitted(t)
	_, err := f.module.CloseCurrent(ctx, accountID)
	must(t, err)
	review := ApproveKYCInput{ApplicationID: sub.ID, ExpectedVersion: sub.Version, AdminID: idfixture.Admin(9)}
	if _, err := f.module.ApproveKYC(ctx, review); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("關閉中不能審核：%v", err)
	}
	_, err = f.module.CancelClosing(ctx, accountID)
	must(t, err)
	if _, err := f.module.ApproveKYC(ctx, review); err != nil {
		t.Fatalf("恢復營業後可以審核：%v", err)
	}
}

func TestReopeningAClosedStoreNeedsEveryRecordedReasonUndone(t *testing.T) {
	t.Parallel()
	for _, extra := range []string{"none", "owner", "deletion"} {
		t.Run(extra, func(t *testing.T) {
			f := setup(t)
			ctx := context.Background()
			accountID, s := f.open(t)
			if extra == "owner" {
				_, err := f.module.CloseCurrent(ctx, accountID)
				must(t, err)
			}
			first := f.terminate(t, s.StoreID, GroundCeasedBusiness)
			second := f.terminate(t, s.StoreID, GroundBankruptcy)
			f.enterClosing(t, first)
			f.enterClosing(t, second)
			if extra == "deletion" {
				must(t, f.db.InTx(ctx, func(ctx context.Context) error { return f.module.BeginDeletion(ctx, s.StoreID) }))
			}
			must(t, sellerfixture.Finish(ctx, f.db, f.module, s.StoreID))
			if got := f.storeRow(t, s.StoreID); got.Status != Closed || got.Closure == nil || len(got.Closure.TerminationMeasureIDs) != 2 {
				t.Fatalf("closure=%+v", got.Closure)
			}
			f.revoke(t, first)
			if got := f.storeRow(t, s.StoreID); got.Status != Closed {
				t.Fatalf("one termination is still there: %s", got.Status)
			}
			f.revoke(t, second)
			want := Active
			if extra != "none" {
				want = Closed
			}
			if got := f.storeRow(t, s.StoreID); got.Status != want {
				t.Fatalf("status=%s, want %s", got.Status, want)
			}
		})
	}
}

func TestLockingStoresFollowsTheAccountLockOrder(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	lowAccount, highAccount := f.account(t), f.account(t)
	first, err := f.module.Apply(ctx, validApply(highAccount))
	must(t, err)
	second, err := f.module.Apply(ctx, validApply(lowAccount))
	must(t, err)
	if first.StoreID.Compare(second.StoreID) >= 0 {
		t.Fatalf("store order must be the reverse of account order: %s %s", first.StoreID, second.StoreID)
	}
	held, checkouts := make(chan struct{}), make(chan error, 2)
	started := false
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		q := store.New(f.db.Conn(ctx))
		if err := stint.LockAccounts(ctx, q, []ids.AccountID{lowAccount}); err != nil {
			return err
		}
		if !started {
			started = true
			for _, ids := range [][]uuid.UUID{{first.StoreID, second.StoreID}, {second.StoreID, first.StoreID}} {
				go func() { checkouts <- f.lockOpen(ids...) }()
			}
			close(held)
		}
		<-held
		f.waitUntilBlocked(t)
		return stint.LockAccounts(ctx, q, []ids.AccountID{highAccount})
	}))
	for range 2 {
		if err := <-checkouts; apperr.KindOf(err) != apperr.KindFailedPrecondition {
			t.Fatalf("err=%v", err)
		}
	}
}

func TestAClosedStoreStaysListedAfterTheAccountOpensANewOne(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	_, err := f.module.CloseCurrent(ctx, accountID)
	must(t, err)
	must(t, sellerfixture.Finish(ctx, f.db, f.module, s.StoreID))
	reopened, err := f.module.Apply(ctx, validApply(accountID))
	must(t, err)
	stores, err := f.module.AccountStores(ctx, accountID)
	must(t, err)
	if len(stores) != 2 || stores[0].StoreID != reopened.StoreID || stores[1].StoreID != s.StoreID || stores[1].Status != Closed {
		t.Fatalf("stores=%+v", stores)
	}
}

func TestATerminationOfAStoreAlreadyClosingAnnouncesTheNewReasonOnce(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	added := record[StoreClosingReasonAdded](f)
	_, err := f.module.CloseCurrent(ctx, accountID)
	must(t, err)
	m := f.terminate(t, s.StoreID, GroundCeasedBusiness)
	f.enterClosing(t, m)
	f.enterClosing(t, m)
	var kinds []ClosedBy
	for _, e := range added.all() {
		if e.StoreID != s.StoreID || e.AccountID != accountID {
			t.Fatalf("event=%+v", e)
		}
		kinds = append(kinds, e.Reason)
	}
	if !slices.Equal(kinds, []ClosedBy{ClosedByOwner, ClosedByTermination}) {
		t.Fatalf("kinds=%v", kinds)
	}
}

func TestTheLatestStoreOfAnAccountIsTheLastCreatedOneNotTheLargestID(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, smallerID := f.closedStore(t)
	f.now = f.now.Add(-48 * time.Hour)
	largerID, err := f.module.Apply(ctx, validApply(accountID))
	must(t, err)
	f.setContact(t, largerID.StoreID)
	_, err = sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	stores, err := f.module.AccountStores(ctx, accountID)
	must(t, err)
	if len(stores) != 2 || stores[0].StoreID != smallerID.StoreID || stores[1].StoreID != largerID.StoreID {
		t.Fatalf("帳號的店家依建立時間新到舊：%+v", stores)
	}
	latest, err := f.module.LatestStoreStanding(ctx, accountID)
	must(t, err)
	if latest.StoreID != smallerID.StoreID {
		t.Fatalf("最近的 stint 是 %s，got %s", smallerID.StoreID, latest.StoreID)
	}
}
