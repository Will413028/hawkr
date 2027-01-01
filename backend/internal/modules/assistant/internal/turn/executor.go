package turn

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"iter"
	"log/slog"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/adk/v2/agent"
	adkmodel "google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/platform"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/genai"

	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/buyeragent"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const (
	DefaultBufferCapacity = 4096

	DefaultRetention = 10 * time.Minute

	DefaultTimeout = 2 * time.Minute

	DefaultMaxConcurrentTurns = 2

	DefaultMaxSubmitsPerMinute = 10
	submitWindow               = time.Minute
	concurrentRetryAfter       = 5 * time.Second

	minBufferCapacity = 2
)

type Config struct {
	Sessions session.Service
	Model    adkmodel.LLM
	Orders   buyeragent.Orders

	Now            func() time.Time
	BufferCapacity int
	Retention      time.Duration
	Timeout        time.Duration

	MaxConcurrentTurns  int
	MaxSubmitsPerMinute int

	ToolObserver func(buyeragent.ToolCall)

	Logger *slog.Logger
}

type SubmitInput struct {
	BuyerID   ids.BuyerID
	Topic     model.Topic
	SessionID string
	Message   string
	ImageURL  string

	RequestID string
}

type Ref struct {
	TurnID    string
	SessionID string
}

type turnState struct {
	buyerID ids.BuyerID
	buf     *buffer
	stop    context.CancelFunc
}

type Executor struct {
	cfg Config

	base   context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu      sync.Mutex
	closed  bool
	turns   map[string]*turnState
	active  map[string]struct{}
	running map[ids.BuyerID]int
	recent  map[ids.BuyerID][]time.Time
	idem    map[string]*idemEntry
}

type idemEntry struct {
	hash  [sha256.Size]byte
	ready chan struct{}
	ok    bool
	ref   Ref
}

func New(cfg Config) *Executor {
	if cfg.Now == nil || cfg.Sessions == nil || cfg.Model == nil || cfg.Orders == nil || cfg.Logger == nil {
		panic("turn：Config 的 Now、Sessions、Model、Orders、Logger 都必填")
	}
	if cfg.BufferCapacity <= 0 {
		cfg.BufferCapacity = DefaultBufferCapacity
	}
	cfg.BufferCapacity = max(cfg.BufferCapacity, minBufferCapacity)
	if cfg.Retention <= 0 {
		cfg.Retention = DefaultRetention
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = DefaultTimeout
	}
	if cfg.MaxConcurrentTurns <= 0 {
		cfg.MaxConcurrentTurns = DefaultMaxConcurrentTurns
	}
	if cfg.MaxSubmitsPerMinute <= 0 {
		cfg.MaxSubmitsPerMinute = DefaultMaxSubmitsPerMinute
	}
	base, cancel := context.WithCancel(context.Background())
	return &Executor{cfg: cfg, base: base, cancel: cancel, turns: map[string]*turnState{}, active: map[string]struct{}{}, running: map[ids.BuyerID]int{}, recent: map[ids.BuyerID][]time.Time{}, idem: map[string]*idemEntry{}}
}

