//go:build integration

package identity_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	. "github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

func (f *fixture) suspendedAt(t *testing.T, id int64) bool {
	t.Helper()
	return f.count(t, `SELECT count(*) FROM identity.accounts WHERE id = $1 AND suspended_at IS NOT NULL`, id) == 1
}

func (f *fixture) suspensionRows(t *testing.T, id int64) (all, unreleased int) {
	t.Helper()
	return f.count(t, `SELECT count(*) FROM identity.account_suspensions WHERE account_id = $1`, id),
		f.count(t, `SELECT count(*) FROM identity.account_suspensions WHERE account_id = $1 AND released_at IS NULL`, id)
}

func TestSuspendWritesTheRecordAndTheStateTogether(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id := f.account(t, "user_1")

	rec, created, err := f.m.SuspendAccount(ctx, SuspendInput{AccountID: id, Category: policy.Spam, Reason: "  洗版  ", SourceRef: " case-7 "})
	if err != nil || !created {
		t.Fatalf("SuspendAccount = %+v, %v, %v", rec, created, err)
	}
	if rec.AccountID != id || rec.Kind != SuspensionPermanent || rec.Category != policy.Spam || rec.Reason != "洗版" || rec.SourceRef != "case-7" ||
		rec.ReleasedAt != nil || rec.ReleaseReason != "" || !rec.SuspendedAt.Equal(f.now) {
		t.Fatalf("紀錄 = %+v", rec)
	}
	if !f.suspendedAt(t, id) {
		t.Fatal("suspended_at 沒有設定")
	}
	cur, ok, err := f.m.CurrentSuspension(ctx, id)
	if err != nil || !ok || cur.ID != rec.ID {
		t.Fatalf("CurrentSuspension = %+v, %v, %v", cur, ok, err)
	}
	acc, err := f.m.Account(ctx, id)
	if err != nil || !acc.Suspended {
		t.Fatalf("Account = %+v, %v", acc, err)
	}
}

func TestRepeatedSuspendKeepsTheFirstRecord(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id := f.account(t, "user_1")
	first, created, err := f.m.SuspendAccount(ctx, SuspendInput{AccountID: id, Category: policy.Fraud, Reason: "第一次", SourceRef: "case-1"})
	if err != nil || !created {
		t.Fatalf("第一次 = %+v, %v, %v", first, created, err)
	}
	second, created, err := f.m.SuspendAccount(ctx, SuspendInput{AccountID: id, Category: policy.Hate, Reason: "第二次", SourceRef: " case-1 "})
	if err != nil || created {
		t.Fatalf("第二次 = %+v, %v, %v", second, created, err)
	}
	if second.ID != first.ID || second.Category != policy.Fraud || second.Reason != "第一次" {
		t.Fatalf("重複停權改了紀錄：%+v", second)
	}
	if all, open := f.suspensionRows(t, id); all != 1 || open != 1 {
		t.Fatalf("紀錄 %d 筆、未解除 %d 筆，預期 1 與 1", all, open)
	}
	if kinds := f.jobKinds(t); len(kinds) != 0 {
		t.Fatalf("停權排了 job：%v", kinds)
	}
	if len(f.suspended) != 1 {
		t.Fatalf("AccountSuspended 事件 %d 個，預期 1", len(f.suspended))
	}
}

func TestUnsuspendClearsTheStateAndKeepsTheRecord(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id := f.account(t, "user_1")
	suspended, _, err := f.m.SuspendAccount(ctx, SuspendInput{AccountID: id, Category: policy.Harassment, SourceRef: "case-1"})
	if err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(time.Hour)
	rec, released, err := f.m.UnsuspendAccount(ctx, id, " case-1 ", " 申覆成立 ")
	if err != nil || !released {
		t.Fatalf("UnsuspendAccount = %+v, %v, %v", rec, released, err)
	}
	if rec.ID != suspended.ID || rec.ReleasedAt == nil || !rec.ReleasedAt.Equal(f.now) || rec.ReleaseReason != "申覆成立" {
		t.Fatalf("解除的紀錄 = %+v", rec)
	}
	if f.suspendedAt(t, id) {
		t.Fatal("解除後 suspended_at 還在")
	}
	if _, ok, err := f.m.CurrentSuspension(ctx, id); err != nil || ok {
		t.Fatalf("解除後 CurrentSuspension = %v, %v", ok, err)
	}
	if _, err := f.authenticate(t, "user_1"); err != nil {
		t.Fatalf("解除後帳號不能使用：%v", err)
	}
	if all, open := f.suspensionRows(t, id); all != 1 || open != 0 {
		t.Fatalf("紀錄 %d 筆、未解除 %d 筆，預期 1 與 0", all, open)
	}
	if _, released, err := f.m.UnsuspendAccount(ctx, id, "case-1", "再解除"); err != nil || released {
		t.Fatalf("沒有停權時解除 = %v, %v", released, err)
	}
	if len(f.lifted) != 1 || f.lifted[0].AccountID != id || f.lifted[0].SuspensionID != suspended.ID || f.lifted[0].Category != policy.Harassment || !f.lifted[0].ReleasedAt.Equal(f.now) {
		t.Fatalf("AccountUnsuspended = %+v", f.lifted)
	}
	again, created, err := f.m.SuspendAccount(ctx, SuspendInput{AccountID: id, Category: policy.Spam, SourceRef: "case-1"})
	if err != nil || !created || again.ID == suspended.ID {
		t.Fatalf("再停權 = %+v, %v, %v", again, created, err)
	}
	if all, open := f.suspensionRows(t, id); all != 2 || open != 1 {
		t.Fatalf("紀錄 %d 筆、未解除 %d 筆，預期 2 與 1", all, open)
	}
}

