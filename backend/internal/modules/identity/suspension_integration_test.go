//go:build integration

package identity_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *fixture) suspendedAt(t *testing.T, id ids.AccountID) bool {
	t.Helper()
	return f.count(t, `SELECT count(*) FROM identity.account_suspensions WHERE account_id = $1 AND released_at IS NULL AND (ends_at IS NULL OR ends_at > $2)`, id, f.now) > 0
}

func (f *fixture) suspensionRows(t *testing.T, id ids.AccountID) (all, unreleased int) {
	t.Helper()
	return f.count(t, `SELECT count(*) FROM identity.account_suspensions WHERE account_id = $1`, id),
		f.count(t, `SELECT count(*) FROM identity.account_suspensions WHERE account_id = $1 AND released_at IS NULL`, id)
}

func (f *fixture) suspend(t *testing.T, id ids.AccountID, endsAt *time.Time) ids.MeasureID {
	t.Helper()
	measureID := ids.New[ids.MeasureID](uuid.New)
	if err := f.m.SuspendAccount(context.Background(), SuspendInput{MeasureID: measureID, AccountID: id, At: f.now, EndsAt: endsAt}); err != nil {
		t.Fatal(err)
	}
	return measureID
}

func (f *fixture) lift(t *testing.T, id ids.AccountID, measureID ids.MeasureID) {
	t.Helper()
	if err := f.m.UnsuspendAccount(context.Background(), id, measureID, f.now); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) wantSuspended(t *testing.T, token string, id ids.AccountID, want bool) {
	t.Helper()
	if a := f.authenticated(t, token); (a.SuspendedAt != nil) != want {
		t.Fatalf("session 的停權時間 = %v，預期停權 %v", a.SuspendedAt, want)
	}
	if acc, err := f.m.Account(context.Background(), id); err != nil || acc.Suspended != want {
		t.Fatalf("Account = %+v, %v，預期停權 %v", acc, err, want)
	}
	if _, ok, err := f.m.CurrentSuspension(context.Background(), id); err != nil || ok != want {
		t.Fatalf("CurrentSuspension = %v, %v，預期 %v", ok, err, want)
	}
}

func TestSuspensionEndsByItselfOnTheNextRequestWithoutAnyJob(t *testing.T) {
	t.Parallel()
	f := setup(t)
	id := f.account(t, "user_1")
	start, end := f.now, f.now.Add(time.Hour)
	f.suspend(t, id, &end)
	token := f.sessionToken(t, id)
	f.wantSuspended(t, token, id, true)

	f.now = end.Add(-time.Second)
	f.wantSuspended(t, token, id, true)
	f.now = end
	f.wantSuspended(t, token, id, false)
	if _, open := f.suspensionRows(t, id); open != 1 {
		t.Fatalf("到期不解除紀錄：未解除 %d 筆", open)
	}
	if kinds := f.jobKinds(t); len(kinds) != 0 {
		t.Fatalf("到期靠比對時間，不排 job：%v", kinds)
	}
	if !start.Before(f.now) {
		t.Fatal("時間沒有前進")
	}
}

func TestReschedulingMovesTheEndOfTheSameSuspension(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id := f.account(t, "user_1")
	start, first := f.now, f.now.Add(time.Hour)
	measureID := f.suspend(t, id, &first)
	token := f.sessionToken(t, id)

	later := start.Add(3 * time.Hour)
	if err := f.m.RescheduleSuspension(ctx, id, measureID, &later); err != nil {
		t.Fatal(err)
	}
	f.now = first
	f.wantSuspended(t, token, id, true)

	f.now = start
	if err := f.m.RescheduleSuspension(ctx, id, measureID, &first); err != nil {
		t.Fatal(err)
	}
	f.now = first
	f.wantSuspended(t, token, id, false)

	f.now = start
	if err := f.m.RescheduleSuspension(ctx, id, measureID, nil); err != nil {
		t.Fatal(err)
	}
	f.now = later
	f.wantSuspended(t, token, id, true)

	if err := f.m.RescheduleSuspension(ctx, id, ids.New[ids.MeasureID](uuid.New), &later); err == nil {
		t.Fatal("沒有這筆停權卻改期成功")
	}
}

