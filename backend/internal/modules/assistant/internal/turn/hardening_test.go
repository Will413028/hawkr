package turn

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	adkmodel "google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/session"
	"google.golang.org/genai"

	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/buyeragent"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type quietLLM struct{ started chan struct{} }

func (quietLLM) Name() string { return "quiet" }

func (quietLLM) Capabilities() adkmodel.Capabilities { return adkmodel.Capabilities{} }

func (l quietLLM) GenerateContent(ctx context.Context, _ *adkmodel.LLMRequest, _ bool) iter.Seq2[*adkmodel.LLMResponse, error] {
	return func(func(*adkmodel.LLMResponse, error) bool) {
		l.started <- struct{}{}
		<-ctx.Done()
	}
}

func TestCancelledTurnWhoseModelStopsQuietlyEndsAsAnError(t *testing.T) {
	l := quietLLM{started: make(chan struct{}, 1)}
	e := newExecutor(t, l, &fakeOrders{}, nil)
	ref, err := submitChat(t, e, "", "你好")
	if err != nil {
		t.Fatal(err)
	}
	<-l.started
	if err := e.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	evs := collect(t, e, buyer, ref.TurnID, "")
	if last := evs[len(evs)-1]; last.Kind != model.EventError || last.Failure != model.FailureNoOutput {
		t.Fatalf("被取消的輪次要以 error 結束，得到 %+v", last)
	}
}

type partialThenQuietLLM struct{ started chan struct{} }

func (partialThenQuietLLM) Name() string { return "partial-quiet" }

func (partialThenQuietLLM) Capabilities() adkmodel.Capabilities { return adkmodel.Capabilities{} }

func (l partialThenQuietLLM) GenerateContent(ctx context.Context, _ *adkmodel.LLMRequest, _ bool) iter.Seq2[*adkmodel.LLMResponse, error] {
	return func(yield func(*adkmodel.LLMResponse, error) bool) {
		if !yield(&adkmodel.LLMResponse{Partial: true, Content: genai.NewContentFromText("半句", genai.RoleModel)}, nil) {
			return
		}
		l.started <- struct{}{}
		<-ctx.Done()
	}
}

func TestStreamThatEndsWithoutTheFinalResponseIsNotFinished(t *testing.T) {
	l := partialThenQuietLLM{started: make(chan struct{}, 1)}
	e := newExecutor(t, l, &fakeOrders{}, nil)
	ref, err := submitChat(t, e, "", "你好")
	if err != nil {
		t.Fatal(err)
	}
	<-l.started
	seq, err := e.Watch(context.Background(), buyer, ref.TurnID, "")
	if err != nil {
		t.Fatal(err)
	}
	for ev, err := range seq {
		if err != nil {
			t.Fatal(err)
		}
		if ev.Kind == model.EventText {
			break
		}
	}
	if err := e.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	evs := collect(t, e, buyer, ref.TurnID, "")
	if last := evs[len(evs)-1]; last.Kind != model.EventError || last.Failure != model.FailureInterrupted {
		t.Fatalf("被取消、已送出部分文字的輪次要以 interrupted 結束：%+v", evs)
	}
}

type emptyLLM struct{}

func (emptyLLM) Name() string { return "empty" }

func (emptyLLM) Capabilities() adkmodel.Capabilities { return adkmodel.Capabilities{} }

func (emptyLLM) GenerateContent(context.Context, *adkmodel.LLMRequest, bool) iter.Seq2[*adkmodel.LLMResponse, error] {
	return func(func(*adkmodel.LLMResponse, error) bool) {}
}

func TestStreamEndingNormallyWithoutAnyFinalResponseIsNotFinished(t *testing.T) {
	e := newExecutor(t, emptyLLM{}, &fakeOrders{}, nil)
	ref, err := submitChat(t, e, "", "你好")
	if err != nil {
		t.Fatal(err)
	}
	evs := collect(t, e, buyer, ref.TurnID, "")
	if last := evs[len(evs)-1]; last.Kind != model.EventError || last.Failure != model.FailureNoOutput {
		t.Fatalf("迭代正常結束但沒有最終回應，要以 error 結束，不得是 finished：%+v", evs)
	}
}

