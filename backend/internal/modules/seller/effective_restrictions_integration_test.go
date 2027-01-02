//go:build integration

package seller_test

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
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

func (f *fixture) seedHistory(t *testing.T, accounts, historical, timed, open, expiredRisk, revokedRisk int) {
	t.Helper()
	ctx := context.Background()
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		c := f.db.Conn(ctx)
		if _, err := c.Exec(ctx, `INSERT INTO seller.stores (store_id, store_code, account_id, store_name, currency, created_at, updated_at)
			SELECT uuidv7(), 2900000000 + g, ('00000000-0000-7000-800a-' || lpad(to_hex(100000 + g), 12, '0'))::uuid, 'x', 'TWD', $1, $1 FROM generate_series(1, $2::int) g`, f.now, accounts); err != nil {
			return err
		}
		_, err := c.Exec(ctx, `INSERT INTO seller.restrictions (id, account_id, kind, source_kind, source_id, affects_identity, starts_at, ends_at, lifted_at, basis, risk_ground)
			SELECT uuidv7(), st.account_id, 'SUSPENDED', 'MEASURE', md5('m' || g)::uuid::text, TRUE, $6::timestamptz - interval '100 days' + g * interval '1 minute',
			       CASE WHEN g <= $2::int THEN NULL
			            WHEN g <= $2::int + $3::int THEN $6::timestamptz - interval '50 days'
			            WHEN g <= $2::int + $3::int + $4::int THEN $6::timestamptz + interval '10 days'
			            WHEN g <= $2::int + $3::int + $4::int + $7::int THEN NULL
			            ELSE $6::timestamptz - interval '50 days' END,
			       CASE WHEN g > $2::int + $3::int + $4::int AND g <= $2::int + $3::int + $4::int + $7::int THEN $6::timestamptz - interval '1 day' END,
			       CASE WHEN g <= $2::int + $3::int THEN 'RISK' ELSE 'VIOLATION' END,
			       CASE WHEN g <= $2::int + $3::int THEN 'FRAUD' END
			FROM generate_series(1, $2::int + $3::int + $4::int + $5::int + $7::int) g
			JOIN (SELECT account_id, row_number() OVER (ORDER BY store_id) AS rn FROM seller.stores WHERE store_code > 2900000000) st
			  ON st.rn = (g % $1::int) + 1`, accounts, open, expiredRisk, timed, historical, f.now, revokedRisk)
		return err
	}))
	for _, table := range []string{"stores", "restrictions"} {
		if _, err := f.db.Conn(ctx).Exec(ctx, "ANALYZE seller."+table); err != nil {
			t.Fatal(err)
		}
	}
}

func TestEffectiveMeasuresReadsScaleWithTheEffectiveSetNotTheHistory(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	const accounts, historical, timed, open, expiredRisk, revokedRisk = 3000, 60000, 20, 10, 30, 30
	f.seedHistory(t, accounts, historical, timed, open, expiredRisk, revokedRisk)

	rec := &recorder{inner: f.db.Conn(ctx)}
	q := store.New(rec)
	suspended, err := stint.SuspendedAccounts(ctx, q, f.now)
	must(t, err)
	if len(suspended) == 0 {
		t.Fatal("seed 沒有生效中的停權")
	}
	plan := f.explain(t, rec)
	t.Logf("EffectiveRestrictionsAll（對帳與停權篩選共用）：\n%s", plan)
	for leg, pattern := range map[string]string{
		"結束時間在未來的那一段要以 ends_at > now 作為 Index Cond（不是 Filter）":                                     `restrictions_active_timed[^\n]*\n\s*Index Cond: [^\n]*ends_at > [^\n]*starts_at <= `,
		"沒有固定期間的那一段要走只含生效中列的 restrictions_active_open，以 starts_at <= now 作為 Index Cond（不是 Filter）": `restrictions_active_open[^\n]*\n\s*Index Cond: [^\n]*starts_at <= `,
	} {
		if !regexp.MustCompile(pattern).MatchString(plan) {
			t.Errorf("%s：\n%s", leg, plan)
		}
	}
	for _, gone := range []string{"measure_revisions", "measures_review"} {
		if strings.Contains(plan, gone) {
			t.Errorf("EffectiveRestrictionsAll 的計畫不得出現 %s（生效判斷只讀 restrictions）：\n%s", gone, plan)
		}
	}
	if m := regexp.MustCompile(`Filter: [^\n]*(ends_at|starts_at|lifted_at)`).FindString(plan); m != "" {
		t.Errorf("EffectiveRestrictionsAll 不得以 Filter 排除已結束或已撤銷的列（%s）：\n%s", m, plan)
	}
	for _, seq := range []string{"Seq Scan on restrictions", "Seq Scan on measures"} {
		if strings.Contains(plan, seq) {
			t.Errorf("EffectiveRestrictionsAll 不得掃描整張表（%s）：\n%s", seq, plan)
		}
	}

	all, err := q.EffectiveRestrictionsAll(ctx, f.now)
	must(t, err)
	if len(all) != timed+open {
		t.Fatalf("生效中的限制 %d 筆，預期 %d", len(all), timed+open)
	}
	byAccount, err := stint.EffectiveMany(ctx, q, suspended, f.now)
	must(t, err)
	perAccount := 0
	for _, s := range byAccount {
		perAccount += len(s.Restrictions)
	}
	if perAccount != len(all) {
		t.Fatalf("逐帳號的 EffectiveRestrictions 回傳 %d 筆，EffectiveRestrictionsAll 回傳 %d 筆：兩條路徑的定義要一致", perAccount, len(all))
	}
	if _, err := stint.Effective(ctx, q, suspended[0], f.now); err != nil {
		t.Fatal(err)
	}
	plan = f.explain(t, rec)
	t.Logf("EffectiveRestrictions（單一帳號）：\n%s", plan)
	if !strings.Contains(plan, "restrictions_account") {
		t.Errorf("單一帳號的 EffectiveRestrictions 要走 restrictions_account：\n%s", plan)
	}

	if _, err := q.AccountsWithSuspension(ctx, store.AccountsWithSuspensionParams{AfterAccountID: idfixture.Account(0), BatchSize: 100}); err != nil {
		t.Fatal(err)
	}
	plan = f.explain(t, rec)
	t.Logf("AccountsWithSuspension：\n%s", plan)
}

