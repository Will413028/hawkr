package turn

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/buyeragent"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const fixtureDir = "../../testdata/legacy"

type fixture struct {
	Scenario string `json:"scenario"`
	Input    struct {
		RPC      string `json:"rpc"`
		Message  string `json:"message"`
		ImageURL string `json:"image_url"`
		BuyerID  int64  `json:"buyer_id"`
	} `json:"input"`
	Backend struct {
		Orders      []fixtureOrder           `json:"orders"`
		OrdersError string                   `json:"orders_error"`
		Details     map[string]fixtureDetail `json:"details"`
		DetailError map[string]string        `json:"detail_error_for"`
	} `json:"fake_tool_backend"`
	Script   []scriptedCall    `json:"scripted_llm"`
	Observed []json.RawMessage `json:"observed_llm_requests"`
	Emitted  []struct {
		Kind      string `json:"kind"`
		Text      string `json:"text"`
		SessionID string `json:"session_id"`
		Code      int    `json:"code"`
		Message   string `json:"message"`
	} `json:"emitted_events"`
	RPC struct {
		StatusCode string `json:"status_code"`
	} `json:"rpc_result"`
}

type fixtureOrder struct {
	OrderNo      string
	Status       string
	SellerName   string
	Amount       int64
	CreateTimeMs int64
	ItemCount    int64
}

type fixtureDetail struct {
	OrderNo        string
	Status         string
	SellerName     string
	ShippingMethod string
	RecipientName  string
	PaymentMethod  string
	Amount         int64
	CreateTimeMs   int64
	ShippingFee    int64
}

type observed struct {
	Agent                 string           `json:"agent"`
	CallIndex             int              `json:"call_index"`
	LastUserTexts         []string         `json:"last_user_texts"`
	FileURIs              []string         `json:"file_uris"`
	FunctionResponsesBack []map[string]any `json:"function_responses_fed_back"`
	HistoryContents       int              `json:"history_contents"`
}

var skippedFixtures = map[string]string{
	"latest_session_after_chat":       "BuyerLatestSession 是 GetLatestAssistantSession（讀 session 歷史），不在輪次執行器；由 internal/history 的測試比對這份 fixture",
	"latest_session_empty":            "BuyerLatestSession 是 GetLatestAssistantSession（讀 session 歷史），不在輪次執行器；由 internal/history 的測試比對這份 fixture",
	"tracking_partial_detail_failure": "追蹤改成一次查詢取得全部包裹，不再逐筆查詳情，沒有「部分失敗」這個狀態；整次失敗由 TestTrackingLookupFailureIsUpstreamUnavailableAndLoggedOnce 守住",
}

var recordedDefaultMessages = map[string]string{
	"BuyerOrders":   "查詢我的訂單",
	"BuyerTracking": "查詢包裹狀態",
}

var toolIDs = map[string]model.Tool{
	"get_my_orders":          model.ToolGetMyOrders,
	"get_buyer_order_detail": model.ToolGetBuyerOrderDetail,
	"track_my_package":       model.ToolTrackMyPackage,
}

var fedBackDeviations = map[string]string{
	"orders_happy_path":                  "status 由中文標籤改為狀態代碼（A9-D15 第 2 點）：「待出貨（物流單已建立，待出貨）」→ PAID、「配送中」→ SHIPPED；create_time_ms 改為台灣時間 placed_at，total（其實是這一頁的筆數）改為 has_more，item_count 改為商品名稱 products",
	"llm_error_after_tool_call":          "同 orders_happy_path",
	"order_detail_via_coordinator":       "同 orders_happy_path：訂單詳情的 status 由標籤改為代碼；欄位移到最上層，刪除新訂單沒有來源的 payment_method，補商品明細與時間",
	"tool_error_assistant_still_replies": "tool 錯誤不再把下游錯誤文字（「查詢訂單失敗: …」）給模型，改為代碼 upstream_unavailable（A9-D15 第 3 點）",
	"tracking_no_packages":               "「目前沒有配送中的包裹」中文句 message 改為代碼 note=no_packages_in_transit；packages 由 null 改為空陣列",
}

var statusLabelToCode = map[string]string{
	"待出貨（物流單已建立，待出貨）": "PAID",
	"配送中": "SHIPPED",
}

func replaceStatusLabels(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			if str, ok := e.(string); ok && k == "status" {
				if code, ok := statusLabelToCode[str]; ok {
					out[k] = code
					continue
				}
			}
			out[k] = replaceStatusLabels(e)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = replaceStatusLabels(e)
		}
		return out
	default:
		return v
	}
}