func (e *Executor) Shutdown(ctx context.Context) error {
	e.mu.Lock()
	e.closed = true
	e.mu.Unlock()
	e.cancel()
	done := make(chan struct{})
	go func() { e.wg.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func pruneBefore(ts []time.Time, cutoff time.Time) []time.Time {
	i := 0
	for i < len(ts) && ts[i].Before(cutoff) {
		i++
	}
	return ts[i:]
}

func (e *Executor) rateWaitLocked(buyerID ids.BuyerID, now time.Time) (time.Duration, bool) {
	ts := pruneBefore(e.recent[buyerID], now.Add(-submitWindow))
	e.recent[buyerID] = ts
	if len(ts) >= e.cfg.MaxSubmitsPerMinute {
		return max(ts[0].Add(submitWindow).Sub(now), time.Second), true
	}
	return 0, false
}

func (e *Executor) admitLocked(buyerID ids.BuyerID, now time.Time) error {
	if wait, full := e.rateWaitLocked(buyerID, now); full {
		return &model.LimitError{Err: model.ErrRateLimited, RetryAfter: wait}
	}
	e.recent[buyerID] = append(e.recent[buyerID], now)
	return nil
}

func (e *Executor) unadmit(buyerID ids.BuyerID, at time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	ts := e.recent[buyerID]
	if i := slices.IndexFunc(ts, func(x time.Time) bool { return x.Equal(at) }); i >= 0 {
		e.recent[buyerID] = slices.Delete(ts, i, i+1)
	}
}

func guardKey(buyerID ids.BuyerID, sessionID string) string {
	return buyerID.String() + "/" + sessionID
}

func (e *Executor) sweepLocked(now time.Time) {
	for id, t := range e.turns {
		if end, ok := t.buf.endTime(); ok && now.Sub(end) > e.cfg.Retention {
			delete(e.turns, id)
		}
	}
	for b, ts := range e.recent {
		if len(pruneBefore(ts, now.Add(-submitWindow))) == 0 {
			delete(e.recent, b)
		}
	}
	for k, ent := range e.idem {
		if ent.ok && e.turns[ent.ref.TurnID] == nil {
			delete(e.idem, k)
		}
	}
}

func (e *Executor) register(ctx context.Context, buyerID ids.BuyerID) (string, *turnState) {
	t := &turnState{buyerID: buyerID, buf: newBuffer(e.cfg.BufferCapacity)}
	return e.install(ctx, t), t
}

func (e *Executor) install(ctx context.Context, t *turnState) string {
	id := platform.NewUUID(ctx)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.sweepLocked(e.cfg.Now())
	e.turns[id] = t
	return id
}

func (e *Executor) Submit(ctx context.Context, in SubmitInput) (Ref, error) {
	if _, ok := db.TxFrom(ctx); ok {
		return Ref{}, model.ErrOuterTx
	}
	if in.RequestID == "" {
		return e.submit(ctx, in)
	}
	key := in.BuyerID.String() + "/" + in.RequestID
	hash := inputHash(in)
	for {
		e.mu.Lock()
		e.sweepLocked(e.cfg.Now())
		ent, found := e.idem[key]
		if !found {
			ent = &idemEntry{hash: hash, ready: make(chan struct{})}
			e.idem[key] = ent
			e.mu.Unlock()
			return e.submitOwning(ctx, in, key, ent)
		}
		e.mu.Unlock()
		select {
		case <-ent.ready:
		case <-ctx.Done():
			return Ref{}, ctx.Err()
		}
		if ent.ok {
			if ent.hash != hash {
				return Ref{}, model.ErrIdempotencyMismatch
			}
			return ent.ref, nil
		}
	}
}

func (e *Executor) submitOwning(ctx context.Context, in SubmitInput, key string, ent *idemEntry) (ref Ref, err error) {
	succeeded := false
	defer func() {
		e.mu.Lock()
		if succeeded {
			ent.ref, ent.ok = ref, true
		} else {
			delete(e.idem, key)
		}
		close(ent.ready)
		e.mu.Unlock()
	}()
	ref, err = e.submit(ctx, in)
	succeeded = err == nil
	return ref, err
}

func inputHash(in SubmitInput) [sha256.Size]byte {
	h := sha256.New()
	write := func(s string) {
		var n [8]byte
		binary.BigEndian.PutUint64(n[:], uint64(len(s)))
		h.Write(n[:])
		h.Write([]byte(s))
	}
	write(strconv.Itoa(int(in.Topic)))
	write(in.SessionID)
	write(in.Message)
	write(in.ImageURL)
	var out [sha256.Size]byte
	copy(out[:], h.Sum(nil))
	return out
}

func (e *Executor) submit(ctx context.Context, in SubmitInput) (Ref, error) {
	if !in.Topic.Valid() {
		return Ref{}, model.ErrInvalidTopic
	}
	loc := uitext.LocaleFrom(ctx)

	if in.Topic == model.TopicReturnPolicy {
		e.mu.Lock()
		if e.closed {
			e.mu.Unlock()
			return Ref{}, model.ErrShuttingDown
		}
		at := e.cfg.Now()
		err := e.admitLocked(in.BuyerID, at)
		e.mu.Unlock()
		if err != nil {
			return Ref{}, err
		}
		ref, err := e.submitReturnPolicy(ctx, in, loc)
		if err != nil {
			e.unadmit(in.BuyerID, at)
		}
		return ref, err
	}

	message := in.Message
	if message == "" {
		return Ref{}, model.ErrMessageRequired
	}
	userID := in.BuyerID.String()

	sessionID := in.SessionID
	newSession := sessionID == ""
	if newSession {
		sessionID = platform.NewUUID(ctx)
	}
	key := guardKey(in.BuyerID, sessionID)
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return Ref{}, model.ErrShuttingDown
	}
	if _, busy := e.active[key]; busy {
		e.mu.Unlock()
		return Ref{}, model.ErrTurnInProgress
	}
	at := e.cfg.Now()
	wait, rateFull := e.rateWaitLocked(in.BuyerID, at)
	if e.running[in.BuyerID] >= e.cfg.MaxConcurrentTurns {
		e.mu.Unlock()
		return Ref{}, &model.LimitError{Err: model.ErrTooManyTurns, RetryAfter: max(concurrentRetryAfter, wait)}
	}
	if rateFull {
		e.mu.Unlock()
		return Ref{}, &model.LimitError{Err: model.ErrRateLimited, RetryAfter: wait}
	}
	e.recent[in.BuyerID] = append(e.recent[in.BuyerID], at)
	e.active[key] = struct{}{}
	e.running[in.BuyerID]++
	e.wg.Add(1)
	e.mu.Unlock()
	started := false
	defer func() {
		if !started {
			e.release(in.BuyerID, key)
			e.unadmit(in.BuyerID, at)
			e.wg.Done()
		}
	}()

	if newSession {
		if _, err := e.cfg.Sessions.Create(ctx, &session.CreateRequest{
			AppName:   buyeragent.AppName,
			UserID:    userID,
			SessionID: sessionID,
			State:     map[string]any{buyeragent.StateKeyBuyer: userID},
		}); err != nil {
			e.cfg.Logger.ErrorContext(ctx, "assistant.session_create_failed", "error", err)
			return Ref{}, fmt.Errorf("%w: %w", model.ErrSessionCreate, err)
		}
	} else if _, err := e.cfg.Sessions.Get(ctx, &session.GetRequest{AppName: buyeragent.AppName, UserID: userID, SessionID: sessionID}); err != nil {
		if errors.Is(err, session.ErrNotFound) {
			return Ref{}, model.ErrSessionNotFound
		}
		return Ref{}, fmt.Errorf("assistant：讀取 session：%w", err)
	}

	turnID, t := e.register(ctx, in.BuyerID)

	content := genai.NewContentFromText(message, genai.RoleUser)
	if in.ImageURL != "" {
		content.Parts = append(content.Parts, &genai.Part{FileData: &genai.FileData{FileURI: in.ImageURL}})
	}

	runCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), e.cfg.Timeout)
	stop := context.AfterFunc(e.base, cancel)
	e.mu.Lock()
	t.stop = cancel
	e.mu.Unlock()
	started = true
	go func() {
		defer e.wg.Done()
		defer cancel()
		defer stop()
		terminal := e.execute(runCtx, t, in, userID, sessionID, content, loc)
		if terminal.Kind == model.EventError {
			e.cfg.Logger.WarnContext(runCtx, "assistant.turn_failed", "turn_id", turnID, "failure", int(terminal.Failure))
		}
		e.release(in.BuyerID, key)
		t.buf.append(terminal, e.cfg.Now())
	}()
	return Ref{TurnID: turnID, SessionID: sessionID}, nil
}

