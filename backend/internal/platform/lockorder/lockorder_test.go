package lockorder

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestClassifyFindsRowLocksOnExistingRows(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		sql  string
		want []Lock
	}{
		{"select for update", "SELECT 1 FROM seller.stores WHERE store_id = $1 FOR UPDATE",
			[]Lock{{"seller", "stores", "FOR UPDATE", true}}},
		{"for share with join locks every table in from", "SELECT 1 FROM seller.stores s JOIN seller.measures m ON m.store_id = s.store_id FOR SHARE",
			[]Lock{{"seller", "stores", "FOR SHARE", true}, {"seller", "measures", "FOR SHARE", true}}},
		{"of alias locks only the named table", "SELECT 1 FROM seller.stores s JOIN seller.measures m ON m.store_id = s.store_id FOR NO KEY UPDATE OF m",
			[]Lock{{"seller", "measures", "FOR NO KEY UPDATE", true}}},
		{"skip locked does not wait", "SELECT 1 FROM identity.accounts FOR KEY SHARE SKIP LOCKED",
			[]Lock{{"identity", "accounts", "FOR KEY SHARE", false}}},
		{"nowait does not wait", "SELECT 1 FROM identity.accounts FOR UPDATE NOWAIT",
			[]Lock{{"identity", "accounts", "FOR UPDATE", false}}},
		{"update", "-- name: SetX :exec\nUPDATE buyer.buyers SET x = 1 WHERE buyer_id = $1",
			[]Lock{{"buyer", "buyers", "UPDATE", true}}},
		{"delete inside a cte", "WITH d AS (DELETE FROM social.posts WHERE id = $1 RETURNING id) SELECT count(*) FROM d",
			[]Lock{{"social", "posts", "DELETE", true}}},
		{"upsert", "INSERT INTO seller.payout_capabilities (store_id) VALUES ($1) ON CONFLICT (store_id) DO UPDATE SET updated_at = $2",
			[]Lock{{"seller", "payout_capabilities", "INSERT ON CONFLICT DO UPDATE", true}}},
		{"locking subselect", "UPDATE social.posts SET hidden = true WHERE id IN (SELECT id FROM social.posts WHERE author = $1 FOR UPDATE)",
			[]Lock{{"social", "posts", "UPDATE", true}, {"social", "posts", "FOR UPDATE", true}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, err := Classify(c.sql)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(sorted(got), sorted(c.want)) {
				t.Fatalf("Classify = %+v，預期 %+v", got, c.want)
			}
		})
	}
}

func TestClassifyIgnoresStatementsThatDoNotLockExistingRows(t *testing.T) {
	t.Parallel()
	for _, sql := range []string{
		"SELECT * FROM seller.stores WHERE store_id = $1",
		"INSERT INTO seller.reports (id) VALUES ($1)",
		"INSERT INTO seller.reports (id) VALUES ($1) ON CONFLICT DO NOTHING",
		"SELECT pg_advisory_xact_lock(hashtextextended('catalog.example', 0))",
		"WITH s AS (SELECT * FROM seller.stores) SELECT * FROM s FOR UPDATE OF s",
	} {
		got, err := Classify(sql)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 0 {
			t.Errorf("Classify(%q) = %+v，預期沒有列鎖", sql, got)
		}
	}
}

func TestCheckerFlagsWaitingForALowerModuleAfterLockingAHigherOne(t *testing.T) {
	t.Parallel()
	c := NewChecker()
	conn := new(int)
	c.observe(conn, "begin")
	c.observe(conn, "-- name: LockStore :one\nSELECT 1 FROM seller.stores WHERE store_id = $1 FOR UPDATE")
	c.observe(conn, "-- name: SuspendAccount :exec\nUPDATE identity.accounts SET suspended_at = $2 WHERE account_id = $1")
	c.observe(conn, "commit")

	vs := c.Violations()
	if len(vs) != 1 {
		t.Fatalf("violations = %v，預期一筆", vs)
	}
	v := vs[0]
	if v.Held.Statement != "LockStore" || v.Then.Statement != "SuspendAccount" || v.Held.Lock.Schema != "seller" || v.Then.Lock.Schema != "identity" {
		t.Fatalf("violation = %+v", v)
	}
	if !strings.Contains(v.String(), "seller.stores") || !strings.Contains(v.String(), "identity.accounts") {
		t.Fatalf("String() = %q", v.String())
	}
}

