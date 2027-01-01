//go:build integration

package adminaudit_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type fixture struct {
	db  *db.DB
	log *adminaudit.Log
	now time.Time
}

func setup(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{db: pg.NewDB(t, testdb.Migrations(migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()})), now: time.Date(2026, 11, 14, 4, 0, 0, 0, time.UTC)}
	f.log = adminaudit.New(f.db, func() time.Time { return f.now })
	return f
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) record(t *testing.T, e adminaudit.Entry) {
	t.Helper()
	must(t, f.db.InTx(context.Background(), func(ctx context.Context) error { return f.log.Record(ctx, e) }))
}

func entry(admin int64, action, targetID string) adminaudit.Entry {
	return adminaudit.Entry{Actor: adminaudit.Actor{AdminID: admin, Action: action}, TargetType: "payment_account", TargetID: targetID, Detail: map[string]any{"requested": true}}
}

func TestRecordOutsideATransactionFailsAndWritesNothing(t *testing.T) {
	t.Parallel()
	f := setup(t)
	if err := f.log.Record(context.Background(), entry(idfixture.Admin(1), "/x/Y", "5")); !errors.Is(err, adminaudit.ErrNoTransaction) {
		t.Fatalf("err=%v，預期 ErrNoTransaction", err)
	}
	if got, err := f.log.List(context.Background(), adminaudit.Filter{}); err != nil || len(got) != 0 {
		t.Fatalf("不該有紀錄：%v err=%v", got, err)
	}
}

func TestRecordRollsBackWithTheCallersTransaction(t *testing.T) {
	t.Parallel()
	f := setup(t)
	boom := errors.New("domain change failed")
	err := f.db.InTx(context.Background(), func(ctx context.Context) error {
		if err := f.log.Record(ctx, entry(idfixture.Admin(1), "/x/Y", "5")); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err=%v", err)
	}
	if got, err := f.log.List(context.Background(), adminaudit.Filter{}); err != nil || len(got) != 0 {
		t.Fatalf("rollback 之後不該有紀錄：%v err=%v", got, err)
	}
	f.record(t, entry(idfixture.Admin(1), "/x/Y", "5"))
	got, err := f.log.List(context.Background(), adminaudit.Filter{})
	if err != nil || len(got) != 1 || got[0].AdminID != idfixture.Admin(1) || got[0].Action != "/x/Y" || got[0].TargetType != "payment_account" || got[0].TargetID != "5" || !got[0].OccurredAt.Equal(f.now) || string(got[0].Detail) != `{"requested": true}` {
		t.Fatalf("commit 之後的紀錄=%+v err=%v", got, err)
	}
}

func TestRecordRejectsInvalidEntriesAndTheSchemaChecksBackThemUp(t *testing.T) {
	t.Parallel()
	f := setup(t)
	big := map[string]any{"x": strings.Repeat("a", adminaudit.MaxDetailBytes)}
	for name, e := range map[string]adminaudit.Entry{
		"管理員 ID 不是正數": entry(idfixture.Admin(0), "/x/Y", "5"),
		"沒有動作":        entry(idfixture.Admin(1), "", "5"),
		"動作太長":        entry(idfixture.Admin(1), strings.Repeat("a", 201), "5"),
		"沒有對象 ID":     entry(idfixture.Admin(1), "/x/Y", ""),
		"對象種類不合":      {Actor: adminaudit.Actor{AdminID: idfixture.Admin(1), Action: "/x/Y"}, TargetType: "Payment-Account", TargetID: "5"},
		"detail 太大":   {Actor: adminaudit.Actor{AdminID: idfixture.Admin(1), Action: "/x/Y"}, TargetType: "payment_account", TargetID: "5", Detail: big},
	} {
		err := f.db.InTx(context.Background(), func(ctx context.Context) error { return f.log.Record(ctx, e) })
		if apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：err=%v，預期 invalid_input", name, err)
		}
	}
	ctx := context.Background()
	for name, sql := range map[string]string{
		"admin_id":    `INSERT INTO adminaudit.records (occurred_at, admin_id, action, target_type, target_id) VALUES (now(), 0, 'a', 'b', 'c')`,
		"detail 不是物件": `INSERT INTO adminaudit.records (occurred_at, admin_id, action, target_type, target_id, detail) VALUES (now(), 1, 'a', 'b', 'c', '[]')`,
		"target_type": `INSERT INTO adminaudit.records (occurred_at, admin_id, action, target_type, target_id) VALUES (now(), 1, 'a', 'B', 'c')`,
	} {
		if _, err := f.db.Conn(ctx).Exec(ctx, sql); err == nil {
			t.Errorf("%s：schema 沒有擋下", name)
		}
	}
}

