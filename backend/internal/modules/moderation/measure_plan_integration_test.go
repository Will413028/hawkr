//go:build integration

package moderation

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/measure"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type recorder struct {
	inner store.DBTX
	sql   string
	args  []any
}

func (r *recorder) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return r.inner.Exec(ctx, sql, args...)
}

func (r *recorder) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	r.sql, r.args = sql, args
	return r.inner.Query(ctx, sql, args...)
}

func (r *recorder) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	r.sql, r.args = sql, args
	return r.inner.QueryRow(ctx, sql, args...)
}

func (f *fixture) explain(t *testing.T, r *recorder) string {
	t.Helper()
	ctx := context.Background()
	rows, err := f.db.Conn(ctx).Query(ctx, "EXPLAIN (COSTS OFF) "+r.sql, r.args...)
	must(t, err)
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var line string
		must(t, rows.Scan(&line))
		lines = append(lines, line)
	}
	must(t, rows.Err())
	return strings.Join(lines, "\n")
}

func TestMeasureRequestReadsUseAuthorPartialIndexes(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	adminID := idfixture.Admin(7)
	cause := "CONTENT_MATCH"
	requestID := uuid.NewV7()
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		if _, err := f.db.Conn(ctx).Exec(ctx, "SET LOCAL enable_seqscan = off"); err != nil {
			return err
		}
		rec := &recorder{inner: f.db.Conn(ctx)}
		q := store.New(rec)
		_, _ = q.MeasureByAdminRequest(ctx, store.MeasureByAdminRequestParams{AdminID: &adminID, RequestID: &requestID})
		adminPlan := f.explain(t, rec)
		if !strings.Contains(adminPlan, "measures_request_admin") {
			return fmt.Errorf("管理員查詢未使用 measures_request_admin：%s", adminPlan)
		}
		_, _ = q.MeasureBySystemRequest(ctx, store.MeasureBySystemRequestParams{SystemCause: &cause, RequestID: &requestID})
		systemPlan := f.explain(t, rec)
		if !strings.Contains(systemPlan, "measures_request_system") {
			return fmt.Errorf("系統查詢未使用 measures_request_system：%s", systemPlan)
		}
		return nil
	}))
}

func TestOpenCasesByDueTimeUsesTheDueIndex(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		for _, stmt := range []string{"SET LOCAL enable_seqscan = off", "SET LOCAL enable_sort = off"} {
			if _, err := f.db.Conn(ctx).Exec(ctx, stmt); err != nil {
				return err
			}
		}
		rec := &recorder{inner: f.db.Conn(ctx)}
		_, _ = store.New(rec).ListOpenCasesByDue(ctx, store.ListOpenCasesByDueParams{
			TargetKinds: []string{}, Severities: []string{}, Categories: []string{}, MaxRows: 20,
		})
		if plan := f.explain(t, rec); !strings.Contains(plan, "cases_due") {
			return fmt.Errorf("進行中案件依期限排未使用 cases_due：%s", plan)
		}
		return nil
	}))
}