func TestSubmitAfterShutdownIsRejectedBeforeAnySessionIsCreated(t *testing.T) {
	cs := &countingSessions{Service: session.InMemoryService()}
	e := newExecutor(t, textLLM("hi"), &fakeOrders{}, func(c *Config) { c.Sessions = cs })
	if err := e.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, topic := range []model.Topic{model.TopicChat, model.TopicOrders, model.TopicReturnPolicy} {
		if _, err := e.Submit(context.Background(), SubmitInput{BuyerID: buyer, Topic: topic, Message: "你好"}); !errors.Is(err, model.ErrShuttingDown) {
			t.Fatalf("%v：Shutdown 後 Submit = %v，要 ErrShuttingDown", topic, err)
		}
	}
	if n := cs.creates.Load(); n != 0 {
		t.Fatalf("Shutdown 後建立了 %d 個 session", n)
	}
	e.mu.Lock()
	n := len(e.turns)
	e.mu.Unlock()
	if n != 0 {
		t.Fatalf("Shutdown 後登記了 %d 輪", n)
	}
}

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func TestRetentionSweepDropsEndedTurnsOnlyAfterTheRetentionWindow(t *testing.T) {
	clock := &fakeClock{t: time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)}
	const retention = 10 * time.Minute
	e := newExecutor(t, textLLM("好的"), &fakeOrders{}, func(c *Config) { c.Now = clock.now; c.Retention = retention })
	ref, err := submitChat(t, e, "", "你好")
	if err != nil {
		t.Fatal(err)
	}
	collect(t, e, buyer, ref.TurnID, "")

	clock.advance(retention)
	if evs := collect(t, e, buyer, ref.TurnID, ""); len(evs) == 0 {
		t.Fatal("保留期內要還能訂閱")
	}

	clock.advance(time.Nanosecond)
	if _, err := e.Watch(context.Background(), buyer, ref.TurnID, ""); !errors.Is(err, model.ErrTurnNotFound) {
		t.Fatalf("過了保留期 Watch = %v，要 ErrTurnNotFound", err)
	}
	e.mu.Lock()
	_, kept := e.turns[ref.TurnID]
	e.mu.Unlock()
	if kept {
		t.Fatal("過期的輪次要從記憶體移除")
	}
}

func TestRetentionSweepAlsoRunsWhenANewTurnIsRegistered(t *testing.T) {
	clock := &fakeClock{t: time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)}
	e := newExecutor(t, textLLM("好的"), &fakeOrders{}, func(c *Config) { c.Now = clock.now; c.Retention = time.Minute })
	old, err := submitChat(t, e, "", "你好")
	if err != nil {
		t.Fatal(err)
	}
	collect(t, e, buyer, old.TurnID, "")
	clock.advance(2 * time.Minute)
	next, err := submitChat(t, e, "", "再來")
	if err != nil {
		t.Fatal(err)
	}
	collect(t, e, buyer, next.TurnID, "")
	e.mu.Lock()
	_, kept := e.turns[old.TurnID]
	e.mu.Unlock()
	if kept {
		t.Fatal("登記新一輪時要順便清掉過期的輪次")
	}
}

type panicOrders struct{ fakeOrders }

func (*panicOrders) MyOrders(context.Context, ids.BuyerID, buyeragent.OrderQuery) (buyeragent.OrderList, error) {
	panic("order client exploded")
}

func TestToolPanicIsReportedAsAFailedToolResult(t *testing.T) {
	llm := &scriptedLLM{script: []scriptedCall{
		{Chunks: []chunk{{FunctionCall: &chunkCall{Name: "get_my_orders", Args: map[string]any{"date_range": "all"}}}}},
		{Chunks: []chunk{{Text: "抱歉，查不到。"}}},
	}}
	e := newExecutor(t, llm, &panicOrders{}, nil)
	ref, err := e.Submit(context.Background(), SubmitInput{BuyerID: buyer, Topic: model.TopicOrders, Message: "查我的訂單"})
	if err != nil {
		t.Fatal(err)
	}
	evs := collect(t, e, buyer, ref.TurnID, "")
	if len(evs) < 2 || evs[0].Kind != model.EventToolResult || evs[0].ToolSucceeded {
		t.Fatalf("tool panic 要有一個 failed 的 tool_result：%+v", evs)
	}
	if evs[len(evs)-1].Kind != model.EventFinished {
		t.Fatalf("tool panic 後助理仍要回覆並結束：%+v", evs)
	}
}