func (e *Executor) Abort(buyerID ids.BuyerID, turnID string) {
	e.mu.Lock()
	t, ok := e.turns[turnID]
	var stop context.CancelFunc
	if ok && t.buyerID == buyerID {
		stop = t.stop
	}
	e.mu.Unlock()
	if stop != nil {
		stop()
	}
}

func (e *Executor) release(buyerID ids.BuyerID, key string) {
	e.mu.Lock()
	delete(e.active, key)
	if e.running[buyerID]--; e.running[buyerID] <= 0 {
		delete(e.running, buyerID)
	}
	e.mu.Unlock()
}

func (e *Executor) submitReturnPolicy(ctx context.Context, in SubmitInput, loc uitext.Locale) (Ref, error) {
	buf := newBuffer(e.cfg.BufferCapacity)
	if !writeReturnPolicy(buf, in.SessionID, loc, e.cfg.Now()) {
		return Ref{}, errors.New("assistant：退貨政策事件寫入緩衝失敗")
	}
	turnID := e.install(ctx, &turnState{buyerID: in.BuyerID, buf: buf})
	return Ref{TurnID: turnID, SessionID: in.SessionID}, nil
}

func writeReturnPolicy(buf *buffer, sessionID string, loc uitext.Locale, now time.Time) bool {
	body := text.ReturnPolicyTitle(loc).String() + "\n\n" + text.ReturnPolicyFacts(loc).String() + "\n\n" + text.ReturnPolicyClosing(loc).String()
	return buf.append(model.Event{Kind: model.EventText, Text: body}, now) && buf.append(model.Event{Kind: model.EventFinished, SessionID: sessionID}, now)
}