func (f *fixture) seedHistory(t *testing.T, accounts, historical, timed, open, expiredRisk, revokedRisk int) {
	t.Helper()
	ctx := context.Background()
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		c := f.db.Conn(ctx)
		for _, stmt := range []struct {
			sql  string
			args []any
		}{
			{`INSERT INTO seller.stores (store_id, store_code, account_id, store_name, currency, created_at, updated_at)
				SELECT uuidv7(), 2900000000 + g, ('00000000-0000-7000-800a-' || lpad(to_hex(100000 + g), 12, '0'))::uuid, 'x', 'TWD', $1, $1 FROM generate_series(1, $2::int) g`, []any{f.now, accounts}},
			{`CREATE TEMP TABLE seed ON COMMIT DROP AS
				SELECT g, md5('m' || g)::uuid AS id, st.store_id, st.account_id, $6::timestamptz - interval '100 days' + g * interval '1 minute' AS created_at,
				       CASE WHEN g <= $2::int THEN 'RISK_OPEN' WHEN g <= $2::int + $3::int THEN 'RISK_EXPIRED' WHEN g <= $2::int + $3::int + $4::int THEN 'TIMED'
				            WHEN g <= $2::int + $3::int + $4::int + $7::int THEN 'RISK_REVOKED' ELSE 'HISTORY' END AS shape
				FROM generate_series(1, $2::int + $3::int + $4::int + $5::int + $7::int) g
				JOIN (SELECT store_id, account_id, row_number() OVER (ORDER BY store_id) AS rn FROM seller.stores WHERE store_code > 2900000000) st
				  ON st.rn = (g % $1::int) + 1`, []any{accounts, open, expiredRisk, timed, historical, f.now, revokedRisk}},
			{`INSERT INTO moderation.violations (id, store_id, account_id, category, severity, status, origin_measure_id, created_by_admin_id, created_at, updated_at)
				SELECT id, store_id, account_id, 'FRAUD', 'LOW', 'ENFORCED', id, '00000000-0000-7000-8000-000000000001', created_at, $1 FROM seed WHERE shape IN ('TIMED', 'HISTORY')`, []any{f.now}},
			{`INSERT INTO moderation.measures (id, account_id, store_id, kind, basis, risk_ground, lead_finding_id, review_by, statement, ends_at, status, version, current_revision,
					created_by_admin_id, created_at, updated_at, starts_at, revoked_reason, revoked_by_admin_id, revoked_at)
				SELECT id, account_id, store_id, 'SUSPENSION', CASE WHEN shape LIKE 'RISK%' THEN 'RISK' ELSE 'VIOLATION' END,
				       CASE WHEN shape LIKE 'RISK%' THEN 'FRAUD' END, CASE WHEN shape LIKE 'RISK%' THEN NULL ELSE id END,
				       CASE WHEN shape LIKE 'RISK%' THEN $1::timestamptz - interval '60 days' END, 'x',
				       CASE shape WHEN 'RISK_OPEN' THEN NULL WHEN 'RISK_REVOKED' THEN NULL WHEN 'TIMED' THEN $1::timestamptz + interval '10 days' ELSE $1::timestamptz - interval '50 days' END,
				       CASE WHEN shape = 'RISK_REVOKED' THEN 'REVOKED' ELSE 'ENFORCED' END, 1, 1, '00000000-0000-7000-8000-000000000001', created_at, $1, created_at,
				       CASE WHEN shape = 'RISK_REVOKED' THEN 'OTHER' END, CASE WHEN shape = 'RISK_REVOKED' THEN '00000000-0000-7000-8000-000000000001'::uuid END,
				       CASE WHEN shape = 'RISK_REVOKED' THEN $1::timestamptz - interval '1 day' END
				FROM seed`, []any{f.now}},
			{`INSERT INTO moderation.measure_findings (measure_id, violation_id) SELECT id, id FROM seed WHERE shape IN ('TIMED', 'HISTORY')`, nil},
			{`INSERT INTO moderation.measure_revisions (measure_id, revision, statement, ends_at, admin_id, created_at)
				SELECT id, 1, 'x',
				       CASE shape WHEN 'RISK_OPEN' THEN NULL WHEN 'RISK_REVOKED' THEN NULL WHEN 'TIMED' THEN $1::timestamptz + interval '10 days' ELSE $1::timestamptz - interval '50 days' END,
				       '00000000-0000-7000-8000-000000000001', created_at FROM seed`, []any{f.now}},
		} {
			if _, err := c.Exec(ctx, stmt.sql, stmt.args...); err != nil {
				return err
			}
		}
		return nil
	}))
	for _, table := range []string{"seller.stores", "moderation.violations", "moderation.measures", "moderation.measure_findings", "moderation.measure_revisions"} {
		if _, err := f.db.Conn(ctx).Exec(ctx, "ANALYZE "+table); err != nil {
			t.Fatal(err)
		}
	}
}

func TestEffectiveMeasuresReadsScaleWithTheEffectiveSetNotTheHistory(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	const accounts, historical, timed, open, expiredRisk, revokedRisk = 3000, 60000, 20, 10, 30, 30
	f.seedHistory(t, accounts, historical, timed, open, expiredRisk, revokedRisk)

	rec := &recorder{inner: f.db.Conn(ctx)}
	q := store.New(rec)
	list, err := measure.ActiveMeasureIDs(ctx, q, idfixture.Account(0), f.now)
	must(t, err)
	if len(list) != timed+open {
		t.Fatalf("生效中的措施 %d 筆，預期 %d", len(list), timed+open)
	}
	scheduled, err := measure.ScheduledMeasureIDs(ctx, q, idfixture.Account(0), f.now)
	must(t, err)
	for _, state := range []string{"ACTIVE", "ENDED"} {
		_, err = q.AdminMeasures(ctx, store.AdminMeasuresParams{State: &state, ActiveIds: ids.UUIDs(list), ScheduledIds: ids.UUIDs(scheduled), PageSize: 21})
		must(t, err)
		plan := f.explain(t, rec)
		t.Logf("AdminMeasures state=%s：\n%s", state, plan)
		want := map[string]string{"ACTIVE": "measures_pkey", "ENDED": "measures_created"}[state]
		if !strings.Contains(plan, want) || strings.Contains(plan, "Seq Scan on measures") {
			t.Errorf("AdminMeasures state=%s 要走 %s、不得掃描整張措施表：\n%s", state, want, plan)
		}
	}
}