func recordedOrderList(v any) any {
	m := replaceStatusLabels(v).(map[string]any)
	orders := m["orders"].([]any)
	for _, e := range orders {
		o := e.(map[string]any)
		o["placed_at"] = time.UnixMilli(int64(o["create_time_ms"].(float64))).In(twtime.Taipei).Format(time.RFC3339)
		o["products"] = []any{}
		delete(o, "create_time_ms")
		delete(o, "item_count")
	}
	return map[string]any{"orders": orders, "has_more": false}
}

func recordedOrderDetail(v any) any {
	o := replaceStatusLabels(v).(map[string]any)["result"].(map[string]any)
	o["shipping_fee_twd"] = o["shipping_fee"]
	o["items"] = []any{}
	o["placed_at"] = "2023-11-15T06:13:20+08:00"
	delete(o, "shipping_fee")
	delete(o, "payment_method")
	return o
}

var fedBackSubstitutions = map[string]func(any) any{
	"orders_happy_path":                  recordedOrderList,
	"llm_error_after_tool_call":          recordedOrderList,
	"order_detail_via_coordinator":       recordedOrderDetail,
	"tool_error_assistant_still_replies": func(any) any { return map[string]any{"error": "upstream_unavailable"} },
	"tracking_no_packages":               func(any) any { return map[string]any{"note": "no_packages_in_transit", "packages": []any{}} },
}

func substituteFedBack(scenario string, recorded []map[string]any) []map[string]any {
	sub, ok := fedBackSubstitutions[scenario]
	if !ok {
		return recorded
	}
	out := make([]map[string]any, len(recorded))
	for i, fr := range recorded {
		cp := map[string]any{}
		for k, v := range fr {
			cp[k] = v
		}
		name, _ := fr["name"].(string)
		if toolIDs[name] != 0 {
			cp["response"] = sub(fr["response"])
		}
		out[i] = cp
	}
	return out
}

var statusRemap = map[string]string{
	"tracking_no_packages": "舊 tool 只選狀態 20：fixture 的 30（新集合會選中）改為 COMPLETED，被選中的訂單與原錄製相同",
}

var legacyFixtureStatuses = map[string]string{"20": "PAID", "30": "SHIPPED"}

func loadFixtures(t *testing.T) []fixture {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(fixtureDir, "*.json"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("找不到 fixture：%v", err)
	}
	var out []fixture
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var f fixture
		if err := json.Unmarshal(raw, &f); err != nil {
			t.Fatalf("%s：%v", p, err)
		}
		out = append(out, f)
	}
	return out
}

func (f fixture) observedRequests(t *testing.T) []observed {
	t.Helper()
	var out []observed
	for _, raw := range f.Observed {
		var o observed
		if err := json.Unmarshal(raw, &o); err != nil {
			t.Fatal(err)
		}
		out = append(out, o)
	}
	return out
}

func (f fixture) orders() *fakeOrders {
	o := &fakeOrders{detailErrs: map[string]error{}}
	if f.Backend.OrdersError != "" {
		o.ordersErr = errors.New(f.Backend.OrdersError)
	}
	remap := func(status string) string {
		if _, ok := statusRemap[f.Scenario]; ok && status == "30" {
			return "COMPLETED"
		}
		if code, ok := legacyFixtureStatuses[status]; ok {
			return code
		}
		return status
	}
	for _, x := range f.Backend.Orders {
		x.Status = remap(x.Status)
		o.orders = append(o.orders, buyeragent.Order{OrderNo: x.OrderNo, Status: x.Status, SellerName: x.SellerName, Amount: x.Amount, PlacedAt: time.UnixMilli(x.CreateTimeMs)})
	}
	for i := range o.orders {
		d, ok := f.Backend.Details[o.orders[i].OrderNo]
		if !ok {
			continue
		}
		o.orders[i].ShippingMethod, o.orders[i].RecipientName, o.orders[i].ShippingFee = d.ShippingMethod, d.RecipientName, d.ShippingFee
	}
	for k, msg := range f.Backend.DetailError {
		o.detailErrs[k] = errors.New(msg)
	}
	return o
}

func topicOf(t *testing.T, rpc string) model.Topic {
	t.Helper()
	switch rpc {
	case "BuyerChat":
		return model.TopicChat
	case "BuyerOrders":
		return model.TopicOrders
	case "BuyerTracking":
		return model.TopicTracking
	case "BuyerReturnPolicy":
		return model.TopicReturnPolicy
	}
	t.Fatalf("未知的 rpc %q", rpc)
	return 0
}

