//go:build integration

package buyer_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	. "github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func TestInactiveBuyersAndDeletionRequestedEvent(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	active := profile(t, f, 71)
	leaving := profile(t, f, 72)
	inactive := func(id int64) int64 {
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
	b := profile(t, f, 81)
	pending := profile(t, f, 82)
	closed := profile(t, f, 83)
	must(t, f.module.BeginDeletion(ctx, pending.BuyerID))
	must(t, f.module.CloseForDeletion(ctx, closed.BuyerID))

	if err := f.module.LockActive(ctx, b.BuyerID); err == nil {
		t.Fatal("沒有 transaction 時要拒絕：鎖在語句結束就放掉")
	}
	must(t, f.database.InTx(ctx, func(ctx context.Context) error { return f.module.LockActive(ctx, b.BuyerID) }))
	for _, c := range []struct {
		id   int64
		kind apperr.Kind
	}{{pending.BuyerID, apperr.KindFailedPrecondition}, {closed.BuyerID, apperr.KindNotFound}, {999999, apperr.KindNotFound}} {
		err := f.database.InTx(ctx, func(ctx context.Context) error { return f.module.LockActive(ctx, c.id) })
		if apperr.KindOf(err) != c.kind {
			t.Fatalf("買家 %d：要 %v，得到 %v", c.id, c.kind, err)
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
	b := profile(t, f, 73)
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

func TestClosedBuyersAndLockNotClosed(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	active := profile(t, f, 91)
	pending := profile(t, f, 92)
	closed := profile(t, f, 93)
	must(t, f.module.BeginDeletion(ctx, pending.BuyerID))
	must(t, f.module.CloseForDeletion(ctx, closed.BuyerID))
	isClosed := func(id int64) int64 {
		return count(t, f, "SELECT count(*) FROM buyer.pub_closed_buyers() b WHERE b.buyer_id = $1", id)
	}
	if isClosed(active.BuyerID) != 0 || isClosed(pending.BuyerID) != 0 || isClosed(999999) != 0 {
		t.Fatal("營運中、刪除中與不存在的買家不該在 pub_closed_buyers")
	}
	if isClosed(closed.BuyerID) != 1 {
		t.Fatal("已關閉的買家要在 pub_closed_buyers")
	}
	if err := f.module.LockNotClosed(ctx, active.BuyerID); err == nil {
		t.Fatal("沒有 transaction 時要拒絕：鎖在語句結束就放掉")
	}
	for _, c := range []struct {
		id int64
		ok bool
	}{{active.BuyerID, true}, {pending.BuyerID, true}, {closed.BuyerID, false}, {999999, false}} {
		err := f.database.InTx(ctx, func(ctx context.Context) error { return f.module.LockNotClosed(ctx, c.id) })
		if c.ok {
			must(t, err)
		} else if apperr.KindOf(err) != apperr.KindNotFound {
			t.Fatalf("買家 %d：要 NotFound，得到 %v", c.id, err)
		}
	}
}

func TestLockNotClosedBlocksBeginDeletionUntilCommit(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b := profile(t, f, 94)
	for _, step := range []struct {
		name string
		run  func(context.Context, int64) error
	}{
		{"BeginDeletion", f.module.BeginDeletion},
		{"CloseForDeletion", f.module.CloseForDeletion},
	} {
		done := make(chan error, 1)
		err := f.database.InTx(ctx, func(txCtx context.Context) error {
			if err := f.module.LockNotClosed(txCtx, b.BuyerID); err != nil {
				return err
			}
			go func() { done <- step.run(ctx, b.BuyerID) }()
			if err := waitForBuyerLock(ctx, f); err != nil {
				return err
			}
			select {
			case err := <-done:
				t.Errorf("%s：守門鎖還在時不該完成：%v", step.name, err)
			default:
			}
			return nil
		})
		must(t, err)
		must(t, <-done)
	}
	err := f.database.InTx(ctx, func(ctx context.Context) error { return f.module.LockNotClosed(ctx, b.BuyerID) })
	if apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("關閉之後的寫入要被拒絕：%v", err)
	}
}

func TestLockExistingSkipsClosedBuyersAndBlocksClosingUntilCommit(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	open, closed := profile(t, f, 95), profile(t, f, 96)
	must(t, f.module.CloseForDeletion(ctx, closed.BuyerID))
	if _, err := f.module.LockExisting(ctx, []int64{open.BuyerID}); err == nil {
		t.Fatal("沒有 transaction 時要拒絕")
	}
	done := make(chan error, 1)
	must(t, f.database.InTx(ctx, func(txCtx context.Context) error {
		got, err := f.module.LockExisting(txCtx, []int64{open.BuyerID, closed.BuyerID, 999999})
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
	rows, err := f.database.Conn(ctx).Query(ctx, "EXPLAIN SELECT 1 FROM buyer.buyers o WHERE o.buyer_id = 1 AND NOT EXISTS (SELECT 1 FROM buyer.pub_closed_buyers() b WHERE b.buyer_id = o.buyer_id)")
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

func TestShareLockByAccountReportsClosedAndBlocksTransitions(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	active := profile(t, f, 91)
	pending := profile(t, f, 92)
	closed := profile(t, f, 93)
	must(t, f.module.BeginDeletion(ctx, pending.BuyerID))
	must(t, f.module.CloseForDeletion(ctx, closed.BuyerID))

	if _, err := f.module.ShareLockByAccount(ctx, active.AccountID); err == nil {
		t.Fatal("沒有 transaction 時要拒絕：鎖在語句結束就放掉")
	}
	for _, c := range []struct {
		account int64
		deleted bool
	}{{active.AccountID, false}, {pending.AccountID, false}, {closed.AccountID, true}} {
		var got bool
		err := f.database.InTx(ctx, func(ctx context.Context) error {
			var err error
			got, err = f.module.ShareLockByAccount(ctx, c.account)
			return err
		})
		if err != nil || got != c.deleted {
			t.Fatalf("帳號 %d：deleted=%v err=%v，預期 %v", c.account, got, err, c.deleted)
		}
	}
	err := f.database.InTx(ctx, func(ctx context.Context) error {
		_, err := f.module.ShareLockByAccount(ctx, 999999)
		return err
	})
	if apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("沒有買家的帳號要 NotFound：%v", err)
	}

	done := make(chan error, 1)
	err = f.database.InTx(ctx, func(txCtx context.Context) error {
		if _, err := f.module.ShareLockByAccount(txCtx, active.AccountID); err != nil {
			return err
		}
		go func() { done <- f.module.BeginDeletion(ctx, active.BuyerID) }()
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
}

func TestRequireChecksRefuseLikeTheLockingChecksWithoutTakingALock(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	states := map[string]func(int64){
		"active":   func(int64) {},
		"deleting": func(id int64) { must(t, f.module.BeginDeletion(ctx, id)) },
		"closed":   func(id int64) { must(t, f.module.CloseForDeletion(ctx, id)) },
	}
	ids := map[string]int64{"missing": 999999}
	account := int64(7100)
	for name, move := range states {
		account++
		ids[name] = profile(t, f, account).BuyerID
		move(ids[name])
	}
	pairs := map[string][2]func(context.Context, int64) error{
		"active":     {f.module.RequireActive, f.module.LockActive},
		"not closed": {f.module.RequireNotClosed, f.module.LockNotClosed},
	}
	for name, id := range ids {
		for check, pair := range pairs {
			var plain, locked error
			must(t, f.database.InTx(ctx, func(ctx context.Context) error {
				plain, locked = pair[0](ctx, id), pair[1](ctx, id)
				return nil
			}))
			if apperr.KindOf(plain) != apperr.KindOf(locked) || fmt.Sprint(plain) != fmt.Sprint(locked) {
				t.Fatalf("%s／%s：不上鎖 %v，上鎖 %v", name, check, plain, locked)
			}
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

func TestClosedByAccountAgreesWithTheLockingReadWithoutTakingALock(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	active := profile(t, f, 7201)
	closed := profile(t, f, 7202)
	must(t, f.module.CloseForDeletion(ctx, closed.BuyerID))
	for name, account := range map[string]int64{"active": 7201, "closed": 7202, "missing": 999999} {
		var plain, locked bool
		var plainErr, lockedErr error
		must(t, f.database.InTx(ctx, func(ctx context.Context) error {
			plain, plainErr = f.module.ClosedByAccount(ctx, account)
			locked, lockedErr = f.module.ShareLockByAccount(ctx, account)
			return nil
		}))
		if plain != locked || apperr.KindOf(plainErr) != apperr.KindOf(lockedErr) || fmt.Sprint(plainErr) != fmt.Sprint(lockedErr) {
			t.Fatalf("%s：不上鎖 %v %v，上鎖 %v %v", name, plain, plainErr, locked, lockedErr)
		}
	}
	must(t, f.database.InTx(ctx, func(txCtx context.Context) error {
		if _, err := f.module.ClosedByAccount(txCtx, 7201); err != nil {
			return err
		}
		other, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		_, err := f.database.Pool().Exec(other, "SELECT 1 FROM buyer.buyers WHERE buyer_id = $1 FOR UPDATE", active.BuyerID)
		return err
	}))
}