func TestSuspendInputIsValidated(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id := f.account(t, "user_1")
	for name, in := range map[string]SuspendInput{
		"沒有類別":     {AccountID: id, SourceRef: "case-1"},
		"不是政策分類":   {AccountID: id, Category: "BAN_USER", SourceRef: "case-1"},
		"說明太長":     {AccountID: id, Category: policy.Other, SourceRef: "case-1", Reason: strings.Repeat("理", 1001)},
		"沒有來源參照":   {AccountID: id, Category: policy.Other},
		"來源參照全是空白": {AccountID: id, Category: policy.Other, SourceRef: "  "},
		"來源參照太長":   {AccountID: id, Category: policy.Other, SourceRef: strings.Repeat("x", 201)},
	} {
		_, _, err := f.m.SuspendAccount(ctx, in)
		if apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：err = %v，預期 invalid input", name, err)
		}
	}
	if f.suspendedAt(t, id) {
		t.Fatal("無效的輸入也停權了")
	}
	if _, _, err := f.m.UnsuspendAccount(ctx, id, "case-1", " ACCOUNT_DELETED "); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("ACCOUNT_DELETED 只有帳號刪除能寫：%v", err)
	}
	_, _, err := f.m.UnsuspendAccount(ctx, id, "case-1", "  ")
	wantKind(t, err, apperr.KindInvalidInput)
	_, _, err = f.m.UnsuspendAccount(ctx, id, "  ", "r")
	wantKind(t, err, apperr.KindInvalidInput)
	_, _, err = f.m.SuspendAccount(ctx, SuspendInput{AccountID: 999, Category: policy.Other, SourceRef: "case-1"})
	wantKind(t, err, apperr.KindNotFound)
	_, _, err = f.m.UnsuspendAccount(ctx, 999, "case-1", "r")
	wantKind(t, err, apperr.KindNotFound)
}

func TestFailedRecordWriteLeavesTheAccountNotSuspended(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id := f.account(t, "user_1")
	if _, err := f.db.Pool().Exec(ctx, `ALTER TABLE identity.account_suspensions ADD CONSTRAINT never_recorded CHECK (false) NOT VALID`); err != nil {
		t.Fatal(err)
	}
	_, _, err := f.m.SuspendAccount(ctx, SuspendInput{AccountID: id, Category: policy.Spam, SourceRef: "case-1"})
	if err == nil {
		t.Fatal("紀錄寫入失敗時停權應該失敗")
	}
	if f.suspendedAt(t, id) {
		t.Fatal("紀錄寫入失敗，suspended_at 卻改了")
	}
}

func TestFailureAfterTheRecordRollsTheRecordBack(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id := f.account(t, "user_1")
	if _, err := f.db.Pool().Exec(ctx, `ALTER TABLE identity.accounts ADD CONSTRAINT never_suspended CHECK (suspended_at IS NULL) NOT VALID`); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.m.SuspendAccount(ctx, SuspendInput{AccountID: id, Category: policy.Spam, SourceRef: "case-1"}); err == nil {
		t.Fatal("寫 suspended_at 失敗時停權應該失敗")
	}
	if all, _ := f.suspensionRows(t, id); all != 0 {
		t.Fatalf("停權失敗後留下 %d 筆紀錄", all)
	}
	if f.suspendedAt(t, id) {
		t.Fatal("停權失敗後 suspended_at 已設定")
	}
}