func (f fixture) expectedEvents(sessionID string) []model.Event {
	var tools []model.Event
	failedTool := map[string]bool{}
	for _, raw := range f.Observed {
		var o observed
		_ = json.Unmarshal(raw, &o)
		for _, fr := range o.FunctionResponsesBack {
			name, _ := fr["name"].(string)
			if resp, ok := fr["response"].(map[string]any); ok {
				if _, hasErr := resp["error"]; hasErr && toolIDs[name] != 0 {
					failedTool[name] = true
				}
			}
		}
	}
	for _, c := range f.Script {
		for _, ch := range c.Chunks {
			if ch.FunctionCall == nil || toolIDs[ch.FunctionCall.Name] == 0 {
				continue
			}
			tools = append(tools, model.Event{Kind: model.EventToolResult, Tool: toolIDs[ch.FunctionCall.Name], ToolSucceeded: !failedTool[ch.FunctionCall.Name]})
		}
	}
	out := tools
	for _, e := range f.Emitted {
		switch e.Kind {
		case "text":
			out = append(out, model.Event{Kind: model.EventText, Text: e.Text})
		case "error":
			ev := model.Event{Kind: model.EventError}
			switch e.Message {
			case "查詢失敗，請稍後再試。":
				ev.Failure = model.FailureNoOutput
			case "回應中斷，請稍後再試。":
				ev.Failure = model.FailureInterrupted
			}
			out = append(out, ev)
			return out
		case "done":
			sid := e.SessionID
			if sid == "<SESSION_ID>" {
				sid = sessionID
			}
			out = append(out, model.Event{Kind: model.EventFinished, SessionID: sid})
		}
	}
	return out
}