func TestCheckerAcceptsBottomUpOrderAndIgnoresStatementsOutsideTransactions(t *testing.T) {
	t.Parallel()
	c := NewChecker()
	a, b := new(int), new(int)
	c.observe(a, "begin")
	c.observe(a, "SELECT 1 FROM identity.accounts FOR UPDATE")
	c.observe(a, "UPDATE buyer.buyers SET x = 1")
	c.observe(a, "UPDATE seller.stores SET x = 1")
	c.observe(a, "UPDATE social.posts SET x = 1")
	c.observe(a, "UPDATE social.posts SET y = 1")
	c.observe(a, "commit")

	c.observe(b, "UPDATE social.posts SET x = 1")
	c.observe(b, "UPDATE identity.accounts SET x = 1")

	c.observe(a, "begin")
	c.observe(a, "UPDATE identity.accounts SET x = 1")
	c.observe(a, "rollback")

	if vs := c.Violations(); len(vs) != 0 {
		t.Fatalf("violations = %v，預期沒有", vs)
	}
}

func TestCheckerAllowsReturningToAModuleLockedEarlierInTheSameTransaction(t *testing.T) {
	t.Parallel()
	c := NewChecker()
	conn := new(int)
	c.observe(conn, "begin")
	c.observe(conn, "-- name: LockLiveAccount :one\nSELECT 1 FROM identity.accounts WHERE account_id = $1 FOR UPDATE")
	c.observe(conn, "-- name: LockAccountStores :many\nSELECT 1 FROM seller.stores WHERE account_id = $1 FOR UPDATE")
	c.observe(conn, "-- name: RevokeAccountRole :exec\nDELETE FROM identity.account_roles WHERE account_id = $1")
	c.observe(conn, "-- name: ClearVisit :exec\nDELETE FROM buyer.visit_history WHERE buyer_id = $1")
	c.observe(conn, "-- name: LockBuyer :one\nSELECT 1 FROM buyer.buyers WHERE buyer_id = $1 FOR UPDATE")
	c.observe(conn, "commit")

	vs := c.Violations()
	if len(vs) != 1 || vs[0].Then.Statement != "ClearVisit" || vs[0].Held.Statement != "LockAccountStores" {
		t.Fatalf("violations = %+v，預期只有 buyer 第一次被鎖的那一筆", vs)
	}
}

func TestCheckerFlagsOrchestratorRowLockedBeforeBuyerAndSeller(t *testing.T) {
	t.Parallel()
	c := NewChecker()
	conn := new(int)
	c.observe(conn, "begin")
	c.observe(conn, "-- name: LockLiveAccount :one\nSELECT 1 FROM identity.accounts WHERE account_id = $1 FOR UPDATE")
	c.observe(conn, "-- name: PendingRequest :one\nSELECT * FROM offboarding.deletion_requests WHERE account_id = $1 FOR UPDATE")
	c.observe(conn, "-- name: LockBuyer :one\nSELECT 1 FROM buyer.buyers WHERE buyer_id = $1 FOR UPDATE")
	c.observe(conn, "-- name: LockAccountStores :many\nSELECT 1 FROM seller.stores WHERE account_id = $1 FOR UPDATE")
	c.observe(conn, "commit")

	vs := c.Violations()
	if len(vs) != 2 || vs[0].Then.Lock.Schema != "buyer" || vs[1].Then.Lock.Schema != "seller" {
		t.Fatalf("violations = %+v，預期 buyer 與 seller 各一筆", vs)
	}
}

func TestCheckerIgnoresNonWaitingAcquisitionsAndUnknownSchemas(t *testing.T) {
	t.Parallel()
	c := NewChecker()
	conn := new(int)
	c.observe(conn, "begin")
	c.observe(conn, "UPDATE social.posts SET x = 1")
	c.observe(conn, "SELECT 1 FROM identity.accounts FOR UPDATE SKIP LOCKED")
	c.observe(conn, "UPDATE river.river_job SET state = 'available'")
	c.observe(conn, "commit")
	if vs := c.Violations(); len(vs) != 0 {
		t.Fatalf("violations = %v，預期沒有", vs)
	}
}

