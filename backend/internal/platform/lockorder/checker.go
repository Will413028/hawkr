package lockorder

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Acquisition struct {
	Lock      Lock
	Statement string
	Site      string
}

type Violation struct {
	Held Acquisition
	Then Acquisition
}

func (v Violation) String() string {
	return fmt.Sprintf("鎖順序倒退：先鎖 %s（%s，%s，%s），再等 %s（%s，%s，%s）；全域順序見 platform/lockorder.Modules（backend/AGENTS.md 規則 4）",
		qualified(v.Held.Lock), v.Held.Lock.Kind, v.Held.Statement, v.Held.Site,
		qualified(v.Then.Lock), v.Then.Lock.Kind, v.Then.Statement, v.Then.Site)
}

func qualified(l Lock) string { return l.Schema + "." + l.Table }

const deadlockRoutine = "DeadLockReport"

type Checker struct {
	mu         sync.Mutex
	txs        map[any]*txState
	violations []Violation
	seen       map[string]bool
	errs       []error
	summary    *summaryWriter
}

type txState struct {
	top     Acquisition
	topRank int
	held    bool
	locked  map[int]bool
	byTest  bool
	begin   string
	locks   []TxTouch
	inserts []TxTouch
}

func NewChecker() *Checker {
	return &Checker{txs: map[any]*txState{}, seen: map[string]bool{}, summary: processSummary()}
}

func (c *Checker) TraceQueryStart(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	c.observe(conn, data.SQL)
	return ctx
}

func (c *Checker) TraceQueryEnd(_ context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	c.noteDeadlock(data.Err)
}

func (c *Checker) TraceBatchStart(ctx context.Context, conn *pgx.Conn, data pgx.TraceBatchStartData) context.Context {
	if data.Batch == nil {
		return ctx
	}
	for _, q := range data.Batch.QueuedQueries {
		c.observe(conn, q.SQL)
	}
	return ctx
}

func (c *Checker) TraceBatchQuery(_ context.Context, _ *pgx.Conn, data pgx.TraceBatchQueryData) {
	c.noteDeadlock(data.Err)
}

func (c *Checker) TraceBatchEnd(context.Context, *pgx.Conn, pgx.TraceBatchEndData) {}

func (c *Checker) noteDeadlock(err error) {
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Routine != deadlockRoutine {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.errs = append(c.errs, fmt.Errorf("發生死結（InTx 會自動重試，所以呼叫端看不到）：%w；%s", pg, pg.Detail))
}

func (c *Checker) Violations() []Violation {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Violation(nil), c.violations...)
}

func (c *Checker) Errors() []error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]error(nil), c.errs...)
}

func (c *Checker) observe(key any, sql string) {
	switch txBoundary(sql) {
	case "begin":
		begin := callSite()
		byTest := strings.Contains(begin, "_test.go:")
		c.mu.Lock()
		c.txs[key] = &txState{locked: map[int]bool{}, byTest: byTest, begin: begin}
		c.mu.Unlock()
		return
	case "end":
		c.finish(key, strings.ToLower(strings.TrimSpace(sql)))
		return
	}
	c.mu.Lock()
	st := c.txs[key]
	c.mu.Unlock()
	if st == nil || st.byTest {
		return
	}
	locks, err := Classify(sql)
	if err != nil {
		c.mu.Lock()
		c.errs = append(c.errs, err)
		c.mu.Unlock()
		return
	}
	c.collect(st, sql, locks)
	var site string
	for _, l := range locks {
		rank, ok := Rank(l.Schema)
		if !ok {
			continue
		}
		if site == "" {
			site = callSite()
		}
		acq := Acquisition{Lock: l, Statement: statementName(sql), Site: site}
		c.mu.Lock()
		if st.held && rank < st.topRank && l.Waits && !st.locked[rank] {
			c.record(Violation{Held: st.top, Then: acq})
		}
		if l.Waits {
			st.locked[rank] = true
		}
		if !st.held || rank > st.topRank {
			st.top, st.topRank, st.held = acq, rank, true
		}
		c.mu.Unlock()
	}
}

func (c *Checker) collect(st *txState, sql string, locks []Lock) {
	if c.summary == nil {
		return
	}
	inserts, err := plainInserts(sql)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		c.errs = append(c.errs, err)
		return
	}
	for _, l := range locks {
		st.locks = addTouch(st.locks, l, sql)
	}
	for _, l := range inserts {
		st.inserts = addTouch(st.inserts, l, sql)
	}
}

func (c *Checker) finish(key any, outcome string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	st := c.txs[key]
	delete(c.txs, key)
	if c.summary == nil || st == nil || st.byTest || len(st.locks)+len(st.inserts) == 0 {
		return
	}
	if err := c.summary.write(txSummary{Begin: st.begin, Outcome: outcome, Locks: st.locks, Inserts: st.inserts}); err != nil {
		c.errs = append(c.errs, err)
	}
}

func (c *Checker) record(v Violation) {
	k := v.Held.Statement + "\x00" + v.Held.Site + "\x00" + v.Then.Statement + "\x00" + v.Then.Site
	if c.seen[k] {
		return
	}
	c.seen[k] = true
	c.violations = append(c.violations, v)
}

func txBoundary(sql string) string {
	s := strings.ToLower(strings.TrimSpace(sql))
	switch {
	case s == "begin" || strings.HasPrefix(s, "begin "):
		return "begin"
	case s == "commit" || s == "rollback":
		return "end"
	}
	return ""
}

func statementName(sql string) string {
	s := strings.TrimSpace(sql)
	if rest, ok := strings.CutPrefix(s, "-- name: "); ok {
		if name, _, ok := strings.Cut(rest, " "); ok {
			return name
		}
	}
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 80 {
		s = s[:80] + "…"
	}
	return s
}

const modulePath = "github.com/Will413028/hawkr/backend/"

var skipFrames = []string{
	modulePath + "internal/platform/",
	"github.com/jackc/",
	"/internal/store.",
	"/jet/",
}

func callSite() string {
	pcs := make([]uintptr, 64)
	n := runtime.Callers(3, pcs)
	frames := runtime.CallersFrames(pcs[:n])
	for {
		f, more := frames.Next()
		if strings.HasPrefix(f.Function, modulePath) && !skipped(f.Function) {
			file := f.File
			if i := strings.Index(file, "/backend/"); i >= 0 {
				file = file[i+len("/backend/"):]
			}
			return fmt.Sprintf("%s:%d", file, f.Line)
		}
		if !more {
			return ""
		}
	}
}

func skipped(fn string) bool {
	for _, s := range skipFrames {
		if strings.Contains(fn, s) {
			return true
		}
	}
	return false
}