func TestCharacterizationBuyerAssistantMatchesRecordedOldBehavior(t *testing.T) {
	for _, f := range loadFixtures(t) {
		t.Run(f.Scenario, func(t *testing.T) {
			if reason, skip := skippedFixtures[f.Scenario]; skip {
				t.Skip(reason)
			}
			llm := &scriptedLLM{script: f.Script}
			orders := f.orders()
			var (
				obsMu sync.Mutex
				calls []buyeragent.ToolCall
			)
			e := newExecutor(t, llm, orders, func(c *Config) {
				c.ToolObserver = func(tc buyeragent.ToolCall) {
					obsMu.Lock()
					calls = append(calls, tc)
					obsMu.Unlock()
				}
				if f.Scenario == "session_create_failure" {
					c.Sessions = failingSessions{c.Sessions}
				}
			})
			ctx := uitext.WithLocale(context.Background(), uitext.ZhTW)
			message := f.Input.Message
			if message == "" {
				message = recordedDefaultMessages[f.Input.RPC]
			}
			ref, err := e.Submit(ctx, SubmitInput{BuyerID: f.Input.BuyerID, Topic: topicOf(t, f.Input.RPC), Message: message, ImageURL: f.Input.ImageURL})

			switch f.RPC.StatusCode {
			case "InvalidArgument":
				if !errors.Is(err, model.ErrMessageRequired) {
					t.Fatalf("Submit 錯誤 = %v，要 ErrMessageRequired", err)
				}
				if n := len(llm.seen()); n != 0 {
					t.Fatalf("被拒絕的訊息不該呼叫 LLM，呼叫了 %d 次", n)
				}
				return
			case "Internal":
				if !errors.Is(err, model.ErrSessionCreate) {
					t.Fatalf("Submit 錯誤 = %v，要 ErrSessionCreate", err)
				}
				if n := len(llm.seen()); n != 0 {
					t.Fatalf("建立 session 失敗不該呼叫 LLM，呼叫了 %d 次", n)
				}
				return
			}
			if err != nil {
				t.Fatalf("Submit：%v", err)
			}

			got := collect(t, e, f.Input.BuyerID, ref.TurnID, "")
			for i := range got {
				got[i].Cursor = ""
			}
			want := f.expectedEvents(ref.SessionID)
			if !reflect.DeepEqual(got, want) {
				gj, _ := json.MarshalIndent(got, "", " ")
				wj, _ := json.MarshalIndent(want, "", " ")
				t.Fatalf("事件序列不同\n got: %s\nwant: %s", gj, wj)
			}
			obsMu.Lock()
			gotCalls := append([]buyeragent.ToolCall(nil), calls...)
			obsMu.Unlock()
			var wantCalls []buyeragent.ToolCall
			for _, sc := range f.Script {
				for _, ch := range sc.Chunks {
					if ch.FunctionCall != nil && toolIDs[ch.FunctionCall.Name] != 0 {
						var args map[string]any
						if len(ch.FunctionCall.Args) > 0 {
							args = ch.FunctionCall.Args
						}
						wantCalls = append(wantCalls, buyeragent.ToolCall{Tool: toolIDs[ch.FunctionCall.Name], Name: ch.FunctionCall.Name, Args: args})
					}
				}
			}
			if len(gotCalls) != len(wantCalls) {
				t.Fatalf("tool 呼叫 %d 次，錄製是 %d 次：%+v", len(gotCalls), len(wantCalls), gotCalls)
			}
			for i := range gotCalls {
				g, w := gotCalls[i], wantCalls[i]
				if g.Tool != w.Tool || g.Name != w.Name || !reflect.DeepEqual(g.Args, w.Args) {
					t.Errorf("第 %d 次 tool 呼叫 = %+v，錄製是 %+v", i, g, w)
				}
			}
			if f.Input.RPC != "BuyerReturnPolicy" && ref.SessionID == "" {
				t.Fatal("非退貨政策的輪次要有 session ID")
			}

			var gotText, wantText strings.Builder
			for _, ev := range got {
				gotText.WriteString(ev.Text)
			}
			for _, ev := range want {
				wantText.WriteString(ev.Text)
			}
			if gotText.String() != wantText.String() {
				t.Fatalf("文字串接結果不同：%q vs %q", gotText.String(), wantText.String())
			}

			seen := llm.seen()
			obs := f.observedRequests(t)
			if len(seen) != len(f.Script) {
				t.Fatalf("LLM 被呼叫 %d 次，錄製是 %d 次", len(seen), len(f.Script))
			}
			if len(seen) != len(obs) {
				t.Fatalf("LLM 請求 %d 筆，錄製的觀察是 %d 筆", len(seen), len(obs))
			}
			for i, o := range obs {
				s := seen[i]
				if s.Agent != o.Agent {
					t.Errorf("第 %d 次呼叫的 agent = %s，錄製是 %s", i, s.Agent, o.Agent)
				}
				if !reflect.DeepEqual(s.LastUserTexts, o.LastUserTexts) {
					t.Errorf("第 %d 次呼叫的使用者文字 = %v，錄製是 %v", i, s.LastUserTexts, o.LastUserTexts)
				}
				if !reflect.DeepEqual(s.FileURIs, o.FileURIs) {
					t.Errorf("第 %d 次呼叫的檔案 = %v，錄製是 %v", i, s.FileURIs, o.FileURIs)
				}
				if s.HistoryContents != o.HistoryContents {
					t.Errorf("第 %d 次呼叫的歷史長度 = %d，錄製是 %d", i, s.HistoryContents, o.HistoryContents)
				}
				gj, _ := json.Marshal(s.FunctionResponsesBack)
				wj, _ := json.Marshal(substituteFedBack(f.Scenario, o.FunctionResponsesBack))
				if string(gj) != string(wj) && (len(s.FunctionResponsesBack) != 0 || len(o.FunctionResponsesBack) != 0) {
					t.Errorf("第 %d 次呼叫回給 LLM 的 tool 結果不同（已套用 fedBackSubstitutions）\n got: %s\nwant: %s", i, gj, wj)
				}
			}
		})
	}
}

func TestCharacterizationReturnPolicyTextIsTheSharedCatalogText(t *testing.T) {
	for _, f := range loadFixtures(t) {
		if f.Scenario != "return_policy_fixed_text" {
			continue
		}
		want := f.Emitted[0].Text
		got := text.ReturnPolicyTitle(uitext.ZhTW).Text + "\n\n" + text.ReturnPolicyFacts(uitext.ZhTW).Text + "\n\n" + text.ReturnPolicyClosing(uitext.ZhTW).Text
		if got != want {
			t.Fatalf("退貨政策文字與舊固定文案不同\n got: %q\nwant: %q", got, want)
		}
		return
	}
	t.Fatal("找不到 return_policy_fixed_text")
}

func TestEveryFedBackDeviationHasAReasonAndASubstitution(t *testing.T) {
	for name, reason := range fedBackDeviations {
		if reason == "" || fedBackSubstitutions[name] == nil {
			t.Errorf("%s：偏離要有理由與替換", name)
		}
	}
	for name := range fedBackSubstitutions {
		if fedBackDeviations[name] == "" {
			t.Errorf("%s：有替換但沒有理由", name)
		}
	}
}