func TestCheckerRecordsEachViolationOnce(t *testing.T) {
	t.Parallel()
	c := NewChecker()
	conn := new(int)
	for range 3 {
		c.observe(conn, "begin")
		c.observe(conn, "UPDATE seller.stores SET x = 1")
		c.observe(conn, "UPDATE buyer.buyers SET x = 1")
		c.observe(conn, "commit")
	}
	if vs := c.Violations(); len(vs) != 1 {
		t.Fatalf("violations = %d 筆，預期同一組只記一次", len(vs))
	}
}

func TestCheckerReportsUnparsableSQLInsideTransactions(t *testing.T) {
	t.Parallel()
	c := NewChecker()
	conn := new(int)
	c.observe(conn, "begin")
	c.observe(conn, "UPDATE seller.stores SET")
	if len(c.Errors()) != 1 {
		t.Fatalf("Errors = %v，預期一筆", c.Errors())
	}
}

func TestEveryModuleAppearsOnce(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, m := range Modules {
		if seen[m] {
			t.Errorf("Modules 重複列出 %s", m)
		}
		seen[m] = true
	}
}

func sorted(ls []Lock) []Lock {
	out := slices.Clone(ls)
	slices.SortFunc(out, func(a, b Lock) int {
		return strings.Compare(a.Schema+"."+a.Table+" "+a.Kind, b.Schema+"."+b.Table+" "+b.Kind)
	})
	return out
}

var _ pgx.BatchTracer = (*Checker)(nil)

func TestCheckerClassifiesEveryStatementOfABatch(t *testing.T) {
	t.Parallel()
	c := NewChecker()
	conn := new(pgx.Conn)
	ctx := context.Background()
	c.TraceQueryStart(ctx, conn, pgx.TraceQueryStartData{SQL: "begin"})

	b := &pgx.Batch{}
	b.Queue("-- name: LockStore :one\nSELECT 1 FROM seller.stores WHERE store_id = $1 FOR UPDATE", 1)
	b.Queue("-- name: SuspendAccount :exec\nUPDATE identity.accounts SET suspended_at = $2 WHERE account_id = $1", 1, 2)
	c.TraceBatchStart(ctx, conn, pgx.TraceBatchStartData{Batch: b})
	for _, q := range b.QueuedQueries {
		c.TraceBatchQuery(ctx, conn, pgx.TraceBatchQueryData{SQL: q.SQL})
	}
	c.TraceBatchEnd(ctx, conn, pgx.TraceBatchEndData{})
	c.TraceQueryStart(ctx, conn, pgx.TraceQueryStartData{SQL: "commit"})

	vs := c.Violations()
	if len(vs) != 1 {
		t.Fatalf("violations = %v，預期一筆（batch 裡的語句要和單句一樣分類，而且每句只算一次）", vs)
	}
	if vs[0].Held.Statement != "LockStore" || vs[0].Then.Statement != "SuspendAccount" {
		t.Fatalf("violation = %v", vs[0])
	}
}

func TestCheckerBatchOutsideATransactionIsNotChecked(t *testing.T) {
	t.Parallel()
	c := NewChecker()
	b := &pgx.Batch{}
	b.Queue("SELECT 1 FROM seller.stores FOR UPDATE")
	b.Queue("SELECT 1 FROM identity.accounts FOR UPDATE")
	c.TraceBatchStart(context.Background(), new(pgx.Conn), pgx.TraceBatchStartData{Batch: b})
	if vs := c.Violations(); len(vs) != 0 {
		t.Fatalf("violations = %v", vs)
	}
}

func TestCheckerBatchReportsUnparsableSQL(t *testing.T) {
	t.Parallel()
	c := NewChecker()
	conn := new(pgx.Conn)
	ctx := context.Background()
	c.TraceQueryStart(ctx, conn, pgx.TraceQueryStartData{SQL: "begin"})
	b := &pgx.Batch{}
	b.Queue("SELEKT nonsense")
	c.TraceBatchStart(ctx, conn, pgx.TraceBatchStartData{Batch: b})
	if len(c.Errors()) != 1 {
		t.Fatalf("errors = %v，預期一筆", c.Errors())
	}
}

