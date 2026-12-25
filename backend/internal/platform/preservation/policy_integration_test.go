//go:build integration

package preservation_test

import (
	"context"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

type policyRow struct{ buyer, store, account int64 }

func nonZeroSubject(id int64) []int64 {
	if id == 0 {
		return nil
	}
	return []int64{id}
}

var threeSubjects = preservation.Policy[policyRow]{
	Job:      "test.purge",
	Buyers:   func(r policyRow) []int64 { return nonZeroSubject(r.buyer) },
	Stores:   func(r policyRow) []int64 { return nonZeroSubject(r.store) },
	Accounts: func(r policyRow) []int64 { return nonZeroSubject(r.account) },
}

func offsetAccounts(offset int64, unknown ...int64) func(context.Context, []int64) (map[int64]int64, error) {
	return func(_ context.Context, ids []int64) (map[int64]int64, error) {
		out := map[int64]int64{}
		for _, id := range ids {
			if !slices.Contains(unknown, id) {
				out[id] = id + offset
			}
		}
		return out, nil
	}
}

func policyWorld(t *testing.T) (*db.DB, preservation.Gate, func(preservation.Subject)) {
	t.Helper()
	d := pg.NewDB(t, testdb.Migrations(migrate.Module{Name: "preservation", Dir: preservation.Migrations()}))
	registry := preservation.New(d, time.Now)
	gate := preservation.NewGate(registry, preservation.PartyAccounts{Buyers: offsetAccounts(1000, 404), Stores: offsetAccounts(2000)})
	hold := func(subject preservation.Subject) {
		t.Helper()
		if err := d.InTx(context.Background(), func(ctx context.Context) error {
			return registry.PlaceSubject(ctx, subject, preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}, preservation.Indefinite())
		}); err != nil {
			t.Fatal(err)
		}
	}
	return d, gate, hold
}

func TestSplitHoldsARowWhenAnyOfItsPartiesIsHeld(t *testing.T) {
	t.Parallel()
	d, gate, hold := policyWorld(t)
	hold(preservation.Account(1001))
	hold(preservation.Store(2))
	hold(preservation.Account(2003))
	hold(preservation.Account(77))
	rows := []policyRow{{buyer: 1}, {store: 2}, {store: 3}, {account: 77}, {buyer: 5, store: 2}, {buyer: 1, store: 9}, {buyer: 5, store: 9}, {account: 78}}

	var free, held []policyRow
	err := d.InTx(context.Background(), func(ctx context.Context) error {
		var err error
		free, held, err = threeSubjects.Split(ctx, gate, rows)
		return err
	})

	if err != nil {
		t.Fatal(err)
	}
	if want := []policyRow{{buyer: 5, store: 9}, {account: 78}}; !slices.Equal(free, want) {
		t.Fatalf("放行的列 %v，預期 %v（保留中 %v）", free, want, held)
	}
	if len(held) != len(rows)-2 {
		t.Fatalf("保留中 %d 列：%v", len(held), held)
	}
}

func TestSplitRefusesToGuessAMissingAccount(t *testing.T) {
	t.Parallel()
	d, gate, _ := policyWorld(t)

	err := d.InTx(context.Background(), func(ctx context.Context) error {
		_, err := threeSubjects.Releasable(ctx, gate, policyRow{buyer: 404})
		return err
	})

	if err == nil {
		t.Fatal("查不到買家的帳號時不能當成沒有保留")
	}
}

func drainRows(t *testing.T, d *db.DB, ids ...int64) {
	t.Helper()
	ctx := context.Background()
	if _, err := d.Conn(ctx).Exec(ctx, "CREATE TABLE drain_rows (id bigint PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if _, err := d.Conn(ctx).Exec(ctx, "INSERT INTO drain_rows VALUES ($1)", id); err != nil {
			t.Fatal(err)
		}
	}
}

var drainPolicy = preservation.Policy[int64]{Job: "test.drain", Accounts: preservation.Self}

func drain(d *db.DB, gate preservation.Gate, locks *int) (preservation.Drained, error) {
	return preservation.Drain(context.Background(), d, gate, drainPolicy, 1,
		func(ctx context.Context, after int64) ([]int64, error) {
			*locks++
			rows, err := d.Conn(ctx).Query(ctx, "SELECT id FROM drain_rows WHERE id > $1 ORDER BY id LIMIT 1 FOR UPDATE", after)
			if err != nil {
				return nil, err
			}
			return pgx.CollectRows(rows, pgx.RowTo[int64])
		},
		func(id int64) int64 { return id },
		func(ctx context.Context, free, _ []int64) (int64, error) {
			tag, err := d.Conn(ctx).Exec(ctx, "DELETE FROM drain_rows WHERE id = ANY($1)", free)
			return tag.RowsAffected(), err
		})
}

func TestDrainSkipsHeldRowsAndStillReachesTheOnesBehindThem(t *testing.T) {
	t.Parallel()
	d, gate, hold := policyWorld(t)
	drainRows(t, d, 1, 2, 3)
	hold(preservation.Account(1))
	locks := 0

	done, err := drain(d, gate, &locks)

	if err != nil || done != (preservation.Drained{Cleared: 2, Kept: true}) {
		t.Fatalf("結果=%+v err=%v，預期清掉 2 列、有保留中的列", done, err)
	}
	rows, err := d.Conn(context.Background()).Query(context.Background(), "SELECT id FROM drain_rows ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	left, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil || !slices.Equal(left, []int64{1}) {
		t.Fatalf("剩下 %v（%v），預期只剩保留中的 1", left, err)
	}
}

func TestDrainRerunThatFindsNothingStops(t *testing.T) {
	t.Parallel()
	d, gate, _ := policyWorld(t)
	drainRows(t, d, 1)
	testdb.BetweenAttempts(t, d, "drain_rows", "40001", func() {
		if _, err := d.Conn(context.Background()).Exec(context.Background(), "DELETE FROM drain_rows"); err != nil {
			t.Error(err)
		}
	})
	locks := 0

	done, err := drain(d, gate, &locks)

	if err != nil || done != (preservation.Drained{}) {
		t.Fatalf("結果=%+v err=%v，預期回滾那次的刪除不計入", done, err)
	}
	if locks != 2 {
		t.Fatalf("鎖了 %d 次，預期第一次嘗試與重跑各一次後結束", locks)
	}
}