func TestDeletingASuspendedAccountReleasesItsRecord(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id := f.account(t, "user_1")
	for _, ref := range []string{"case-1", "case-2"} {
		if _, _, err := f.m.SuspendAccount(ctx, SuspendInput{AccountID: id, Category: policy.Spam, SourceRef: ref}); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.m.DeleteAccount(ctx, id); err != nil {
		t.Fatal(err)
	}
	if all, open := f.suspensionRows(t, id); all != 2 || open != 0 {
		t.Fatalf("紀錄 %d 筆、未解除 %d 筆，預期 2 與 0", all, open)
	}
	if n := f.count(t, `SELECT count(*) FROM identity.account_suspensions WHERE account_id = $1 AND release_reason = $2`, id, ReleaseReasonAccountDeleted); n != 2 {
		t.Fatalf("刪帳解除的紀錄 %d 筆", n)
	}
	_, _, err := f.m.SuspendAccount(ctx, SuspendInput{AccountID: id, Category: policy.Spam, SourceRef: "case-1"})
	wantKind(t, err, apperr.KindNotFound)
	if kinds := f.jobKinds(t); !slices.Equal(kinds, []string{"identity.release_erasure"}) {
		t.Fatalf("job = %v", kinds)
	}
}

func TestSuspensionTableRejectsInconsistentRows(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id := f.account(t, "user_1")
	for name, q := range map[string]string{
		"沒有來源參照":   `INSERT INTO identity.account_suspensions (account_id, reason_category, suspended_at) VALUES ($1, 'OTHER', now())`,
		"不是永久":     `INSERT INTO identity.account_suspensions (source_ref, account_id, kind, reason_category, suspended_at) VALUES ('x', $1, 'TEMPORARY', 'OTHER', now())`,
		"不是政策分類":   `INSERT INTO identity.account_suspensions (source_ref, account_id, reason_category, suspended_at) VALUES ('x', $1, 'BAN_USER', now())`,
		"解除時間沒有原因": `INSERT INTO identity.account_suspensions (source_ref, account_id, reason_category, suspended_at, released_at) VALUES ('x', $1, 'OTHER', now(), now())`,
		"原因沒有解除時間": `INSERT INTO identity.account_suspensions (source_ref, account_id, reason_category, suspended_at, release_reason) VALUES ('x', $1, 'OTHER', now(), 'r')`,
		"解除早於停權":   `INSERT INTO identity.account_suspensions (source_ref, account_id, reason_category, suspended_at, released_at, release_reason) VALUES ('x', $1, 'OTHER', now(), now() - interval '1 hour', 'r')`,
		"說明頭尾有空白":  `INSERT INTO identity.account_suspensions (source_ref, account_id, reason_category, reason_text, suspended_at) VALUES ('x', $1, 'OTHER', ' x', now())`,
	} {
		if _, err := f.db.Pool().Exec(ctx, q, id); err == nil {
			t.Errorf("%s：資料庫沒有擋下", name)
		}
	}
	const valid = `INSERT INTO identity.account_suspensions (source_ref, account_id, reason_category, suspended_at) VALUES ($2, $1, 'OTHER', now())`
	for _, ref := range []string{"x", "y"} {
		if _, err := f.db.Pool().Exec(ctx, valid, id, ref); err != nil {
			t.Fatalf("不同來源各一筆未解除要能寫入：%v", err)
		}
	}
	if _, err := f.db.Pool().Exec(ctx, valid, id, "x"); err == nil {
		t.Error("同一來源兩筆未解除：資料庫沒有擋下")
	}
}

func TestUnsuspendReportsNotReleasedWhenTheRerunFindsItAlreadyReleased(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id := f.account(t, "user_1")
	if _, _, err := f.m.SuspendAccount(ctx, SuspendInput{AccountID: id, Category: policy.Harassment, SourceRef: "case-1"}); err != nil {
		t.Fatal(err)
	}
	testdb.BetweenAttempts(t, f.db, "identity.accounts", "40001", func() {
		if _, released, err := f.m.UnsuspendAccount(ctx, id, "case-1", "別人解除"); err != nil || !released {
			t.Errorf("concurrent unsuspend = %v, %v", released, err)
		}
	})

	rec, released, err := f.m.UnsuspendAccount(ctx, id, "case-1", "解除")

	if err != nil || released || rec.AccountID != 0 {
		t.Fatalf("UnsuspendAccount = %+v, %v, %v; want not released", rec, released, err)
	}
}

func (f *fixture) suspend(t *testing.T, id int64, ref string, category policy.Category) AccountSuspension {
	t.Helper()
	rec, created, err := f.m.SuspendAccount(context.Background(), SuspendInput{AccountID: id, Category: category, SourceRef: ref})
	if err != nil || !created {
		t.Fatalf("SuspendAccount(%s) = %+v, %v, %v", ref, rec, created, err)
	}
	return rec
}

func (f *fixture) lift(t *testing.T, id int64, ref string) {
	t.Helper()
	if _, released, err := f.m.UnsuspendAccount(context.Background(), id, ref, "申覆成立"); err != nil || !released {
		t.Fatalf("UnsuspendAccount(%s) = %v, %v", ref, released, err)
	}
}

func TestEachSourceSuspendsUntilEveryOneIsLifted(t *testing.T) {
	t.Parallel()
	for name, order := range map[string][2]string{"先解除第一個": {"case-1", "case-2"}, "先解除第二個": {"case-2", "case-1"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			ctx := context.Background()
			id := f.account(t, "user_1")
			began := f.now
			recs := map[string]AccountSuspension{"case-1": f.suspend(t, id, "case-1", policy.Fraud)}
			f.now = f.now.Add(time.Hour)
			recs["case-2"] = f.suspend(t, id, "case-2", policy.Hate)
			if len(f.suspended) != 1 || f.suspended[0].AccountID != id || f.suspended[0].SuspensionID != recs["case-1"].ID ||
				f.suspended[0].Category != policy.Fraud || !f.suspended[0].SuspendedAt.Equal(began) {
				t.Fatalf("AccountSuspended = %+v", f.suspended)
			}
			if a, err := f.authenticate(t, "user_1"); err != nil || a.SuspendedAt == nil || !a.SuspendedAt.Equal(began) {
				t.Fatalf("兩個來源停權後 = %+v, %v", a, err)
			}
			if cur, ok, err := f.m.CurrentSuspension(ctx, id); err != nil || !ok || cur.ID != recs["case-1"].ID {
				t.Fatalf("CurrentSuspension = %+v, %v, %v，預期最早仍生效的一筆", cur, ok, err)
			}

			f.now = f.now.Add(time.Hour)
			f.lift(t, id, order[0])
			if a, err := f.authenticate(t, "user_1"); err != nil || a.SuspendedAt == nil || !a.SuspendedAt.Equal(began) {
				t.Fatalf("解除一個來源後 = %+v, %v，預期仍停權", a, err)
			}
			if cur, ok, err := f.m.CurrentSuspension(ctx, id); err != nil || !ok || cur.ID != recs[order[1]].ID {
				t.Fatalf("解除一個來源後 CurrentSuspension = %+v, %v, %v", cur, ok, err)
			}
			if len(f.lifted) != 0 {
				t.Fatalf("還有來源時發了 AccountUnsuspended：%+v", f.lifted)
			}
			if all, open := f.suspensionRows(t, id); all != 2 || open != 1 {
				t.Fatalf("紀錄 %d 筆、未解除 %d 筆，預期 2 與 1", all, open)
			}

			f.lift(t, id, order[1])
			if a, err := f.authenticate(t, "user_1"); err != nil || a.SuspendedAt != nil {
				t.Fatalf("全部解除後 = %+v, %v，預期下一個請求就恢復", a, err)
			}
			if len(f.lifted) != 1 || f.lifted[0].SuspensionID != recs[order[1]].ID || f.lifted[0].Category != recs[order[1]].Category {
				t.Fatalf("AccountUnsuspended = %+v", f.lifted)
			}
		})
	}
}