func TestEverySuspensionHoldsUntilItIsLiftedOrExpires(t *testing.T) {
	t.Parallel()
	for name, order := range map[string][2]int{"先解除第一個": {0, 1}, "先解除第二個": {1, 0}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			id := f.account(t, "user_1")
			began := f.now
			measures := []ids.MeasureID{f.suspend(t, id, nil)}
			f.now = f.now.Add(time.Hour)
			measures = append(measures, f.suspend(t, id, nil))
			if len(f.suspended) != 1 || f.suspended[0].AccountID != id || f.suspended[0].SuspensionID != measures[0].UUID() || !f.suspended[0].SuspendedAt.Equal(began) {
				t.Fatalf("AccountSuspended = %+v", f.suspended)
			}
			token := f.sessionToken(t, id)
			if a := f.authenticated(t, token); a.SuspendedAt == nil || !a.SuspendedAt.Equal(began) {
				t.Fatalf("兩筆停權後 = %+v，預期帶最早仍生效的一筆", a)
			}
			if cur, ok, err := f.m.CurrentSuspension(context.Background(), id); err != nil || !ok || cur.MeasureID != measures[0] {
				t.Fatalf("兩筆停權的 CurrentSuspension = %+v, %v, %v，預期最早的一筆", cur, ok, err)
			}
			f.lift(t, id, measures[order[0]])
			f.wantSuspended(t, token, id, true)
			if cur, ok, err := f.m.CurrentSuspension(context.Background(), id); err != nil || !ok || cur.MeasureID != measures[order[1]] {
				t.Fatalf("解除一筆後 CurrentSuspension = %+v, %v, %v", cur, ok, err)
			}
			f.lift(t, id, measures[order[1]])
			f.lift(t, id, measures[order[1]])
			f.wantSuspended(t, token, id, false)
			if all, open := f.suspensionRows(t, id); all != 2 || open != 0 {
				t.Fatalf("紀錄 %d 筆、未解除 %d 筆，預期 2 與 0", all, open)
			}
		})
	}
}

func TestSuspendingTheSameMeasureAgainKeepsOneRecord(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id := f.account(t, "user_1")
	in := SuspendInput{MeasureID: ids.New[ids.MeasureID](uuid.New), AccountID: id, At: f.now}
	for range 2 {
		if err := f.m.SuspendAccount(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	if all, open := f.suspensionRows(t, id); all != 1 || open != 1 {
		t.Fatalf("紀錄 %d 筆、未解除 %d 筆，預期 1 與 1", all, open)
	}
	if len(f.suspended) != 1 {
		t.Fatalf("AccountSuspended 事件 %d 個，預期 1", len(f.suspended))
	}
	wantKind(t, f.m.SuspendAccount(ctx, SuspendInput{MeasureID: ids.New[ids.MeasureID](uuid.New), AccountID: idfixture.Account(999), At: f.now}), apperr.KindNotFound)
}

func TestFailedRecordWriteLeavesTheAccountNotSuspended(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id := f.account(t, "user_1")
	token := f.sessionToken(t, id)
	if _, err := f.db.Pool().Exec(ctx, `ALTER TABLE identity.account_suspensions ADD CONSTRAINT never_recorded CHECK (false) NOT VALID`); err != nil {
		t.Fatal(err)
	}
	if err := f.m.SuspendAccount(ctx, SuspendInput{MeasureID: ids.New[ids.MeasureID](uuid.New), AccountID: id, At: f.now}); err == nil {
		t.Fatal("紀錄寫入失敗時停權應該失敗")
	}
	f.wantSuspended(t, token, id, false)
}

func TestDeletingASuspendedAccountReleasesItsRecord(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id := f.account(t, "user_1")
	f.suspend(t, id, nil)
	ended := f.now.Add(time.Minute)
	f.suspend(t, id, &ended)
	f.now = f.now.Add(time.Hour)
	if err := f.m.DeleteAccount(ctx, id); err != nil {
		t.Fatal(err)
	}
	if all, open := f.suspensionRows(t, id); all != 2 || open != 0 {
		t.Fatalf("紀錄 %d 筆、未解除 %d 筆，預期 2 與 0", all, open)
	}
	wantKind(t, f.m.SuspendAccount(ctx, SuspendInput{MeasureID: ids.New[ids.MeasureID](uuid.New), AccountID: id, At: f.now}), apperr.KindNotFound)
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
		"沒有措施":   `INSERT INTO identity.account_suspensions (account_id, suspended_at) VALUES ($1, now())`,
		"到期早於停權": `INSERT INTO identity.account_suspensions (measure_id, account_id, suspended_at, ends_at) VALUES (gen_random_uuid(), $1, now(), now() - interval '1 hour')`,
		"解除早於停權": `INSERT INTO identity.account_suspensions (measure_id, account_id, suspended_at, released_at) VALUES (gen_random_uuid(), $1, now(), now() - interval '1 hour')`,
	} {
		if _, err := f.db.Pool().Exec(ctx, q, id); err == nil {
			t.Errorf("%s：資料庫沒有擋下", name)
		}
	}
}

func TestSuspendAndUnsuspendRunInTheCallersTransaction(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id := f.account(t, "user_1")
	boom := errors.New("呼叫方後面的步驟失敗")
	in := SuspendInput{MeasureID: ids.New[ids.MeasureID](uuid.New), AccountID: id, At: f.now}
	err := f.db.InTx(ctx, func(ctx context.Context) error {
		if err := f.m.SuspendAccount(ctx, in); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if all, _ := f.suspensionRows(t, id); all != 0 {
		t.Fatalf("呼叫方回滾後留下 %d 筆紀錄", all)
	}

	if err := f.m.SuspendAccount(ctx, in); err != nil {
		t.Fatal(err)
	}
	err = f.db.InTx(ctx, func(ctx context.Context) error {
		if err := f.m.UnsuspendAccount(ctx, id, in.MeasureID, f.now); err != nil {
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
}