func TestCheckerDoesNotTraceCopyFrom(t *testing.T) {
	t.Parallel()
	var tracer any = NewChecker()
	if _, ok := tracer.(pgx.CopyFromTracer); ok {
		t.Fatal("Checker 不該實作 pgx.CopyFromTracer：COPY 只新增列，不是列鎖")
	}
}

func TestCheckerSkipLockedOnALowerModuleDoesNotHideALaterWaitingLock(t *testing.T) {
	t.Parallel()
	c := NewChecker()
	conn := new(int)
	c.observe(conn, "begin")
	c.observe(conn, "UPDATE social.posts SET x = 1")
	c.observe(conn, "SELECT 1 FROM identity.accounts FOR UPDATE SKIP LOCKED")
	c.observe(conn, "SELECT 1 FROM identity.accounts FOR UPDATE")
	c.observe(conn, "commit")
	if vs := c.Violations(); len(vs) != 1 {
		t.Fatalf("violations = %+v，預期等待的那一句報一筆", vs)
	}
}

func TestClassifyOrderIsDeterministicAcrossSiblingClauses(t *testing.T) {
	t.Parallel()
	const base = "WITH d AS (DELETE FROM buyer.buyers WHERE id = $1 RETURNING id) " +
		"SELECT 1 FROM (SELECT 1 FROM identity.accounts FOR UPDATE) a WHERE EXISTS (SELECT 1 FROM seller.stores FOR UPDATE)"
	want := []Lock{{"identity", "accounts", "FOR UPDATE", true}, {"seller", "stores", "FOR UPDATE", true}, {"buyer", "buyers", "DELETE", true}}
	for i := range 200 {
		got, err := Classify(base + strings.Repeat(" ", i+1))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("第 %d 次 Classify = %+v，預期固定順序 %+v", i, got, want)
		}
	}
}

func TestClassifyLocksOnlyTheRelationsOfFromItems(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		sql  string
		want []Lock
	}{
		{"sublink in join on", "SELECT 1 FROM seller.stores s JOIN seller.measures m ON m.id IN (SELECT id FROM buyer.buyers) FOR UPDATE",
			[]Lock{{"seller", "stores", "FOR UPDATE", true}, {"seller", "measures", "FOR UPDATE", true}}},
		{"function argument sublink", "SELECT 1 FROM seller.stores s, generate_series(1, (SELECT count(*) FROM buyer.buyers)) g FOR UPDATE",
			[]Lock{{"seller", "stores", "FOR UPDATE", true}}},
		{"from subquery is locked", "SELECT 1 FROM seller.stores s, (SELECT id FROM buyer.buyers) x FOR UPDATE",
			[]Lock{{"seller", "stores", "FOR UPDATE", true}, {"buyer", "buyers", "FOR UPDATE", true}}},
		{"lateral subselect is locked", "SELECT 1 FROM seller.stores s, LATERAL (SELECT 1 FROM buyer.buyers b WHERE b.id = s.id) x FOR UPDATE",
			[]Lock{{"seller", "stores", "FOR UPDATE", true}, {"buyer", "buyers", "FOR UPDATE", true}}},
		{"sublink inside a from subquery is not locked", "SELECT 1 FROM (SELECT 1 FROM seller.stores WHERE id IN (SELECT id FROM buyer.buyers)) x FOR UPDATE",
			[]Lock{{"seller", "stores", "FOR UPDATE", true}}},
		{"nested from subquery", "SELECT 1 FROM (SELECT 1 FROM (SELECT 1 FROM buyer.buyers) y) x FOR SHARE",
			[]Lock{{"buyer", "buyers", "FOR SHARE", true}}},
		{"of names a subquery alias", "SELECT 1 FROM seller.stores s, (SELECT 1 FROM buyer.buyers b JOIN buyer.profiles p ON p.id = b.id) x FOR UPDATE OF x",
			[]Lock{{"buyer", "buyers", "FOR UPDATE", true}, {"buyer", "profiles", "FOR UPDATE", true}}},
		{"of names a base relation next to a subquery", "SELECT 1 FROM seller.stores s, (SELECT 1 FROM buyer.buyers) x FOR UPDATE OF s",
			[]Lock{{"seller", "stores", "FOR UPDATE", true}}},
		{"nested join", "SELECT 1 FROM seller.stores s JOIN (seller.measures m JOIN seller.reports r ON r.id = m.id) ON m.id = s.id FOR SHARE",
			[]Lock{{"seller", "stores", "FOR SHARE", true}, {"seller", "measures", "FOR SHARE", true}, {"seller", "reports", "FOR SHARE", true}}},
		{"union subquery in from collects both branches", "SELECT 1 FROM (SELECT id FROM seller.stores UNION SELECT id FROM buyer.buyers) s FOR UPDATE",
			[]Lock{{"seller", "stores", "FOR UPDATE", true}, {"buyer", "buyers", "FOR UPDATE", true}}},
		{"nested union subquery", "SELECT 1 FROM (SELECT id FROM seller.stores UNION SELECT id FROM buyer.buyers UNION ALL SELECT id FROM seller.reports) s FOR SHARE",
			[]Lock{{"seller", "stores", "FOR SHARE", true}, {"buyer", "buyers", "FOR SHARE", true}, {"seller", "reports", "FOR SHARE", true}}},
		{"branch level lock in a union", "(SELECT id FROM seller.stores FOR UPDATE) UNION ALL (SELECT id FROM buyer.buyers)",
			[]Lock{{"seller", "stores", "FOR UPDATE", true}}},
		{"branch locks on both sides of a nested union", "(SELECT id FROM seller.stores FOR UPDATE) UNION ALL ((SELECT id FROM buyer.buyers FOR SHARE) UNION (SELECT id FROM seller.reports))",
			[]Lock{{"seller", "stores", "FOR UPDATE", true}, {"buyer", "buyers", "FOR SHARE", true}}},
		{"of does not match a name inside a subselect", "SELECT 1 FROM seller.stores JOIN LATERAL (SELECT 1 FROM buyer.stores) x ON true FOR UPDATE OF stores",
			[]Lock{{"seller", "stores", "FOR UPDATE", true}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, err := Classify(c.sql)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(sorted(got), sorted(c.want)) {
				t.Fatalf("Classify = %+v，預期 %+v", got, c.want)
			}
		})
	}
}