type shapedMeasure struct {
	name      string
	account   int
	kind      MeasureKind
	basis     MeasureBasis
	revoked   bool
	createdAt time.Time
	revisions []*time.Time
	want      bool
}

func TestEffectiveMeasuresPerAccountAllAccountsAndStateOfAgreeOnADataset(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	now := f.now
	us := time.Microsecond
	at := func(d time.Duration) *time.Time { v := now.Add(d); return &v }
	vio, risk := BasisViolation, BasisRisk
	susp, warn := MeasureSuspension, MeasureWarning
	past := now.Add(-48 * time.Hour)
	cases := []shapedMeasure{
		{"撤銷的認定停權", 1, susp, vio, true, past, []*time.Time{at(time.Hour)}, false},
		{"撤銷的開放式 RISK", 2, susp, risk, true, past, []*time.Time{nil}, false},
		{"警告", 3, warn, vio, false, past, []*time.Time{nil}, false},
		{"結束時間剛好是 now", 4, susp, vio, false, past, []*time.Time{at(0)}, false},
		{"結束時間晚 now 1µs", 5, susp, vio, false, past, []*time.Time{at(us)}, true},
		{"延長：舊版已過、目前版在未來", 6, susp, vio, false, past, []*time.Time{at(-time.Hour), at(time.Hour)}, true},
		{"縮短：舊版在未來、目前版已過", 7, susp, vio, false, past, []*time.Time{at(time.Hour), at(-us)}, false},
		{"縮短到剛好 now", 8, susp, vio, false, past, []*time.Time{at(time.Hour), at(0)}, false},
		{"開放式 RISK", 9, susp, risk, false, past, []*time.Time{nil}, true},
		{"已結束的 RISK（舊版開放、目前版已過）", 10, susp, risk, false, past, []*time.Time{nil, at(-time.Hour)}, false},
		{"RISK 結束後又改回開放式", 11, susp, risk, false, past, []*time.Time{nil, at(-time.Hour), nil}, true},
		{"剛好開始", 12, susp, vio, false, now, []*time.Time{at(time.Hour)}, true},
		{"晚 1µs 才開始", 13, susp, vio, false, now.Add(us), []*time.Time{at(time.Hour)}, false},
		{"同帳號：生效中", 14, susp, vio, false, past, []*time.Time{at(time.Hour)}, true},
		{"同帳號：已結束", 14, susp, vio, false, past, []*time.Time{at(-time.Hour)}, false},
		{"同帳號：已撤銷的開放式 RISK", 14, susp, risk, true, past, []*time.Time{nil}, false},
	}
	measureIDs := make([]string, len(cases))
	for i := range cases {
		measureIDs[i] = fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1)
	}
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		c := f.db.Conn(ctx)
		exec := func(sql string, args ...any) error { _, err := c.Exec(ctx, sql, args...); return err }
		for a := 1; a <= 14; a++ {
			if err := exec(`INSERT INTO seller.stores (store_id, store_code, account_id, store_name, currency, created_at, updated_at) VALUES (uuidv7(), $1, $2, 'x', 'TWD', $3, $3)`, 2900000000+a, idfixture.Account(int64(100000+a)), now); err != nil {
				return err
			}
		}
		for i, m := range cases {
			var storeID ids.StoreID
			if err := c.QueryRow(ctx, `SELECT store_id FROM seller.stores WHERE account_id = $1`, idfixture.Account(int64(100000+m.account))).Scan(&storeID); err != nil {
				return err
			}
			var finding, reviewBy, ground, revokedReason, revokedBy, revokedAt any
			if m.basis == risk {
				ground, reviewBy = "FRAUD", m.createdAt.Add(24*time.Hour)
			} else {
				finding = measureIDs[i]
			}
			if m.revoked {
				revokedReason, revokedBy, revokedAt = "OTHER", idfixture.Admin(1), now.Add(-time.Hour)
			}
			status := "ENFORCED"
			if m.revoked {
				status = "REVOKED"
			}
			if m.basis == vio {
				if err := exec(`INSERT INTO moderation.violations (id, store_id, account_id, category, severity, status, origin_measure_id, created_by_admin_id, created_at, updated_at)
					VALUES ($1, $2, $3, 'FRAUD', 'LOW', 'ENFORCED', $1, '00000000-0000-7000-8000-000000000001', $4, $4)`, measureIDs[i], storeID, idfixture.Account(int64(100000+m.account)), m.createdAt); err != nil {
					return err
				}
			}
			if err := exec(`INSERT INTO moderation.measures (id, account_id, store_id, kind, basis, risk_ground, lead_finding_id, review_by, statement, ends_at, status, version,
					current_revision, created_by_admin_id, created_at, updated_at, starts_at, revoked_reason, revoked_by_admin_id, revoked_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'x', $15, $9, 1, $10, '00000000-0000-7000-8000-000000000001', $11, $11, $16, $12, $13, $14)`,
				measureIDs[i], idfixture.Account(int64(100000+m.account)), storeID, string(m.kind), string(m.basis), ground, finding, reviewBy, status, len(m.revisions), m.createdAt,
				revokedReason, revokedBy, revokedAt, m.revisions[len(m.revisions)-1], m.createdAt); err != nil {
				return err
			}
			if m.basis == vio {
				if err := exec(`INSERT INTO moderation.measure_findings (measure_id, violation_id) VALUES ($1, $1)`, measureIDs[i]); err != nil {
					return err
				}
			}
			for r, ends := range m.revisions {
				if err := exec(`INSERT INTO moderation.measure_revisions (measure_id, revision, statement, ends_at, admin_id, created_at) VALUES ($1, $2, 'x', $3, '00000000-0000-7000-8000-000000000001', $4)`,
					measureIDs[i], r+1, ends, m.createdAt); err != nil {
					return err
				}
			}
			if err := f.writeRestriction(ctx, ids.MustParse[ids.MeasureID](measureIDs[i])); err != nil {
				return err
			}
		}
		return nil
	}))

	q := store.New(f.db.Conn(ctx))
	effective, err := f.seller.EffectiveSanctions(ctx, now)
	must(t, err)
	restricted := map[string]bool{}
	for _, s := range effective {
		for _, id := range s.IDs() {
			restricted[id.String()] = true
		}
	}
	stored, err := q.MeasuresByIDs(ctx, uuidsOf(t, measureIDs))
	must(t, err)
	stateOf, want := map[string]bool{}, map[string]bool{}
	for _, row := range stored {
		if sanction.StateOf(MeasureStatus(row.Status), MeasureKind(row.Kind), row.StartsAt, row.EndsAt, now) == StateActive {
			stateOf[row.ID.String()] = true
		}
	}
	if len(stored) != len(cases) {
		t.Fatalf("資料集 %d 筆，讀回 %d 筆", len(cases), len(stored))
	}
	for i, m := range cases {
		if m.want {
			want[measureIDs[i]] = true
		}
	}
	keys := func(set map[string]bool) []string {
		out := make([]string, 0, len(set))
		for k := range set {
			out = append(out, k)
		}
		slices.Sort(out)
		return out
	}
	activeIDs, err := measure.ActiveMeasureIDs(ctx, q, idfixture.Account(0), now)
	must(t, err)
	active := map[string]bool{}
	for _, id := range activeIDs {
		active[id.String()] = true
	}
	f.assertCurrentValuesMatchHistory(t)
	for name, got := range map[string]map[string]bool{"seller EffectiveSanctions": restricted, "處分 ActiveMeasureIDs": active, "StateOf": stateOf} {
		if !slices.Equal(keys(got), keys(want)) {
			t.Errorf("%s 的生效中集合與預期不同\n實際 %v\n預期 %v", name, labelled(cases, measureIDs, got), labelled(cases, measureIDs, want))
		}
	}
}

func uuidsOf(t *testing.T, ids []string) []uuid.UUID {
	t.Helper()
	out := make([]uuid.UUID, len(ids))
	for i, id := range ids {
		out[i] = uuid.MustParse(id)
	}
	return out
}

func labelled(cases []shapedMeasure, ids []string, set map[string]bool) []string {
	var out []string
	for i, c := range cases {
		if set[ids[i]] {
			out = append(out, c.name)
		}
	}
	return out
}
