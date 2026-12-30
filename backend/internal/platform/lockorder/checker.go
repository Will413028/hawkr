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
	if v.Held.Lock.IsHoldRegistry() && v.Then.Lock.IsHoldRegistry() {
		return fmt.Sprintf("同一交易先取保留登記的共享鎖又取獨占鎖：先取共享（%s，%s），再取獨占（%s，%s）；兩個這樣的交易會互相等待，規則見 preservation 規格 §3",
			v.Held.Statement, v.Held.Site, v.Then.Statement, v.Then.Site)
	}
	if v.Held.Lock.IsHoldRegistry() {
		return fmt.Sprintf("登記保留取得獨占鎖之後又等列鎖：先取 %s（%s，%s），再等 %s（%s，%s，%s）；規則見 backend/AGENTS.md 規則 4",
			qualified(v.Held.Lock), v.Held.Statement, v.Held.Site,
			qualified(v.Then.Lock), v.Then.Lock.Kind, v.Then.Statement, v.Then.Site)
	}
	order := "全域順序見 platform/lockorder.Modules（backend/AGENTS.md 規則 4）"
	if v.Held.Lock.Schema == v.Then.Lock.Schema {
		order = "模組內的表順序見 platform/lockorder.Tables"
	}
	return fmt.Sprintf("鎖順序倒退：先鎖 %s（%s，%s，%s），再等 %s（%s，%s，%s）；%s",
		qualified(v.Held.Lock), v.Held.Lock.Kind, v.Held.Statement, v.Held.Site,
		qualified(v.Then.Lock), v.Then.Lock.Kind, v.Then.Statement, v.Then.Site, order)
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

type tableState struct {
	top      Acquisition
	topIndex int
	locked   map[string]bool
}

type txState struct {
	registering *Acquisition
	clearing    *Acquisition

	top     Acquisition
	topRank int
	held    bool
	locked  map[int]bool
	tables  map[string]*tableState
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
		c.txs[key] = &txState{locked: map[int]bool{}, tables: map[string]*tableState{}, byTest: byTest, begin: begin}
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
	inserts, err := plainInserts(sql)
	if err != nil {
		c.mu.Lock()
		c.errs = append(c.errs, err)
		c.mu.Unlock()
		return
	}
	c.collect(st, sql, locks, inserts)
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
		if l.IsHoldRegistry() {
			switch {
			case l.Kind == KindAdvisoryShared && st.registering == nil && st.clearing == nil:
				st.clearing = &acq
			case l.Kind == KindAdvisory:
				if st.clearing != nil {
					c.record(Violation{Held: *st.clearing, Then: acq})
				}
				if st.registering == nil {
					st.registering = &acq
				}
			}
			c.mu.Unlock()
			continue
		}
		c.checkRegistering(st, acq)
		if st.held && rank < st.topRank && l.Waits && !st.locked[rank] {
			c.record(Violation{Held: st.top, Then: acq})
		}
		c.observeTable(st, acq, l.Waits)
		if l.Waits {
			st.locked[rank] = true
		}
		if !st.held || rank > st.topRank {
			st.top, st.topRank, st.held = acq, rank, true
		}
		c.mu.Unlock()
	}
	for _, l := range inserts {
		if _, ok := tablePositions[l.Schema][l.Table]; !ok {
			continue
		}
		if site == "" {
			site = callSite()
		}
		acq := Acquisition{Lock: l, Statement: statementName(sql), Site: site}
		c.mu.Lock()
		c.checkRegistering(st, acq)
		c.observeTable(st, acq, l.Waits)
		c.mu.Unlock()
	}
}

func (c *Checker) checkRegistering(st *txState, acq Acquisition) {
	if st.registering != nil && acq.Lock.Waits && acq.Lock.Schema != HoldRegistrySchema {
		c.record(Violation{Held: *st.registering, Then: acq})
	}
}

func (c *Checker) observeTable(st *txState, acq Acquisition, waits bool) {
	index, ok := tablePositions[acq.Lock.Schema][acq.Lock.Table]
	if !ok {
		return
	}
	held := st.tables[acq.Lock.Schema]
	if held != nil && waits && index < held.topIndex && !held.locked[acq.Lock.Table] {
		c.record(Violation{Held: held.top, Then: acq})
	}
	c.raiseTable(st, acq)
	if waits {
		st.tables[acq.Lock.Schema].locked[acq.Lock.Table] = true
	}
}

func (c *Checker) raiseTable(st *txState, acq Acquisition) {
	index := tablePositions[acq.Lock.Schema][acq.Lock.Table]
	held := st.tables[acq.Lock.Schema]
	if held == nil {
		held = &tableState{top: acq, topIndex: index, locked: map[string]bool{}}
		st.tables[acq.Lock.Schema] = held
		return
	}
	if index > held.topIndex {
		held.top, held.topIndex = acq, index
	}
}

func (c *Checker) collect(st *txState, sql string, locks, inserts []Lock) {
	if c.summary == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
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