func TestCheckerFlagsOwnerGuardAfterConsumerRowLock(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, guard, schema string
	}{
		{"buyer", "-- name: LockBuyerShared :one\nSELECT * FROM buyer.buyers WHERE buyer_id = $1 FOR KEY SHARE", "buyer"},
		{"seller", "-- name: LockStoreKeyShare :one\nSELECT * FROM seller.stores WHERE store_id = $1 FOR KEY SHARE", "seller"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			k := NewChecker()
			conn := new(int)
			k.observe(conn, "begin")
			k.observe(conn, "-- name: UpdateConversation :exec\nUPDATE im.conversations SET x = 1 WHERE id = $1")
			k.observe(conn, c.guard)
			k.observe(conn, "commit")

			vs := k.Violations()
			if len(vs) != 1 {
				t.Fatalf("violations = %v，預期一筆", vs)
			}
			v := vs[0]
			if v.Held.Lock.Schema != "im" || v.Then.Lock.Schema != c.schema || v.Then.Lock.Kind != "FOR KEY SHARE" {
				t.Fatalf("violation = %+v", v)
			}
		})
	}
}

func TestCheckerReportsADeadlockEvenWhenTheCallerRetriesIt(t *testing.T) {
	t.Parallel()
	deadlock := fmt.Errorf("query：%w", &pgconn.PgError{Code: "40P01", Routine: "DeadLockReport"})
	injected := &pgconn.PgError{Code: "40P01", Routine: "exec_stmt_raise"}
	for name, end := range map[string]func(*Checker, error){
		"query": func(c *Checker, err error) { c.TraceQueryEnd(t.Context(), nil, pgx.TraceQueryEndData{Err: err}) },
		"batch": func(c *Checker, err error) { c.TraceBatchQuery(t.Context(), nil, pgx.TraceBatchQueryData{Err: err}) },
	} {
		c := NewChecker()
		end(c, nil)
		end(c, injected)
		if errs := c.Errors(); len(errs) != 0 {
			t.Errorf("%s: errors = %v，注入的錯誤不是死結", name, errs)
		}
		end(c, deadlock)
		if errs := c.Errors(); len(errs) != 1 {
			t.Errorf("%s: errors = %v，預期一筆死結", name, errs)
		}
	}
}