func TestToolObserverSeesTheArgsTheModelSentAndTheEventCarriesNone(t *testing.T) {
	llm := &scriptedLLM{script: []scriptedCall{
		{Chunks: []chunk{{FunctionCall: &chunkCall{Name: "get_my_orders", Args: map[string]any{"date_range": "all", "page_size": float64(0)}}}}},
		{Chunks: []chunk{{Text: "好"}}},
	}}
	var (
		mu    sync.Mutex
		calls []buyeragent.ToolCall
	)
	e := newExecutor(t, llm, &fakeOrders{}, func(c *Config) {
		c.ToolObserver = func(tc buyeragent.ToolCall) {
			mu.Lock()
			defer mu.Unlock()
			calls = append(calls, tc)
			tc.Args["date_range"] = "tampered"
		}
	})
	ref, err := e.Submit(context.Background(), SubmitInput{BuyerID: buyer, Topic: model.TopicOrders, Message: "查我的訂單"})
	if err != nil {
		t.Fatal(err)
	}
	evs := collect(t, e, buyer, ref.TurnID, "")
	mu.Lock()
	defer mu.Unlock()
	if len(calls) != 1 || calls[0].Name != "get_my_orders" || calls[0].Tool != model.ToolGetMyOrders || calls[0].Failed || len(calls[0].Args) != 2 || calls[0].Args["page_size"] != float64(0) {
		t.Fatalf("觀察到的呼叫：%+v", calls)
	}
	if want := (model.Event{Kind: model.EventToolResult, Cursor: "1", Tool: model.ToolGetMyOrders, ToolSucceeded: true}); evs[0] != want {
		t.Fatalf("tool_result 事件 = %+v，要 %+v（不帶參數）", evs[0], want)
	}
}

func TestOrderDetailReachesTheModelAsAFlatObject(t *testing.T) {
	llm := &scriptedLLM{script: []scriptedCall{
		{Chunks: []chunk{{FunctionCall: &chunkCall{Name: "get_buyer_order_detail", Args: map[string]any{"order_no": "A1"}}}}},
		{Chunks: []chunk{{Text: "好"}}},
	}}
	orders := &fakeOrders{orders: []buyeragent.Order{{OrderNo: "A1", Status: "SHIPPED", Amount: 120}}}
	e := newExecutor(t, llm, orders, nil)
	ref, err := e.Submit(context.Background(), SubmitInput{BuyerID: buyer, Topic: model.TopicOrders, Message: "A1"})
	if err != nil {
		t.Fatal(err)
	}
	collect(t, e, buyer, ref.TurnID, "")
	fed := llm.seen()[1].FunctionResponsesBack
	resp, _ := fed[0]["response"].(map[string]any)
	if resp["order_no"] != "A1" || resp["status"] != "SHIPPED" || resp["amount_twd"] != float64(120) {
		t.Fatalf("回給 LLM 的訂單欄位要在最上層：%v", fed)
	}
}

func TestTurnWhoseFirstTextOverflowsTheBufferEndsAsNoOutput(t *testing.T) {
	llm := &scriptedLLM{script: []scriptedCall{call("get_my_orders", map[string]any{"date_range": "all"}), say("好")}}
	e := newExecutor(t, llm, sampleOrders(), func(c *Config) { c.BufferCapacity = 2 })
	ref, err := e.Submit(context.Background(), SubmitInput{BuyerID: buyer, Topic: model.TopicOrders, Message: "查"})
	if err != nil {
		t.Fatal(err)
	}
	evs := collect(t, e, buyer, ref.TurnID, "")
	if len(evs) != 2 || evs[0].Kind != model.EventToolResult {
		t.Fatalf("事件 = %+v", evs)
	}
	if last := evs[1]; last.Kind != model.EventError || last.Failure != model.FailureNoOutput {
		t.Fatalf("沒有任何文字送出，要以 no_output 結束：%+v", last)
	}
}