func TestSuspendAndUnsuspendRunInTheCallersTransaction(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id := f.account(t, "user_1")
	boom := errors.New("呼叫方後面的步驟失敗")
	err := f.db.InTx(ctx, func(ctx context.Context) error {
		if _, _, err := f.m.SuspendAccount(ctx, SuspendInput{AccountID: id, Category: policy.Spam, SourceRef: "case-1"}); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if f.suspendedAt(t, id) {
		t.Fatal("呼叫方回滾後帳號仍停權")
	}
	if all, _ := f.suspensionRows(t, id); all != 0 {
		t.Fatalf("呼叫方回滾後留下 %d 筆紀錄", all)
	}

	f.suspend(t, id, "case-1", policy.Spam)
	err = f.db.InTx(ctx, func(ctx context.Context) error {
		if _, _, err := f.m.UnsuspendAccount(ctx, id, "case-1", "誤判"); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if !f.suspendedAt(t, id) {
		t.Fatal("解除在呼叫方回滾後仍生效")
	}
	if _, open := f.suspensionRows(t, id); open != 1 {
		t.Fatalf("未解除的紀錄 %d 筆，預期 1", open)
	}
}

func TestUnsuspendingAnAccountThatIsNotSuspendedPublishesNothing(t *testing.T) {
	t.Parallel()
	f := setup(t)
	id := f.account(t, "user_1")
	if _, released, err := f.m.UnsuspendAccount(context.Background(), id, "case-1", "沒有停權"); err != nil || released {
		t.Fatalf("沒有停權時解除 = %v, %v", released, err)
	}
	if len(f.lifted) != 0 {
		t.Fatalf("沒有停權卻發了 AccountUnsuspended：%+v", f.lifted)
	}
}