type shapedRestriction struct {
	name      string
	account   int
	warning   bool
	basis     string
	revoked   bool
	createdAt time.Time
	revisions []*time.Time
	want      bool
}

func TestEffectiveRestrictionsPerAccountAndAllAccountsAgreeOnADataset(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	now := f.now
	us := time.Microsecond
	at := func(d time.Duration) *time.Time { v := now.Add(d); return &v }
	vio, risk := "VIOLATION", "RISK"
	susp, warn := false, true
	past := now.Add(-48 * time.Hour)
	cases := []shapedRestriction{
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
	idList := make([]string, len(cases))
	for i := range cases {
		idList[i] = fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1)
	}
	for a := 1; a <= 14; a++ {
		_, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO seller.stores (store_id, store_code, account_id, store_name, currency, created_at, updated_at) VALUES (uuidv7(), $1, $2, 'x', 'TWD', $3, $3)`, 2900000000+a, idfixture.Account(int64(100000+a)), now)
		must(t, err)
	}
	for i, m := range cases {
		if m.warning {
			continue
		}
		r := Restriction{
			AccountID: idfixture.Account(int64(100000 + m.account)), SourceKind: RestrictionFromMeasure, SourceID: idList[i], Kind: RestrictionSuspended, AffectsIdentity: true,
			StartsAt: m.createdAt, EndsAt: m.revisions[len(m.revisions)-1], Basis: &m.basis,
		}
		if m.basis == risk {
			ground := "FRAUD"
			r.RiskGround = &ground
		}
		if m.revoked {
			lifted := now.Add(-time.Hour)
			r.LiftedAt = &lifted
		}
		must(t, f.module.ImposeRestriction(ctx, r))
	}

	var accounts []ids.AccountID
	for a := 1; a <= 14; a++ {
		accounts = append(accounts, idfixture.Account(int64(100000+a)))
	}
	q := store.New(f.db.Conn(ctx))
	perAccount := map[string]bool{}
	byAccount, err := stint.EffectiveMany(ctx, q, accounts, now)
	must(t, err)
	for _, s := range byAccount {
		for _, id := range s.IDs() {
			perAccount[id.String()] = true
		}
	}
	allAccounts := map[string]bool{}
	all, err := q.EffectiveRestrictionsAll(ctx, now)
	must(t, err)
	for _, r := range all {
		allAccounts[r.MeasureID.String()] = true
	}
	if len(all) != len(allAccounts) {
		t.Fatalf("EffectiveRestrictionsAll 回傳重複的措施：%d 列、%d 筆不同", len(all), len(allAccounts))
	}
	want := map[string]bool{}
	for i, m := range cases {
		if m.want {
			want[idList[i]] = true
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
	for name, got := range map[string]map[string]bool{"逐帳號 EffectiveRestrictions": perAccount, "EffectiveRestrictionsAll": allAccounts} {
		if !slices.Equal(keys(got), keys(want)) {
			t.Errorf("%s 的生效中集合與預期不同\n實際 %v\n預期 %v", name, labelled(cases, idList, got), labelled(cases, idList, want))
		}
	}
}

func labelled(cases []shapedRestriction, idList []string, set map[string]bool) []string {
	var out []string
	for i, c := range cases {
		if set[idList[i]] {
			out = append(out, c.name)
		}
	}
	return out
}