func TestBufferCapacityBelowTwoIsRaisedToTwo(t *testing.T) {
	e := newExecutor(t, textLLM("好"), &fakeOrders{}, func(c *Config) { c.BufferCapacity = 1 })
	if e.cfg.BufferCapacity != 2 {
		t.Fatalf("BufferCapacity = %d，要 2", e.cfg.BufferCapacity)
	}
	ref, err := submitChat(t, e, "", "你好")
	if err != nil {
		t.Fatal(err)
	}
	evs := collect(t, e, buyer, ref.TurnID, "")
	if len(evs) != 2 || evs[0].Kind != model.EventText || evs[1].Kind != model.EventFinished {
		t.Fatalf("事件 = %+v", evs)
	}
	rp, err := e.Submit(context.Background(), SubmitInput{BuyerID: buyer, Topic: model.TopicReturnPolicy})
	if err != nil {
		t.Fatalf("退貨政策在最小緩衝下要能受理：%v", err)
	}
	if evs := collect(t, e, buyer, rp.TurnID, ""); len(evs) != 2 || evs[1].Kind != model.EventFinished {
		t.Fatalf("退貨政策事件 = %+v", evs)
	}
}

func TestStreamEndingNormallyAfterPartialChunksFinishesWithoutARace(t *testing.T) {
	llm := &scriptedLLM{script: []scriptedCall{{Chunks: []chunk{
		{Partial: true, Text: "您好，"}, {Partial: true, Text: "請問"}, {Text: "您好，請問"},
	}}}}
	e := newExecutor(t, llm, &fakeOrders{}, nil)
	ref, err := submitChat(t, e, "", "你好")
	if err != nil {
		t.Fatal(err)
	}
	evs := collect(t, e, buyer, ref.TurnID, "")
	if last := evs[len(evs)-1]; last.Kind != model.EventFinished {
		t.Fatalf("正常結尾要 finished：%+v", evs)
	}
	var got string
	for _, ev := range evs {
		got += ev.Text
	}
	if got != "您好，請問" {
		t.Fatalf("文字 = %q", got)
	}
}

func TestFinalResponseWithoutStopFinishReasonIsNotFinished(t *testing.T) {
	reasons := map[string]genai.FinishReason{
		"empty":       "",
		"unspecified": genai.FinishReasonUnspecified,
		"max_tokens":  genai.FinishReasonMaxTokens,
		"safety":      genai.FinishReasonSafety,
	}
	for name, reason := range reasons {
		for _, streamed := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/streamed=%t", name, streamed), func(t *testing.T) {
				chunks := []chunk{{Text: "半句話"}}
				want := model.FailureNoOutput
				if streamed {
					chunks = []chunk{{Partial: true, Text: "半句"}, {Text: "半句話"}}
					want = model.FailureInterrupted
				}
				llm := &scriptedLLM{script: []scriptedCall{{Chunks: chunks, FinishReason: &reason}}}
				e := newExecutor(t, llm, &fakeOrders{}, nil)
				ref, err := submitChat(t, e, "", "你好")
				if err != nil {
					t.Fatal(err)
				}
				evs := collect(t, e, buyer, ref.TurnID, "")
				last := evs[len(evs)-1]
				if last.Kind != model.EventError || last.Failure != want {
					t.Fatalf("結束原因 %q 要以 %v 的 error 結束，得到 %+v", reason, want, last)
				}
				for _, ev := range evs {
					if ev.Kind == model.EventFinished {
						t.Fatalf("不得出現 finished：%+v", evs)
					}
				}
			})
		}
	}
}

func TestFinalResponseWithStopFinishReasonIsFinished(t *testing.T) {
	llm := &scriptedLLM{script: []scriptedCall{{Chunks: []chunk{{Text: "您好"}}}}}
	e := newExecutor(t, llm, &fakeOrders{}, nil)
	ref, err := submitChat(t, e, "", "你好")
	if err != nil {
		t.Fatal(err)
	}
	evs := collect(t, e, buyer, ref.TurnID, "")
	last := evs[len(evs)-1]
	if last.Kind != model.EventFinished {
		t.Fatalf("STOP 的最終回應要 finished：%+v", evs)
	}
	got := ""
	for _, ev := range evs {
		got += ev.Text
	}
	if got != "您好" {
		t.Fatalf("文字 = %q", got)
	}
}

