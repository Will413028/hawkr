//go:build integration

package turn_test

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	buyermod "github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"uuid"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
	adkmodel "google.golang.org/adk/v2/model"
	"google.golang.org/genai"

	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/conversation"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/extract"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/resolver"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/retention"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/run"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/slots"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/turn"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

var now = time.Date(2026, 11, 22, 3, 0, 0, 0, time.UTC)

var buyer = idfixture.Buyer(1)

func newDB(t *testing.T) *db.DB {
	t.Helper()
	return pg.NewDB(t, testdb.Migrations(migrate.Module{Name: "buyer", Dir: buyermod.Migrations()}), testdb.Migrations(migrate.Module{Name: "procurement", Dir: procurement.Migrations()}))
}

type jobs struct{ n atomic.Int32 }

func (j *jobs) EnqueueJob(context.Context, river.JobArgs, *river.InsertOpts) (int64, error) {
	return int64(j.n.Add(1)), nil
}
func (j *jobs) CancelJob(context.Context, int64) (rivertype.JobState, bool, error) {
	return rivertype.JobStateRunning, true, nil
}

func catID(n int) ids.CategoryID {
	return ids.MustParse[ids.CategoryID](fmt.Sprintf("00000000-0000-7000-8000-%012d", n))
}

func optID(n int) string { return "category-" + catID(n).String() }

func parentOf(n int) *ids.CategoryID {
	id := catID(n)
	return &id
}

type taxonomy struct{}

func (taxonomy) CategoryTree(context.Context) ([]resolver.Node, error) {
	return []resolver.Node{
		{ID: catID(1), Name: "葉菜"}, {ID: catID(2), Name: "水果"}, {ID: catID(3), Name: "加工品"},
		{ID: catID(18), ParentID: parentOf(1), Name: "帆布袋"},
		{ID: catID(21), ParentID: parentOf(2), Name: "蘋果"}, {ID: catID(22), ParentID: parentOf(3), Name: "蘋果"},
		{ID: catID(31), ParentID: parentOf(3), Name: "辦公椅"},
	}, nil
}

type wideTaxonomy struct{}

func (wideTaxonomy) CategoryTree(context.Context) ([]resolver.Node, error) {
	nodes := []resolver.Node{{ID: catID(1), Name: "水果"}, {ID: catID(2), Name: "加工品"}}
	for i := range 3 {
		nodes = append(nodes,
			resolver.Node{ID: catID(10 + i), ParentID: parentOf(1), Name: "梨"},
			resolver.Node{ID: catID(20 + i), ParentID: parentOf(2), Name: "梨"})
	}
	return nodes, nil
}

type scripted struct {
	steps  []func(ctx context.Context) (*adkmodel.LLMResponse, error)
	calls  atomic.Int32
	onCall func(ctx context.Context)
}

func (s *scripted) Name() string                      { return "fake" }
func (*scripted) Capabilities() adkmodel.Capabilities { return adkmodel.Capabilities{} }

func (s *scripted) GenerateContent(ctx context.Context, _ *adkmodel.LLMRequest, _ bool) iter.Seq2[*adkmodel.LLMResponse, error] {
	n := int(s.calls.Add(1)) - 1
	return func(yield func(*adkmodel.LLMResponse, error) bool) {
		if s.onCall != nil {
			s.onCall(ctx)
		}
		yield(s.steps[min(n, len(s.steps)-1)](ctx))
	}
}

func say(json string) func(context.Context) (*adkmodel.LLMResponse, error) {
	return func(context.Context) (*adkmodel.LLMResponse, error) {
		return &adkmodel.LLMResponse{Content: genai.NewContentFromText(json, genai.RoleModel), FinishReason: genai.FinishReasonStop}, nil
	}
}

func fail(err error) func(context.Context) (*adkmodel.LLMResponse, error) {
	return func(context.Context) (*adkmodel.LLMResponse, error) { return nil, err }
}

type fixture struct {
	t            *testing.T
	d            *db.DB
	request      ids.ProcurementRequestID
	conversation ids.ProcurementConversationID
	jobs         *jobs
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	f := &fixture{t: t, d: newDB(t), request: ids.New[ids.ProcurementRequestID](uuid.NewV7), conversation: ids.New[ids.ProcurementConversationID](uuid.NewV7), jobs: &jobs{}}
	q := store.New(f.d.Conn(ctx))
	b := buyer
	if err := q.InsertRequest(ctx, store.InsertRequestParams{ID: f.request, BuyerID: &b, Now: now}); err != nil {
		t.Fatal(err)
	}
	if err := q.InsertConversation(ctx, store.InsertConversationParams{ID: f.conversation, BuyerID: buyer, RequestID: f.request, Now: now}); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fixture) ledger() run.Ledger {
	return run.Ledger{DB: f.d, Now: func() time.Time { return now }}
}