func (e *Executor) execute(ctx context.Context, t *turnState, in SubmitInput, userID, sessionID string, content *genai.Content, loc uitext.Locale) (terminal model.Event) {
	var sent strings.Builder
	fail := func() model.Event {
		if sent.Len() > 0 {
			return model.Event{Kind: model.EventError, Failure: model.FailureInterrupted}
		}
		return model.Event{Kind: model.EventError, Failure: model.FailureNoOutput}
	}
	defer func() {
		if r := recover(); r != nil {
			e.cfg.Logger.ErrorContext(ctx, "assistant.turn_panicked", "panic", r, "stack", string(debug.Stack()))
			terminal = fail()
		}
	}()

	ctx, stopRun := context.WithCancel(ctx)
	defer stopRun()
	var overflow atomic.Bool
	emit := func(ev model.Event) bool {
		if t.buf.append(ev, e.cfg.Now()) {
			return true
		}
		if overflow.CompareAndSwap(false, true) {
			e.cfg.Logger.WarnContext(ctx, "assistant.turn_event_limit_exceeded", "limit", e.cfg.BufferCapacity)
		}
		stopRun()
		return false
	}
	deps := buyeragent.Deps{
		Log:     e.cfg.Logger,
		Orders:  e.cfg.Orders,
		Model:   e.cfg.Model,
		BuyerID: in.BuyerID,
		Now:     e.cfg.Now,
		Locale:  loc,
		OnTool: func(c buyeragent.ToolCall) {
			if e.cfg.ToolObserver != nil {
				e.cfg.ToolObserver(c)
			}
			emit(model.Event{Kind: model.EventToolResult, Tool: c.Tool, ToolSucceeded: !c.Failed})
		},
	}
	var (
		ag  agent.Agent
		err error
	)
	switch in.Topic {
	case model.TopicOrders:
		ag, err = deps.OrdersSpecialist()
	case model.TopicTracking:
		ag, err = deps.TrackingSpecialist()
	case model.TopicChat:
		ag, err = deps.Coordinator()
	case model.TopicReturnPolicy:
		err = errors.New("退貨政策不經 agent")
	}
	if err != nil {
		e.cfg.Logger.ErrorContext(ctx, "assistant.agent_create_failed", "error", err)
		return fail()
	}
	r, err := runner.New(runner.Config{AppName: buyeragent.AppName, Agent: ag, SessionService: e.cfg.Sessions})
	if err != nil {
		e.cfg.Logger.ErrorContext(ctx, "assistant.runner_create_failed", "error", err)
		return fail()
	}

	finalSeen := false
	for ev, err := range r.Run(ctx, userID, sessionID, content, agent.RunConfig{StreamingMode: agent.StreamingModeSSE}) {
		if err != nil {
			e.cfg.Logger.WarnContext(ctx, "assistant.agent_run_failed", "error", err)
			return fail()
		}
		if ev == nil {
			continue
		}
		if ev.Author == ag.Name() && ev.IsFinalResponse() && ev.ErrorCode == "" {
			if ev.FinishReason != genai.FinishReasonStop {
				e.cfg.Logger.WarnContext(ctx, "assistant.unexpected_finish_reason", "finish_reason", string(ev.FinishReason))
				return fail()
			}
			finalSeen = true
		}
		if ev.Content == nil {
			continue
		}
		hasFuncResp := false
		for _, part := range ev.Content.Parts {
			if part.FunctionResponse != nil {
				hasFuncResp = true
			}
		}
		if hasFuncResp {
			sent.Reset()
		}
		if !ev.Partial && sent.Len() > 0 {
			var full strings.Builder
			for _, part := range ev.Content.Parts {
				if part.Thought {
					continue
				}
				full.WriteString(part.Text)
			}
			if tail, ok := strings.CutPrefix(full.String(), sent.String()); ok && tail != "" {
				emit(model.Event{Kind: model.EventText, Text: tail})
			}
			continue
		}
		for _, part := range ev.Content.Parts {
			if part.Thought {
				continue
			}
			if part.Text != "" {
				if emit(model.Event{Kind: model.EventText, Text: part.Text}) {
					sent.WriteString(part.Text)
				}
			}
		}
	}
	if overflow.Load() {
		e.cfg.Logger.WarnContext(ctx, "assistant.turn_failed_over_event_limit", "limit", e.cfg.BufferCapacity)
		return fail()
	}
	if !finalSeen {
		e.cfg.Logger.WarnContext(ctx, "assistant.final_response_missing", "error", ctx.Err())
		return fail()
	}
	return model.Event{Kind: model.EventFinished, SessionID: sessionID}
}

func (e *Executor) Watch(ctx context.Context, buyerID ids.BuyerID, turnID, cursor string) (iter.Seq2[model.Event, error], error) {
	e.mu.Lock()
	e.sweepLocked(e.cfg.Now())
	t, ok := e.turns[turnID]
	e.mu.Unlock()
	if !ok || t.buyerID != buyerID {
		return nil, model.ErrTurnNotFound
	}
	pos, err := t.buf.position(cursor)
	if err != nil {
		return nil, err
	}
	return func(yield func(model.Event, error) bool) {
		for {
			evs, wait, finished := t.buf.next(pos)
			for _, ev := range evs {
				if !yield(ev, nil) {
					return
				}
				pos++
			}
			if finished {
				return
			}
			if wait == nil {
				continue
			}
			select {
			case <-wait:
			case <-ctx.Done():
				return
			}
		}
	}, nil
}
