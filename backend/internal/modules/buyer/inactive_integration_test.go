//go:build integration

package buyer_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestInactiveBuyersAndDeletionRequestedEvent(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	active := profile(t, f, idfixture.Account(71))
	leaving := profile(t, f, idfixture.Account(72))
	inactive := func(id ids.BuyerID) int64 {
		return count(t, f, "SELECT count(*) FROM buyer.pub_inactive_buyers() b WHERE b.buyer_id = $1", id)
	}
	var requested []BuyerDeletionRequested
	events.Subscribe(f.bus, func(_ context.Context, e BuyerDeletionRequested) error {
		requested = append(requested, e)
		return nil
	})
	if inactive(active.BuyerID) != 0 || inactive(leaving.BuyerID) != 0 {
		t.Fatal("營運中的買家不該在 pub_inactive_buyers")
	}

	must(t, f.module.BeginDeletion(ctx, leaving.BuyerID))
	if len(requested) != 1 || requested[0].BuyerID != leaving.BuyerID || requested[0].AccountID != leaving.AccountID ||
		!requested[0].OccurredAt.Equal(f.now) || requested[0].EventID.String() == "" {
		t.Fatalf("進入刪除中要在同一個 transaction 發一次 BuyerDeletionRequested：%+v", requested)
	}
	if inactive(leaving.BuyerID) != 1 || inactive(active.BuyerID) != 0 {
		t.Fatal("刪除中的買家要在 pub_inactive_buyers，其他買家不受影響")
	}

	must(t, f.module.BeginDeletion(ctx, leaving.BuyerID))
	must(t, f.module.CloseForDeletion(ctx, leaving.BuyerID))
	if len(requested) != 1 {
		t.Fatalf("重送與關閉不再發布 BuyerDeletionRequested：%d 次", len(requested))
	}
	if inactive(leaving.BuyerID) != 1 {
		t.Fatal("已關閉的買家要在 pub_inactive_buyers")
	}
}

func TestLockActiveSerializesWithBeginDeletion(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b := profile(t, f, idfixture.Account(81))
	pending := profile(t, f, idfixture.Account(82))
	closed := profile(t, f, idfixture.Account(83))
	must(t, f.module.BeginDeletion(ctx, pending.BuyerID))
	must(t, f.module.CloseForDeletion(ctx, closed.BuyerID))

	if err := f.module.LockActive(ctx, b.BuyerID); err == nil {
		t.Fatal("沒有 transaction 時要拒絕：鎖在語句結束就放掉")
	}
	must(t, f.database.InTx(ctx, func(ctx context.Context) error { return f.module.LockActive(ctx, b.BuyerID) }))
	for _, c := range []struct {
		id   uuid.UUID
		kind apperr.Kind
	}{{pending.BuyerID.UUID(), apperr.KindFailedPrecondition}, {closed.BuyerID.UUID(), apperr.KindNotFound}, {idfixture.Buyer(999999).UUID(), apperr.KindNotFound}} {
		err := f.database.InTx(ctx, func(ctx context.Context) error { return f.module.LockActive(ctx, ids.From[ids.BuyerID](c.id)) })
		if apperr.KindOf(err) != c.kind {
			t.Fatalf("買家 %s：要 %v，得到 %v", c.id, c.kind, err)
		}
	}

	done := make(chan error, 1)
	err := f.database.InTx(ctx, func(txCtx context.Context) error {
		if err := f.module.LockActive(txCtx, b.BuyerID); err != nil {
			return err
		}
		go func() { done <- f.module.BeginDeletion(ctx, b.BuyerID) }()
		if err := waitForBuyerLock(ctx, f); err != nil {
			return err
		}
		select {
		case err := <-done:
			t.Errorf("共享鎖還在時 BeginDeletion 不該完成：%v", err)
		default:
		}
		return nil
	})
	must(t, err)
	must(t, <-done)
	if err := f.database.InTx(ctx, func(ctx context.Context) error { return f.module.LockActive(ctx, b.BuyerID) }); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("刪帳申請之後的寫入要被拒絕：%v", err)
	}
}

func TestOwnerGuardDoesNotBlockBusinessWritesOnTheSameBuyer(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	b := profile(t, f, idfixture.Account(73))
	name := "Concurrent"
	err := f.database.InTx(ctx, func(txCtx context.Context) error {
		if err := f.module.LockActive(txCtx, b.BuyerID); err != nil {
			return err
		}
		writeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		_, err := f.module.UpdateProfile(writeCtx, UpdateProfileInput{BuyerID: b.BuyerID, ExpectedVersion: b.Version, DisplayName: &name})
		return err
	})
	must(t, err)
}

func TestClosedBuyersAndRequireNotClosed(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	active := profile(t, f, idfixture.Account(91))
	pending := profile(t, f, idfixture.Account(92))
	closed := profile(t, f, idfixture.Account(93))
	must(t, f.module.BeginDeletion(ctx, pending.BuyerID))
	must(t, f.module.CloseForDeletion(ctx, closed.BuyerID))
	isClosed := func(id uuid.UUID) int64 {
		return count(t, f, "SELECT count(*) FROM buyer.pub_closed_buyers() b WHERE b.buyer_id = $1", id)
	}
	if isClosed(active.BuyerID.UUID()) != 0 || isClosed(pending.BuyerID.UUID()) != 0 || isClosed(idfixture.Buyer(999999).UUID()) != 0 {
		t.Fatal("營運中、刪除中與不存在的買家不該在 pub_closed_buyers")
	}
	if isClosed(closed.BuyerID.UUID()) != 1 {
		t.Fatal("已關閉的買家要在 pub_closed_buyers")
	}
	for _, c := range []struct {
		id uuid.UUID
		ok bool
	}{{active.BuyerID.UUID(), true}, {pending.BuyerID.UUID(), true}, {closed.BuyerID.UUID(), false}, {idfixture.Buyer(999999).UUID(), false}} {
		err := f.module.RequireNotClosed(ctx, ids.From[ids.BuyerID](c.id))
		if c.ok {
			must(t, err)
		} else if apperr.KindOf(err) != apperr.KindNotFound {
			t.Fatalf("買家 %s：要 NotFound，得到 %v", c.id, err)
		}
	}
}