func runTx(statements ...string) *Checker {
	c := NewChecker()
	conn := new(int)
	c.observe(conn, "begin")
	for _, s := range statements {
		c.observe(conn, s)
	}
	c.observe(conn, "commit")
	return c
}

const (
	lockCaseSQL    = "-- name: LockCase :one\nSELECT 1 FROM moderation.cases WHERE id = $1 FOR UPDATE"
	lockReportSQL  = "-- name: LockReport :one\nSELECT 1 FROM moderation.reports WHERE id = $1 FOR UPDATE"
	lockMeasureSQL = "-- name: TouchMeasure :exec\nUPDATE moderation.measures SET version = version + 1 WHERE id = $1"
)

func TestCheckerAcceptsTheDeclaredTableOrderAndRepeatedLocks(t *testing.T) {
	t.Parallel()
	c := runTx(lockCaseSQL, lockReportSQL, lockMeasureSQL, lockMeasureSQL, lockCaseSQL,
		"UPDATE moderation.measure_requests SET state = $1")
	if vs := c.Violations(); len(vs) != 0 {
		t.Fatalf("violations = %v，預期沒有", vs)
	}
	if errs := c.Errors(); len(errs) != 0 {
		t.Fatalf("errors = %v", errs)
	}
}

func TestCheckerFlagsATableLockedAfterALaterOneOfTheSameModule(t *testing.T) {
	t.Parallel()
	vs := runTx(lockMeasureSQL, lockCaseSQL).Violations()
	if len(vs) != 1 {
		t.Fatalf("violations = %v，預期一筆", vs)
	}
	v := vs[0]
	if v.Held.Statement != "TouchMeasure" || v.Then.Statement != "LockCase" || !strings.Contains(v.String(), "lockorder.Tables") {
		t.Fatalf("violation = %s", v)
	}
}

func TestCheckerCountsAPlainInsertAsHeldButNotAsWaiting(t *testing.T) {
	t.Parallel()
	const insertMeasure = "-- name: InsertMeasure :exec\nINSERT INTO moderation.measures (id) VALUES ($1)"
	if vs := runTx(insertMeasure, lockCaseSQL).Violations(); len(vs) != 1 || vs[0].Held.Statement != "InsertMeasure" {
		t.Fatalf("violations = %v，預期插入措施之後鎖案件被抓", vs)
	}
	if vs := runTx(lockMeasureSQL, "INSERT INTO moderation.cases (id) VALUES ($1)").Violations(); len(vs) != 0 {
		t.Fatalf("violations = %v，插入本身不等鎖", vs)
	}
}

func TestCheckerIgnoresTableOrderWhereNothingIsDeclared(t *testing.T) {
	t.Parallel()
	for name, statements := range map[string][]string{
		"沒宣告的 schema": {"UPDATE seller.stores SET x = 1", "UPDATE seller.restrictions SET x = 1", "UPDATE seller.stores SET x = 1"},
		"沒宣告的表":       {lockMeasureSQL, "UPDATE moderation.scratch SET x = 1"},
		"沒宣告的表在前":     {"UPDATE moderation.scratch SET x = 1", lockCaseSQL},
		"不等鎖的取法":      {lockMeasureSQL, "SELECT 1 FROM moderation.cases FOR UPDATE SKIP LOCKED"},
	} {
		if vs := runTx(statements...).Violations(); len(vs) != 0 {
			t.Errorf("%s：violations = %v，預期沒有", name, vs)
		}
	}
}

func TestCheckerOrdersSkippedConflictsWithinAModuleOnly(t *testing.T) {
	t.Parallel()
	insertCase := "-- name: InsertCase :one\nINSERT INTO moderation.cases (id) VALUES ($1) ON CONFLICT DO NOTHING"
	vs := runTx(lockMeasureSQL, insertCase).Violations()
	if len(vs) != 1 || vs[0].Then.Statement != "InsertCase" {
		t.Fatalf("模組內：violations = %v，預期一筆", vs)
	}
	claimUpload := "-- name: ClaimUpload :one\nINSERT INTO media.upload_claims (upload_id) VALUES ($1) ON CONFLICT DO NOTHING"
	lockAccount := "-- name: LockAccount :one\nSELECT 1 FROM identity.accounts WHERE account_id = $1 FOR UPDATE"
	if vs := runTx(lockCaseSQL, claimUpload).Violations(); len(vs) != 0 {
		t.Fatalf("跨模組等自己的鍵：violations = %v", vs)
	}
	if vs := runTx(claimUpload, lockAccount).Violations(); len(vs) != 0 {
		t.Fatalf("跨模組先持有自己的鍵：violations = %v", vs)
	}
}