func (f *fixture) submit(message string, locale uitext.Locale) ids.AgentRunID {
	f.t.Helper()
	id, err := run.Submitter{DB: f.d, Ledger: f.ledger(), Jobs: f.jobs}.Submit(context.Background(), run.SubmitInput{
		BuyerID: buyer, RequestID: f.request, ConversationID: &f.conversation, RunType: run.RunTypeTurn, ClientRequestID: uuid.NewV7(),
		Message: message, Locale: locale, QuotaLimit: 5, PeriodStart: now, PeriodEnd: now.AddDate(0, 1, 0),
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *fixture) executor(ext turn.SlotExtractor) turn.Executor {
	return f.executorWith(ext, taxonomy{})
}

func (f *fixture) executorWith(ext turn.SlotExtractor, tree resolver.TaxonomyReader) turn.Executor {
	return turn.Executor{
		DB: f.d, Ledger: f.ledger(), Extractor: ext, Resolver: resolver.New(tree, resolver.Synonyms{}, func() time.Time { return now }),
		Now: func() time.Time { return now }, Logger: slog.New(slog.DiscardHandler),
	}
}

type patchExtractor []slots.Patch

func (p *patchExtractor) Extract(context.Context, string, slots.Set) (slots.Patch, error) {
	next := (*p)[0]
	*p = (*p)[1:]
	return next, nil
}

func TestUnitOutsideTheListIsNeverReplacedByTheDefaultInALaterTurn(t *testing.T) {
	f := newFixture(t)
	yard, three := "碼", int64(3)
	ext := &patchExtractor{{Unit: &yard}, {}, {Quantity: &three}}
	for _, message := range []string{"我要用碼算", "先這樣", "3"} {
		if err := f.runWith(context.Background(), f.submit(message, uitext.ZhTW), f.executor(ext)); err != nil {
			t.Fatal(err)
		}
	}
	got := f.active()
	if got.Quantity == nil || *got.Quantity != 3 || got.Unit != nil {
		t.Fatalf("單位要留空給問題卡問：%v %v", got.Quantity, got.Unit)
	}
}

func llmExtractor(l adkmodel.LLM) turn.SlotExtractor {
	return extract.New(l, "fake", extract.ShapeSchema)
}

func (f *fixture) runWith(ctx context.Context, id ids.AgentRunID, e turn.Executor) error {
	f.t.Helper()
	return run.Dispatcher{DB: f.d, Ledger: f.ledger(), Executors: map[string]run.Executor{run.RunTypeTurn: e}, Logger: slog.New(slog.DiscardHandler)}.
		Run(ctx, run.RunArgs{RunID: id})
}

func (f *fixture) run(id ids.AgentRunID) store.ProcurementAgentRun {
	f.t.Helper()
	r, err := store.New(f.d.Conn(context.Background())).GetRun(context.Background(), id)
	if err != nil {
		f.t.Fatal(err)
	}
	return r
}

func (f *fixture) count(sql string, args ...any) int {
	f.t.Helper()
	var n int
	if err := f.d.Pool().QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func (f *fixture) used() int32 {
	u, err := store.New(f.d.Conn(context.Background())).GetUsage(context.Background(), store.GetUsageParams{BuyerID: buyer, PeriodStart: now})
	if err != nil {
		return 0
	}
	return u
}

func (f *fixture) eventTypes(id ids.AgentRunID) []string {
	f.t.Helper()
	rows, err := f.d.Pool().Query(context.Background(), `SELECT event_type FROM procurement.agent_run_events WHERE run_id = $1 ORDER BY seq`, id)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			f.t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func (f *fixture) noWrites(id ids.AgentRunID, why string) {
	f.t.Helper()
	if n := f.count(`SELECT count(*) FROM procurement.request_revisions WHERE request_id = $1`, f.request) + f.count(`SELECT count(*) FROM procurement.turns WHERE request_id = $1`, f.request); n != 0 {
		f.t.Errorf("%s：不該有版本或輪次，找到 %d 列", why, n)
	}
	for _, e := range f.eventTypes(id) {
		if e == run.EventTurnResult {
			f.t.Errorf("%s：不該有 turn_result 事件", why)
		}
	}
}

func (f *fixture) requireStoredTurnResult(runID ids.AgentRunID) {
	f.t.Helper()
	var stored, event string
	if err := f.d.Pool().QueryRow(context.Background(), `SELECT t.turn_result::text, e.payload->>'turn_result' FROM procurement.turns t
		JOIN procurement.agent_runs r ON r.buyer_id = t.buyer_id AND r.client_request_id = t.client_request_id
		JOIN procurement.agent_run_events e ON e.run_id = r.id AND e.event_type = 'turn_result' WHERE r.id = $1`, runID).Scan(&stored, &event); err != nil {
		f.t.Fatal(err)
	}
	var a, b map[string]any
	if err := json.Unmarshal([]byte(stored), &a); err != nil || len(a) == 0 {
		f.t.Fatalf("turns.turn_result 不是非空物件：%q %v", stored, err)
	}
	if err := json.Unmarshal([]byte(event), &b); err != nil || fmt.Sprint(a) != fmt.Sprint(b) {
		f.t.Fatalf("turns.turn_result 要等於事件的 turn_result：\n%s\n%s", stored, event)
	}
}

const ok = `{"item":"帆布袋","unit":"BOX","delivery_city":"臺北市","quantity":20}`

func TestSuccessWritesRevisionTurnEventsAndKeepsUsageConsumed(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	id := f.submit("我要20箱帆布袋送臺北", uitext.ZhTW)
	var inTx atomic.Bool
	l := &scripted{steps: []func(context.Context) (*adkmodel.LLMResponse, error){say(ok)}, onCall: func(ctx context.Context) {
		if _, has := db.TxFrom(ctx); has {
			inTx.Store(true)
		}
	}}
	if err := f.runWith(ctx, id, f.executor(llmExtractor(l))); err != nil {
		t.Fatal(err)
	}
	if inTx.Load() {
		t.Error("LLM 呼叫不得在 transaction 內（單體規則 5）")
	}
	r := f.run(id)
	if r.Status != run.StatusSucceeded {
		t.Fatalf("run = %s %v", r.Status, r.FailureReason)
	}
	if got := strings.Join(f.eventTypes(id), ","); got != "run_accepted,turn_result,finished" {
		t.Errorf("events = %s", got)
	}
	revs, err := store.New(f.d.Conn(ctx)).ListRevisions(ctx, store.ListRevisionsParams{RequestID: f.request, BuyerID: ptr(buyer)})
	if err != nil || len(revs) != 1 || revs[0].Status != "ACTIVE" || revs[0].RevisionNo != 1 {
		t.Fatalf("revisions = %+v %v", revs, err)
	}
	rev := revs[0]
	if rev.ItemResolutionKind == nil || *rev.ItemResolutionKind != "CATEGORY_CONFIRMED" || rev.ItemResolutionCategoryID == nil || *rev.ItemResolutionCategoryID != catID(18) {
		t.Errorf("resolution = %v %v %v", rev.ItemResolutionKind, rev.ItemResolutionLabel, rev.ItemResolutionCategoryID)
	}
	turns, _ := store.New(f.d.Conn(ctx)).ListTurnsByRequest(ctx, store.ListTurnsByRequestParams{RequestID: f.request, BuyerID: buyer})
	if len(turns) != 1 || turns[0].ClientRequestID != r.ClientRequestID || turns[0].ResultRevisionID != rev.ID || turns[0].Source != "LLM_EXTRACT" {
		t.Fatalf("turns = %+v", turns)
	}
	if f.used() != 1 {
		t.Errorf("成功後 usage.used = %d，額度維持已扣", f.used())
	}
	if rev.RegionCode != nil || rev.AdministrativeArea != nil || rev.Locality != nil {
		t.Errorf("模型回傳的送達城市不得寫進地址：%+v", rev)
	}
	req, _ := store.New(f.d.Conn(ctx)).GetRequestForBuyer(ctx, store.GetRequestForBuyerParams{ID: f.request, BuyerID: ptr(buyer)})
	if req.Status != "CLARIFYING" {
		t.Errorf("request status = %s", req.Status)
	}
	if !strings.Contains(string(turns[0].TurnResult), "SLOT_KEY_DELIVERY_ADDRESS") {
		t.Errorf("缺收件地址要追問：%s", turns[0].TurnResult)
	}
	conv, _ := store.New(f.d.Conn(ctx)).GetConversationForBuyer(ctx, store.GetConversationForBuyerParams{ID: f.conversation, BuyerID: buyer})
	if conv.Title != "帆布袋" || conv.LastMessagePreview == "" {
		t.Errorf("conversation = %+v", conv)
	}
	if got := f.count(`SELECT count(*) FROM procurement.agent_runs WHERE id = $1 AND result_revision_id IS NOT NULL`, id); got != 0 {
		t.Error("agent_runs.result_revision_id 不寫（Q9）")
	}
	f.requireStoredTurnResult(id)
}

func TestSecondTurnSupersedesCarriesProgressAndChainsRevisions(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.seed("臺北市", "CLARIFYING")
	first := f.submit("a", uitext.ZhTW)
	if err := f.runWith(ctx, first, f.executor(llmExtractor(&scripted{steps: []func(context.Context) (*adkmodel.LLMResponse, error){say(ok)}}))); err != nil {
		t.Fatal(err)
	}
	second := f.submit("b", uitext.ZhTW)
	if err := f.runWith(ctx, second, f.executor(llmExtractor(&scripted{steps: []func(context.Context) (*adkmodel.LLMResponse, error){say(`{"spec":"米白"}`)}}))); err != nil {
		t.Fatal(err)
	}
	revs, _ := store.New(f.d.Conn(ctx)).ListRevisions(ctx, store.ListRevisionsParams{RequestID: f.request, BuyerID: ptr(buyer)})
	if len(revs) != 3 || revs[1].Status != "SUPERSEDED" || revs[2].Status != "ACTIVE" || revs[2].ParentRevisionID == nil || *revs[2].ParentRevisionID != revs[1].ID {
		t.Fatalf("revisions = %+v", revs)
	}
	if revs[2].Spec == nil || *revs[2].Spec != "米白" || revs[2].Item == nil || *revs[2].Item != "帆布袋" || revs[2].ItemResolutionCategoryID == nil {
		t.Errorf("第二輪要保留第一輪的欄位與解析並加上規格：%+v", revs[2])
	}
	requireDestination(t, revs[2], revs[0])
	last, err := store.New(f.d.Conn(ctx)).GetLatestTurnByRequest(ctx, store.GetLatestTurnByRequestParams{RequestID: f.request, BuyerID: buyer})
	if err != nil || last.ResultRevisionID != revs[2].ID {
		t.Fatalf("latest turn = %+v %v", last, err)
	}
	if last.OptionalStreak != 2 {
		t.Errorf("optional_streak = %d：每輪都問了一個選填問題，第二輪接著第一輪的 1 要是 2", last.OptionalStreak)
	}
}

func TestAmbiguousItemInterruptsWithMatchingInterruptID(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	id := f.submit("蘋果", uitext.ZhTW)
	l := &scripted{steps: []func(context.Context) (*adkmodel.LLMResponse, error){say(`{"item":"蘋果"}`)}}
	if err := f.runWith(ctx, id, f.executor(llmExtractor(l))); err != nil {
		t.Fatal(err)
	}
	if r := f.run(id); r.Status != run.StatusWaitingForInput {
		t.Fatalf("run = %s %v", r.Status, r.FailureReason)
	}
	irq, found, err := f.ledger().OpenInterruptForRun(ctx, buyer, id)
	if err != nil || !found {
		t.Fatalf("interrupt = %+v %v %v", irq, found, err)
	}
	var ev string
	if err := f.d.Pool().QueryRow(ctx, `SELECT payload::text FROM procurement.agent_run_events WHERE run_id = $1 AND event_type = 'turn_result'`, id).Scan(&ev); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ev, irq.ID.String()) {
		t.Errorf("turn_result 的 interrupt.interruptId 要等於中斷列 ID %s：%s", irq.ID, ev)
	}
	if !strings.Contains(string(irq.Payload), `"`+optID(21)+`"`) || !strings.Contains(string(irq.Payload), "item-other") {
		t.Errorf("payload 要還原整張卡：%s", irq.Payload)
	}
	revs, _ := store.New(f.d.Conn(ctx)).ListRevisions(ctx, store.ListRevisionsParams{RequestID: f.request, BuyerID: ptr(buyer)})
	if len(revs) != 1 || revs[0].ItemResolutionKind != nil || revs[0].ItemResolutionCategoryID != nil || revs[0].Item == nil {
		t.Errorf("revision 要有品項、沒有解析：%+v", revs)
	}
	if f.used() != 1 {
		t.Errorf("used = %d，等待輸入時額度仍已扣", f.used())
	}
	f.requireStoredTurnResult(id)
	next := f.submit("改問別的", uitext.ZhTW)
	if r := f.run(id); r.Status != run.StatusCancelled {
		t.Errorf("同需求的新一輪要取消等待中的 run：%s", r.Status)
	}
	_ = next
}

func TestManyMatchesAcrossGroupsInterruptWithAGroupCard(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	id := f.submit("梨", uitext.ZhTW)
	l := &scripted{steps: []func(context.Context) (*adkmodel.LLMResponse, error){say(`{"item":"梨"}`)}}
	if err := f.runWith(ctx, id, f.executorWith(llmExtractor(l), wideTaxonomy{})); err != nil {
		t.Fatal(err)
	}
	if r := f.run(id); r.Status != run.StatusWaitingForInput {
		t.Fatalf("run = %s %v", r.Status, r.FailureReason)
	}
	irq, found, err := f.ledger().OpenInterruptForRun(ctx, buyer, id)
	if err != nil || !found {
		t.Fatalf("interrupt = %+v %v %v", irq, found, err)
	}
	var p turn.InterruptPayload
	if err := json.Unmarshal(irq.Payload, &p); err != nil {
		t.Fatal(err)
	}
	if p.Stage != turn.StageGroup || p.Query != "梨" || len(p.Candidates) != 2 || p.Candidates[0].CategoryID != catID(1) || p.Candidates[0].Label != "水果" || p.Candidates[1].CategoryID != catID(2) {
		t.Errorf("payload 要是列兩個大類的 GROUP 卡：%s", irq.Payload)
	}
	if len(p.Question.Options) != 3 || p.Question.Options[2].OptionID != "item-other" {
		t.Errorf("卡要有兩個大類加其他：%+v", p.Question)
	}
}

func TestCancelWhileTheModelIsRunningEndsCancelledWithoutWritesOrRefund(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	f := newFixture(t)
	id := f.submit("x", uitext.ZhTW)
	c := run.Canceller{DB: f.d, Ledger: f.ledger(), Jobs: f.jobs}
	l := &scripted{steps: []func(context.Context) (*adkmodel.LLMResponse, error){func(ctx context.Context) (*adkmodel.LLMResponse, error) {
		if _, err := c.Cancel(context.Background(), buyer, id); err != nil {
			return nil, err
		}
		stop()
		<-ctx.Done()
		return nil, ctx.Err()
	}}}
	if err := f.runWith(ctx, id, f.executor(llmExtractor(l))); err != nil {
		t.Fatal(err)
	}
	if r := f.run(id); r.Status != run.StatusCancelled || r.FailureReason != nil {
		t.Fatalf("run = %s %v", r.Status, r.FailureReason)
	}
	f.noWrites(id, "取消")
	if f.used() != 1 {
		t.Errorf("買家取消不退額度，used = %d", f.used())
	}
}

type cancelRacingExtractor struct {
	f  *fixture
	id ids.AgentRunID
}

func (e cancelRacingExtractor) Extract(context.Context, string, slots.Set) (slots.Patch, error) {
	if _, err := e.f.d.Pool().Exec(context.Background(), `UPDATE procurement.agent_runs SET status = 'CANCEL_REQUESTED' WHERE id = $1`, e.id); err != nil {
		return slots.Patch{}, err
	}
	item := "帆布袋"
	return slots.Patch{Item: &item}, nil
}

func TestCancelLandingBeforeTheCommitRollsEverythingBack(t *testing.T) {
	f := newFixture(t)
	id := f.submit("x", uitext.ZhTW)
	if err := f.runWith(context.Background(), id, f.executor(cancelRacingExtractor{f: f, id: id})); err != nil {
		t.Fatal(err)
	}
	if r := f.run(id); r.Status != run.StatusCancelled {
		t.Fatalf("run = %s %v", r.Status, r.FailureReason)
	}
	f.noWrites(id, "取消搶在提交前")
	if f.used() != 1 {
		t.Errorf("取消不退額度，used = %d", f.used())
	}
}

func TestModelFailureFailsWithPipelineErrorAndRefundsOnce(t *testing.T) {
	for name, c := range map[string]struct {
		llm  *scripted
		want string
	}{
		"4xx 錯誤":        {&scripted{steps: []func(context.Context) (*adkmodel.LLMResponse, error){fail(genai.APIError{Code: 400})}}, "TURN_PIPELINE_ERROR"},
		"兩次格式錯誤":        {&scripted{steps: []func(context.Context) (*adkmodel.LLMResponse, error){say(`{`)}}, "TURN_PIPELINE_ERROR"},
		"429 重試用盡":      {&scripted{steps: []func(context.Context) (*adkmodel.LLMResponse, error){fail(genai.APIError{Code: 429})}}, "MODEL_UNAVAILABLE"},
		"5xx 重試用盡":      {&scripted{steps: []func(context.Context) (*adkmodel.LLMResponse, error){fail(genai.APIError{Code: 503})}}, "MODEL_UNAVAILABLE"},
		"單次逾時（job 還活著）": {&scripted{steps: []func(context.Context) (*adkmodel.LLMResponse, error){fail(fmt.Errorf("call: %w", context.DeadlineExceeded))}}, "MODEL_UNAVAILABLE"},
	} {
		f := newFixture(t)
		id := f.submit("x", uitext.ZhTW)
		if err := f.runWith(context.Background(), id, f.executor(llmExtractor(c.llm))); err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		r := f.run(id)
		if r.Status != run.StatusFailed || r.FailureReason == nil || *r.FailureReason != c.want {
			t.Errorf("%s：run = %s %v，要 FAILED %s", name, r.Status, r.FailureReason, c.want)
		}
		if f.used() != 0 {
			t.Errorf("%s：usage.used = %d，要退回恰好一次", name, f.used())
		}
		f.noWrites(id, name)
		if got := f.eventTypes(id); got[len(got)-1] != run.EventFinished {
			t.Errorf("%s：最後事件 %v", name, got)
		}
	}
}

func TestDisabledModelFailsWithPipelineErrorAndRefunds(t *testing.T) {
	f := newFixture(t)
	id := f.submit("x", uitext.ZhTW)
	disabled := llm.New(llm.Procurement, llm.Config{}, slog.New(slog.DiscardHandler))
	if err := f.runWith(context.Background(), id, f.executor(llmExtractor(disabled.LLM()))); err != nil {
		t.Fatal(err)
	}
	r := f.run(id)
	if r.Status != run.StatusFailed || r.FailureReason == nil || *r.FailureReason != "TURN_PIPELINE_ERROR" || f.used() != 0 {
		t.Fatalf("run = %s %v used=%d", r.Status, r.FailureReason, f.used())
	}
}

func TestJobContextCancelledByShutdownIsWorkerLostAndRefunds(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	f := newFixture(t)
	id := f.submit("x", uitext.ZhTW)
	l := &scripted{steps: []func(context.Context) (*adkmodel.LLMResponse, error){func(ctx context.Context) (*adkmodel.LLMResponse, error) {
		stop()
		<-ctx.Done()
		return nil, ctx.Err()
	}}}
	if err := f.runWith(ctx, id, f.executor(llmExtractor(l))); err != nil {
		t.Fatal(err)
	}
	r := f.run(id)
	if r.Status != run.StatusFailed || r.FailureReason == nil || *r.FailureReason != "WORKER_LOST" || f.used() != 0 {
		t.Fatalf("run = %s %v used=%d", r.Status, r.FailureReason, f.used())
	}
}

func TestInterruptWriteFailureFailsTheRunInsteadOfSucceeding(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	other := uuid.NewV7()
	if _, err := f.d.Pool().Exec(ctx, `INSERT INTO procurement.agent_runs (id, buyer_id, request_id, run_type, status, client_request_id, created_at, updated_at)
		VALUES ($1, $2, $3, 'CANDIDATE_SEARCH', 'WAITING_FOR_INPUT', $4, $5, $5)`, other, buyer, f.request, uuid.NewV7(), now); err != nil {
		t.Fatal(err)
	}
	if _, err := f.d.Pool().Exec(ctx, `INSERT INTO procurement.agent_run_interrupts (id, run_id, request_id, interrupt_kind, status, payload, created_at) VALUES ($1, $2, $3, 'CLARIFICATION', 'PENDING', '{}', $4)`,
		uuid.NewV7(), other, f.request, now); err != nil {
		t.Fatal(err)
	}
	id, err := run.Submitter{DB: f.d, Ledger: f.ledger(), Jobs: f.jobs}.Submit(ctx, run.SubmitInput{
		BuyerID: buyer, RequestID: f.request, ConversationID: &f.conversation, RunType: run.RunTypeTurn, ClientRequestID: uuid.NewV7(),
		Message: "x", Locale: uitext.ZhTW, QuotaLimit: 5, PeriodStart: now, PeriodEnd: now.AddDate(0, 1, 0),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.d.Pool().Exec(ctx, `UPDATE procurement.agent_run_interrupts SET status = 'PENDING', closed_at = NULL WHERE run_id = $1`, other); err != nil {
		t.Fatal(err)
	}
	l := &scripted{steps: []func(context.Context) (*adkmodel.LLMResponse, error){say(`{"item":"蘋果"}`)}}
	if err := f.runWith(ctx, id, f.executor(llmExtractor(l))); err != nil {
		t.Fatal(err)
	}
	r := f.run(id)
	if r.Status != run.StatusFailed || r.FailureReason == nil || *r.FailureReason != "TURN_PIPELINE_ERROR" || f.used() != 0 {
		t.Fatalf("run = %s %v used=%d：中斷寫入失敗要失敗退額度", r.Status, r.FailureReason, f.used())
	}
	f.noWrites(id, "中斷失敗要整筆回滾")
}

func TestExistingTurnForTheSameClientRequestFailsTheRun(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	id := f.submit("x", uitext.ZhTW)
	r := f.run(id)
	rev := uuid.NewV7()
	if _, err := f.d.Pool().Exec(ctx, `INSERT INTO procurement.request_revisions (id, request_id, revision_no, status, item, created_at) VALUES ($1, $2, 1, 'SUPERSEDED', '舊', $3)`, rev, f.request, now); err != nil {
		t.Fatal(err)
	}
	if _, err := f.d.Pool().Exec(ctx, `INSERT INTO procurement.turns (id, request_id, conversation_id, buyer_id, result_revision_id, source, turn_result, client_request_id, created_at) VALUES ($1, $2, $3, $4, $5, 'LLM_EXTRACT', '{}', $6, $7)`,
		uuid.NewV7(), f.request, f.conversation, buyer, rev, r.ClientRequestID, now); err != nil {
		t.Fatal(err)
	}
	l := &scripted{steps: []func(context.Context) (*adkmodel.LLMResponse, error){say(ok)}}
	if err := f.runWith(ctx, id, f.executor(llmExtractor(l))); err != nil {
		t.Fatal(err)
	}
	got := f.run(id)
	if got.Status != run.StatusFailed || f.used() != 0 {
		t.Fatalf("run = %s %v used=%d", got.Status, got.FailureReason, f.used())
	}
	if n := f.count(`SELECT count(*) FROM procurement.request_revisions WHERE request_id = $1`, f.request); n != 1 {
		t.Errorf("revisions = %d：冪等衝突要連新版本一起回滾", n)
	}
}

func TestAutoTitleUpdatesOnlyWhileAutoAndStaysEmptyWithoutAnItem(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	run1 := f.submit("a", uitext.ZhTW)
	if err := f.runWith(ctx, run1, f.executor(llmExtractor(&scripted{steps: []func(context.Context) (*adkmodel.LLMResponse, error){say(`{"quantity":3}`)}}))); err != nil {
		t.Fatal(err)
	}
	title := func() (string, string) {
		c, _ := store.New(f.d.Conn(ctx)).GetConversationForBuyer(ctx, store.GetConversationForBuyerParams{ID: f.conversation, BuyerID: buyer})
		return c.Title, c.TitleSource
	}
	if got, _ := title(); got != "" {
		t.Fatalf("品項未知，標題要留空：%q", got)
	}
	run2 := f.submit("b", uitext.ZhTW)
	if err := f.runWith(ctx, run2, f.executor(llmExtractor(&scripted{steps: []func(context.Context) (*adkmodel.LLMResponse, error){say(ok)}}))); err != nil {
		t.Fatal(err)
	}
	if got, src := title(); got != "帆布袋" || src != "AUTO" {
		t.Fatalf("AUTO 要更新：%q %s", got, src)
	}
	if n, err := store.New(f.d.Conn(ctx)).RenameConversation(ctx, store.RenameConversationParams{Title: "我的標題", Now: now, ID: f.conversation, BuyerID: buyer}); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	run3 := f.submit("c", uitext.ZhTW)
	if err := f.runWith(ctx, run3, f.executor(llmExtractor(&scripted{steps: []func(context.Context) (*adkmodel.LLMResponse, error){say(`{"quantity":21}`)}}))); err != nil {
		t.Fatal(err)
	}
	if got, src := title(); got != "我的標題" || src != "USER" {
		t.Errorf("USER 改過的標題不得被覆寫：%q %s", got, src)
	}
}

func TestMatchingRegressesOnlyWhenTheItemResolutionChanges(t *testing.T) {
	ctx := context.Background()
	for name, c := range map[string]struct {
		patch string
		want  string
	}{
		"改品項": {`{"item":"蘋果"}`, "CLARIFYING"},
		"改數量": {`{"quantity":21}`, "MATCHING"},
		"改單位": {`{"unit":"SET"}`, "MATCHING"},
		"改交期": {`{"delivery_date":"2026-12-31"}`, "MATCHING"},
		"改規格": {`{"spec":"米白"}`, "MATCHING"},
	} {
		f := newFixture(t)
		first := f.submit("a", uitext.ZhTW)
		if err := f.runWith(ctx, first, f.executor(llmExtractor(&scripted{steps: []func(context.Context) (*adkmodel.LLMResponse, error){say(ok)}}))); err != nil {
			t.Fatal(err)
		}
		if _, err := f.d.Pool().Exec(ctx, `UPDATE procurement.requests SET status = 'MATCHING' WHERE id = $1`, f.request); err != nil {
			t.Fatal(err)
		}
		second := f.submit("b", uitext.ZhTW)
		if err := f.runWith(ctx, second, f.executor(llmExtractor(&scripted{steps: []func(context.Context) (*adkmodel.LLMResponse, error){say(c.patch)}}))); err != nil {
			t.Fatal(err)
		}
		req, _ := store.New(f.d.Conn(ctx)).GetRequestForBuyer(ctx, store.GetRequestForBuyerParams{ID: f.request, BuyerID: ptr(buyer)})
		if req.Status != c.want {
			t.Errorf("%s：status = %s，要 %s", name, req.Status, c.want)
		}
	}
}

func TestLocaleIsStoredOnTheRunInputAndRendersTheReply(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.seed("臺北市", "CLARIFYING")
	id := f.submit("x", uitext.EN)
	in, err := store.New(f.d.Conn(ctx)).GetRunInput(ctx, store.GetRunInputParams{RunID: id, BuyerID: buyer})
	if err != nil || in.Locale != "EN" {
		t.Fatalf("locale = %q %v", in.Locale, err)
	}
	if err := f.runWith(ctx, id, f.executor(llmExtractor(&scripted{steps: []func(context.Context) (*adkmodel.LLMResponse, error){say(ok)}}))); err != nil {
		t.Fatal(err)
	}
	turns, _ := store.New(f.d.Conn(ctx)).ListTurnsByRequest(ctx, store.ListTurnsByRequestParams{RequestID: f.request, BuyerID: buyer})
	if len(turns) != 1 || turns[0].AssistantReply == "" || hasCJK(turns[0].AssistantReply) {
		t.Errorf("reply 要用送出時的語系（en）渲染：%q", turns[0].AssistantReply)
	}
	_, err = run.Submitter{DB: f.d, Ledger: f.ledger(), Jobs: f.jobs}.Submit(ctx, run.SubmitInput{
		BuyerID: buyer, RequestID: f.request, ConversationID: &f.conversation, RunType: run.RunTypeTurn, ClientRequestID: uuid.NewV7(), Message: "x", Locale: "",
		QuotaLimit: 5, PeriodStart: now, PeriodEnd: now,
	})
	if err == nil {
		t.Error("空語系不得被接受")
	}
}

func hasCJK(s string) bool {
	for _, r := range s {
		if r >= 0x4e00 && r <= 0x9fff {
			return true
		}
	}
	return false
}

func ptr[T any](v T) *T { return &v }

type deletingExtractor struct{ f *fixture }

func (e deletingExtractor) Extract(context.Context, string, slots.Set) (slots.Patch, error) {
	purger := retention.New(retention.Deps{
		Preservation: preservation.New(preservation.Deps{DB: e.f.d, Now: func() time.Time { return now }}),
		Parties:      partyfixture.DB(e.f.d), DB: e.f.d, Media: mediatest.NewFake(), Canceller: run.Canceller{DB: e.f.d, Ledger: e.f.ledger(), Jobs: e.f.jobs},
		Now: func() time.Time { return now }, Logger: slog.New(slog.DiscardHandler),
	})
	conversations := conversation.Service{DB: e.f.d, Now: func() time.Time { return now }, Retention: purger}
	if err := conversations.Delete(context.Background(), buyer, e.f.conversation); err != nil {
		return slots.Patch{}, err
	}
	item := "帆布袋"
	return slots.Patch{Item: &item}, nil
}

func TestDeletingTheConversationWhileTheModelRunsWritesNothingBack(t *testing.T) {
	f := newFixture(t)
	id := f.submit("我的電話是 0912345678", uitext.ZhTW)
	if err := f.runWith(context.Background(), id, f.executor(deletingExtractor{f: f})); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"turns", "agent_runs", "agent_run_inputs", "agent_run_events", "conversations", "request_revisions"} {
		if n := f.count("SELECT count(*) FROM procurement." + table); n != 0 {
			t.Errorf("刪除後執行中的回覆寫回了 %s：%d 列", table, n)
		}
	}
}