func TestDetailSizeIsMeasuredByTheJSONBTextOutputAtTheBoundary(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	at := func(n int) adminaudit.Entry {
		return adminaudit.Entry{Actor: adminaudit.Actor{AdminID: idfixture.Admin(1), Action: "/x/Y"}, TargetType: "payment_account", TargetID: "5", Detail: map[string]any{"x": strings.Repeat("a", n)}}
	}
	fits := adminaudit.MaxDetailBytes - 9
	if err := f.db.InTx(ctx, func(ctx context.Context) error { return f.log.Record(ctx, at(fits)) }); err != nil {
		t.Fatalf("剛好 %d 位元組的 detail 應該寫入：%v", adminaudit.MaxDetailBytes, err)
	}
	err := f.db.InTx(ctx, func(ctx context.Context) error { return f.log.Record(ctx, at(fits+1)) })
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("多一個位元組 err=%v，預期 invalid_input", err)
	}
	var n int
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT count(*) FROM adminaudit.records WHERE octet_length(detail::text) = $1", adminaudit.MaxDetailBytes).Scan(&n))
	if n != 1 {
		t.Fatalf("剛好上限的紀錄筆數=%d，預期 1", n)
	}
}

func TestListFiltersByAdminActionTargetAndTimeRangeNewestFirst(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.record(t, entry(idfixture.Admin(1), "/svc/A", "10"))
	f.now = f.now.Add(time.Hour)
	f.record(t, entry(idfixture.Admin(2), "/svc/A", "11"))
	f.now = f.now.Add(time.Hour)
	f.record(t, entry(idfixture.Admin(1), "/svc/B", "10"))
	ctx := context.Background()
	ids := func(fl adminaudit.Filter) []string {
		got, err := f.log.List(ctx, fl)
		must(t, err)
		var out []string
		for _, r := range got {
			out = append(out, r.TargetID+r.Action)
		}
		return out
	}
	want := func(name string, got []string, exp ...string) {
		t.Helper()
		if strings.Join(got, ",") != strings.Join(exp, ",") {
			t.Errorf("%s：%v，預期 %v", name, got, exp)
		}
	}
	want("全部、新的在前", ids(adminaudit.Filter{}), "10/svc/B", "11/svc/A", "10/svc/A")
	want("管理員", ids(adminaudit.Filter{AdminID: idfixture.Admin(1)}), "10/svc/B", "10/svc/A")
	want("動作", ids(adminaudit.Filter{Action: "/svc/A"}), "11/svc/A", "10/svc/A")
	want("對象", ids(adminaudit.Filter{TargetType: "payment_account", TargetID: "10"}), "10/svc/B", "10/svc/A")
	want("管理員加動作", ids(adminaudit.Filter{AdminID: idfixture.Admin(1), Action: "/svc/A"}), "10/svc/A")
	start := time.Date(2026, 11, 14, 4, 0, 0, 0, time.UTC)
	want("時間範圍（Since 含、Until 不含）", ids(adminaudit.Filter{Since: start, Until: start.Add(2 * time.Hour)}), "11/svc/A", "10/svc/A")
	want("limit", ids(adminaudit.Filter{Limit: 1}), "10/svc/B")
	if _, err := f.log.List(ctx, adminaudit.Filter{Limit: 5000}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("過大的 limit err=%v", err)
	}
}