const (
	registryExclusiveSQL = "-- name: LockRegistryExclusive :exec\nSELECT pg_advisory_xact_lock(hashtextextended('preservation.hold_registry', 0))"
	registrySharedSQL    = "-- name: LockRegistryShared :exec\nSELECT pg_advisory_xact_lock_shared(hashtextextended('preservation.hold_registry', 0))"
	lockAccountSQL       = "-- name: LockAccount :one\nSELECT 1 FROM identity.accounts WHERE id = $1 FOR UPDATE"
)

func TestClassifyRecognisesOnlyTheHoldRegistryAdvisoryLock(t *testing.T) {
	t.Parallel()
	for sql, want := range map[string][]Lock{
		registryExclusiveSQL: {{Schema: "preservation", Table: "hold_registry", Kind: KindAdvisory, Waits: true}},
		registrySharedSQL:    {{Schema: "preservation", Table: "hold_registry", Kind: KindAdvisoryShared, Waits: true}},
		"SELECT pg_advisory_xact_lock(hashtextextended('catalog.example', 0))":                nil,
		"SELECT pg_advisory_xact_lock(7)":                                                     nil,
		"SELECT pg_try_advisory_xact_lock(hashtextextended('preservation.hold_registry', 0))": nil,
	} {
		got, err := Classify(sql)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, want) {
			t.Errorf("Classify(%q) = %+v，預期 %+v", sql, got, want)
		}
	}
}

func TestCheckerFlagsARowLockWaitedForAfterTheExclusiveRegistryLock(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		statements []string
		then       string
	}{
		"再鎖同一張已鎖過的表": {[]string{lockAccountSQL, registryExclusiveSQL, lockAccountSQL}, "LockAccount"},
		"更高層模組的列":    {[]string{registryExclusiveSQL, lockCaseSQL}, "LockCase"},
		"等衝突列的插入":    {[]string{registryExclusiveSQL, "-- name: InsertCase :one\nINSERT INTO moderation.cases (id) VALUES ($1) ON CONFLICT DO NOTHING"}, "InsertCase"},
	} {
		vs := runTx(c.statements...).Violations()
		if len(vs) != 1 || !vs[0].Held.Lock.IsHoldRegistry() || vs[0].Then.Statement != c.then || !strings.Contains(vs[0].String(), "獨占鎖之後") {
			t.Errorf("%s：violations = %v，預期一筆", name, vs)
		}
	}
}

func TestCheckerAllowsTheRegistryLockBeforeRowLocksOnlyWhenShared(t *testing.T) {
	t.Parallel()
	const writeHold = "-- name: SetHoldUntil :exec\nUPDATE preservation.holds SET until = $1"
	for name, statements := range map[string][]string{
		"清除端取共享後鎖業務列":  {registrySharedSQL, lockAccountSQL, lockCaseSQL},
		"業務列之後取獨占再寫保留": {lockAccountSQL, registryExclusiveSQL, writeHold, registryExclusiveSQL, writeHold},
		"取獨占後不等的取法":    {registryExclusiveSQL, "SELECT 1 FROM moderation.cases FOR UPDATE SKIP LOCKED"},
	} {
		if vs := runTx(statements...).Violations(); len(vs) != 0 {
			t.Errorf("%s：violations = %v，預期沒有", name, vs)
		}
	}
}

func TestCheckerFlagsUpgradingTheRegistryLockFromSharedToExclusive(t *testing.T) {
	t.Parallel()
	vs := runTx(registrySharedSQL, lockAccountSQL, registryExclusiveSQL).Violations()
	if len(vs) != 1 || vs[0].Held.Lock.Kind != KindAdvisoryShared || vs[0].Then.Lock.Kind != KindAdvisory {
		t.Fatalf("violations = %v，預期一筆共享升級獨占", vs)
	}
	if vs := runTx(registryExclusiveSQL, registrySharedSQL).Violations(); len(vs) != 0 {
		t.Errorf("先取獨占再取共享：violations = %v，預期沒有", vs)
	}
}