func TestLockExistingSkipsClosedBuyersAndBlocksClosingUntilCommit(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	open, closed := profile(t, f, idfixture.Account(95)), profile(t, f, idfixture.Account(96))
	must(t, f.module.CloseForDeletion(ctx, closed.BuyerID))
	if _, err := f.module.LockExisting(ctx, []ids.BuyerID{open.BuyerID}); err == nil {
		t.Fatal("沒有 transaction 時要拒絕")
	}
	done := make(chan error, 1)
	must(t, f.database.InTx(ctx, func(txCtx context.Context) error {
		got, err := f.module.LockExisting(txCtx, []ids.BuyerID{open.BuyerID, closed.BuyerID, idfixture.Buyer(999999)})
		if err != nil {
			return err
		}
		if len(got) != 1 || got[0] != open.BuyerID {
			t.Errorf("只回還沒關閉的買家：%v", got)
		}
		go func() { done <- f.module.CloseForDeletion(ctx, open.BuyerID) }()
		if err := waitForBuyerLock(ctx, f); err != nil {
			return err
		}
		select {
		case err := <-done:
			t.Errorf("鎖還在時不該關閉完成：%v", err)
		default:
		}
		return nil
	}))
	must(t, <-done)
}

func TestPubClosedBuyersIsInlined(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	rows, err := f.database.Conn(ctx).Query(ctx, "EXPLAIN SELECT 1 FROM buyer.buyers o WHERE o.buyer_id = '00000000-0000-7000-800b-000000000001' AND NOT EXISTS (SELECT 1 FROM buyer.pub_closed_buyers() b WHERE b.buyer_id = o.buyer_id)")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, line)
	}
	if got := strings.Join(plan, "\n"); strings.Contains(got, "Function Scan") || strings.Contains(got, "pub_closed_buyers") {
		t.Fatalf("pub_closed_buyers 沒有被內聯：\n%s", got)
	}
}

func TestRequireChecksTakeNoLockAndRequireActiveRefusesLikeLockActive(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	states := map[string]func(ids.BuyerID){
		"active":   func(ids.BuyerID) {},
		"deleting": func(id ids.BuyerID) { must(t, f.module.BeginDeletion(ctx, id)) },
		"closed":   func(id ids.BuyerID) { must(t, f.module.CloseForDeletion(ctx, id)) },
	}
	ids := map[string]ids.BuyerID{"missing": idfixture.Buyer(999999)}
	account := idfixture.Account(7100)
	for name, move := range states {
		account = idfixture.OffsetAccount(account, 1)
		ids[name] = profile(t, f, account).BuyerID
		move(ids[name])
	}
	for name, id := range ids {
		var plain, locked error
		must(t, f.database.InTx(ctx, func(ctx context.Context) error {
			plain, locked = f.module.RequireActive(ctx, id), f.module.LockActive(ctx, id)
			return nil
		}))
		if apperr.KindOf(plain) != apperr.KindOf(locked) || fmt.Sprint(plain) != fmt.Sprint(locked) {
			t.Fatalf("%s：不上鎖 %v，上鎖 %v", name, plain, locked)
		}
	}

	must(t, f.database.InTx(ctx, func(txCtx context.Context) error {
		if err := f.module.RequireActive(txCtx, ids["active"]); err != nil {
			return err
		}
		if err := f.module.RequireNotClosed(txCtx, ids["active"]); err != nil {
			return err
		}
		other, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		_, err := f.database.Pool().Exec(other, "SELECT 1 FROM buyer.buyers WHERE buyer_id = $1 FOR UPDATE", ids["active"])
		return err
	}))
}

func TestClosedByAccountReportsClosedWithoutTakingALock(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	active := profile(t, f, idfixture.Account(7201))
	closed := profile(t, f, idfixture.Account(7202))
	must(t, f.module.CloseForDeletion(ctx, closed.BuyerID))
	for number, want := range map[int64]bool{7201: false, 7202: true} {
		got, err := f.module.ClosedByAccount(ctx, idfixture.Account(number))
		if err != nil || got != want {
			t.Fatalf("帳號 %d：closed=%v err=%v，預期 %v", number, got, err, want)
		}
	}
	if _, err := f.module.ClosedByAccount(ctx, idfixture.Account(999999)); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("沒有買家的帳號要 NotFound：%v", err)
	}
	must(t, f.database.InTx(ctx, func(txCtx context.Context) error {
		if _, err := f.module.ClosedByAccount(txCtx, idfixture.Account(7201)); err != nil {
			return err
		}
		other, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		_, err := f.database.Pool().Exec(other, "SELECT 1 FROM buyer.buyers WHERE buyer_id = $1 FOR UPDATE", active.BuyerID)
		return err
	}))
}