func TestBlockedFinalResponseWithErrorCodeFails(t *testing.T) {
	llm := &scriptedLLM{script: []scriptedCall{{Chunks: []chunk{{ErrorCode: "SAFETY"}}}}}
	e := newExecutor(t, llm, &fakeOrders{}, nil)
	ref, err := submitChat(t, e, "", "你好")
	if err != nil {
		t.Fatal(err)
	}
	evs := collect(t, e, buyer, ref.TurnID, "")
	last := evs[len(evs)-1]
	if last.Kind != model.EventError || last.Failure != model.FailureNoOutput {
		t.Fatalf("被擋下的回應要以 FailureNoOutput 的 error 結束，得到 %+v", last)
	}
}

type hookLLM struct {
	adkmodel.LLM
	n      atomic.Int32
	onCall func(n int)
}

func (*hookLLM) Capabilities() adkmodel.Capabilities { return adkmodel.Capabilities{} }

func (h *hookLLM) GenerateContent(ctx context.Context, req *adkmodel.LLMRequest, stream bool) iter.Seq2[*adkmodel.LLMResponse, error] {
	h.onCall(int(h.n.Add(1)))
	return h.LLM.GenerateContent(ctx, req, stream)
}

func TestPanicInTheExecutorItselfEndsTheTurnAsAnErrorAndReleasesTheSession(t *testing.T) {
	scripted := &scriptedLLM{script: []scriptedCall{
		{Chunks: []chunk{{FunctionCall: &chunkCall{Name: "get_my_orders", Args: map[string]any{"date_range": "all"}}}}},
		{Chunks: []chunk{{Text: "好"}}},
		{Chunks: []chunk{{Text: "好"}}},
	}}
	var toolDone, fired atomic.Bool
	llm := &hookLLM{LLM: scripted, onCall: func(n int) {
		if n == 2 {
			toolDone.Store(true)
		}
	}}
	e := newExecutor(t, llm, sampleOrders(), func(c *Config) {
		c.Now = func() time.Time {
			if toolDone.Load() && fired.CompareAndSwap(false, true) {
				panic("clock exploded after the tool finished")
			}
			return time.Now()
		}
	})
	ref, err := e.Submit(context.Background(), SubmitInput{BuyerID: buyer, Topic: model.TopicOrders, Message: "查我的訂單"})
	if err != nil {
		t.Fatal(err)
	}
	e.wg.Wait()
	evs := collect(t, e, buyer, ref.TurnID, "")
	if last := evs[len(evs)-1]; last.Kind != model.EventError {
		t.Fatalf("executor panic 要以 error 結束：%+v", evs)
	}
	if !fired.Load() {
		t.Fatal("時鐘沒有 panic，測試沒有打到 execute 的 recover")
	}
	if _, err := e.Submit(context.Background(), SubmitInput{BuyerID: buyer, Topic: model.TopicOrders, SessionID: ref.SessionID, Message: "再問"}); err != nil {
		t.Fatalf("panic 後對話要已釋放：%v", err)
	}
}

func TestReturnPolicyWriteFailureIsReportedBeforeAnyTurnIsRegistered(t *testing.T) {
	buf := newBuffer(2)
	buf.append(model.Event{Kind: model.EventFinished}, time.Now())
	if writeReturnPolicy(buf, "", uitext.ZhTW, time.Now()) {
		t.Fatal("緩衝已終止，寫入要回 false")
	}
	e := newExecutor(t, textLLM("好"), &fakeOrders{}, func(c *Config) { c.BufferCapacity = 2 })
	ref, err := e.Submit(context.Background(), SubmitInput{BuyerID: buyer, Topic: model.TopicReturnPolicy})
	if err != nil {
		t.Fatal(err)
	}
	if evs := collect(t, e, buyer, ref.TurnID, ""); len(evs) != 2 || evs[1].Kind != model.EventFinished {
		t.Fatalf("容量 2 也要寫得進文案與終止事件：%+v", evs)
	}
}
