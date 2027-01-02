//go:build integration

package retention_test

import (
	"context"
	"slices"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

func drainWorld(t *testing.T, holds retention.Holds) (*db.DB, retention.Gate) {
	t.Helper()
	return pg.NewDB(t, testdb.Migrations()), policyGate(holds)
}

func drainRows(t *testing.T, d *db.DB, ids ...int64) {
	t.Helper()
	ctx := context.Background()
	if _, err := d.Conn(ctx).Exec(ctx, "CREATE TABLE drain_rows (id uuid PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if _, err := d.Conn(ctx).Exec(ctx, "INSERT INTO drain_rows VALUES ($1)", idfixture.Account(id)); err != nil {
			t.Fatal(err)
		}
	}
}

var drainPolicy = retention.Policy[ids.AccountID]{Job: "test.drain", Accounts: retention.Self[ids.AccountID]}

func drain(d *db.DB, gate retention.Gate, locks *int) (retention.Drained, error) {
	return retention.Drain(context.Background(), d, gate, drainPolicy, 1,
		func(ctx context.Context, after uuid.UUID) ([]ids.AccountID, error) {
			*locks++
			rows, err := d.Conn(ctx).Query(ctx, "SELECT id FROM drain_rows WHERE id > $1 ORDER BY id LIMIT 1 FOR UPDATE", after)
			if err != nil {
				return nil, err
			}
			return pgx.CollectRows(rows, pgx.RowTo[ids.AccountID])
		},
		ids.AccountID.UUID,
		func(ctx context.Context, free, _ []ids.AccountID) (int64, error) {
			tag, err := d.Conn(ctx).Exec(ctx, "DELETE FROM drain_rows WHERE id = ANY($1)", ids.UUIDs(free))
			return tag.RowsAffected(), err
		})
}

func TestDrainSkipsHeldRowsAndStillReachesTheOnesBehindThem(t *testing.T) {
	t.Parallel()
	d, gate := drainWorld(t, fakeHolds{accounts: []ids.AccountID{idfixture.Account(1)}})
	drainRows(t, d, 1, 2, 3)
	locks := 0

	done, err := drain(d, gate, &locks)

	if err != nil || done != (retention.Drained{Cleared: 2, Kept: true}) {
		t.Fatalf("結果=%+v err=%v，預期清掉 2 列、有保留中的列", done, err)
	}
	rows, err := d.Conn(context.Background()).Query(context.Background(), "SELECT id FROM drain_rows ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	left, err := pgx.CollectRows(rows, pgx.RowTo[ids.AccountID])
	if err != nil || !slices.Equal(left, []ids.AccountID{idfixture.Account(1)}) {
		t.Fatalf("剩下 %v（%v），預期只剩保留中的 1", left, err)
	}
}

func TestDrainRerunThatFindsNothingStops(t *testing.T) {
	t.Parallel()
	d, gate := drainWorld(t, fakeHolds{})
	drainRows(t, d, 1)
	testdb.BetweenAttempts(t, d, "drain_rows", "40001", func() {
		if _, err := d.Conn(context.Background()).Exec(context.Background(), "DELETE FROM drain_rows"); err != nil {
			t.Error(err)
		}
	})
	locks := 0

	done, err := drain(d, gate, &locks)

	if err != nil || done != (retention.Drained{}) {
		t.Fatalf("結果=%+v err=%v，預期回滾那次的刪除不計入", done, err)
	}
	if locks != 2 {
		t.Fatalf("鎖了 %d 次，預期第一次嘗試與重跑各一次後結束", locks)
	}
}
