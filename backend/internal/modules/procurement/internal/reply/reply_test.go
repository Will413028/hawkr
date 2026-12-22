package reply

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/planner"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/slots"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const zh, en = uitext.ZhTW, uitext.EN

func b(k BlockKind, text string) Block { return Block{k, text} }

func TestRenderParity(t *testing.T) {
	disamb := planner.BuildItemDisambiguation([]planner.ItemCandidate{{CategoryID: categoryID(1), Label: "小白菜"}})
	spec := planner.BuildFor(slots.Spec, slots.Set{})
	cases := []struct {
		name string
		plan planner.Plan
		args Args
		want []Block
	}{
		{"ack and ask required, no facts",
			planner.Plan{Act: planner.AckAndAskRequired}, Args{},
			[]Block{b(Understood, "已收到你的訊息。")}},
		{"ack and ask required, with facts and missing",
			planner.Plan{Act: planner.AckAndAskRequired, Salient: []slots.Recorded{{Key: slots.Item, Value: "寶島梨"}}},
			Args{Missing: []model.SlotKey{slots.DeliveryAddress, slots.Quantity}},
			[]Block{b(Understood, "已記錄：品項：寶島梨"), b(NextStep, "還想請你補充：收件地址、數量")}},
		{"ack and ask optional uses the question prompt",
			planner.Plan{Act: planner.AckAndAskOptional, Question: spec}, Args{},
			[]Block{b(Understood, "好的，主要資訊都到齊了。"), b(NextStep, "有指定的品牌、型號、尺寸或顏色嗎？")}},
		{"correction applied",
			planner.Plan{Act: planner.CorrectionApplied, Salient: []slots.Recorded{{Key: slots.Quantity, Value: "50"}}}, Args{},
			[]Block{b(Understood, "已經幫你更新：數量：50")}},
		{"input rejected",
			planner.Plan{Act: planner.InputRejected}, Args{Rejected: []slots.Rejection{{Key: slots.DeliveryDate, Reason: slots.ReasonDatePast}}},
			[]Block{b(Warning, "有幾個內容我沒辦法直接採用：到貨日期：到貨日不可早於今天"), b(NextStep, "麻煩再確認一下。")}},
		{"request basics ready",
			planner.Plan{Act: planner.RequestBasicsReady}, Args{},
			[]Block{b(Understood, "好的，資料都齊了。"), b(NextStep, "需求已齊，可以開始找候選。")}},
		{"rfq reconfirm required",
			planner.Plan{Act: planner.RfqReconfirmRequired}, Args{},
			[]Block{b(Warning, "需求內容有更新，之前的詢價預覽已經過期。"), b(NextStep, "需要重新確認一次。")}},
		{"publication approval required",
			planner.Plan{Act: planner.PublicationApprovalRequired}, Args{},
			[]Block{b(Complete, "詢價預覽已經準備好了。"), b(Rationale, "等你核准後才會正式送出給賣家。")}},
		{"item needs disambiguation uses the question prompt",
			planner.Plan{Act: planner.ItemNeedsDisambiguation, Question: disamb}, Args{},
			[]Block{b(NextStep, "找到幾個相符的品項，麻煩選一下你要的是哪一個：")}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Render(zh, c.plan, c.args); !reflect.DeepEqual(got, c.want) {
				t.Errorf("\n got %v\nwant %v", got, c.want)
			}
		})
	}
}

func TestEveryActRendersInEveryLocale(t *testing.T) {
	q := planner.BuildFor(slots.Spec, slots.Set{})
	for _, l := range []uitext.Locale{zh, en} {
		for _, act := range planner.All {
			plan := planner.Plan{Act: act, Question: q, Salient: []slots.Recorded{{Key: slots.Item, Value: "梨"}}}
			args := Args{Missing: []model.SlotKey{slots.Unit}, Rejected: []slots.Rejection{{Key: slots.Unit, Reason: slots.ReasonUnitNotAllowed}}}
			blocks := Render(l, plan, args)
			if len(blocks) == 0 {
				t.Errorf("%s/%s: no blocks", l, act)
			}
			for _, blk := range blocks {
				if blk.Kind == "" || strings.TrimSpace(blk.Text) == "" {
					t.Errorf("%s/%s: empty block %+v", l, act, blk)
				}
			}
		}
	}
}

func TestRenderEnglishIsNotChinese(t *testing.T) {
	for _, act := range planner.All {
		plan := planner.Plan{Act: act, Question: planner.BuildFor(slots.Spec, slots.Set{}), Salient: []slots.Recorded{{Key: slots.Item, Value: "pear"}}}
		for _, blk := range Render(en, plan, Args{Missing: []model.SlotKey{slots.Unit}, Rejected: []slots.Rejection{{Key: slots.Unit, Reason: slots.ReasonUnitNotAllowed}}}) {
			for _, r := range blk.Text {
				if r >= 0x4e00 && r <= 0x9fff {
					t.Errorf("%s: en text contains Chinese: %q", act, blk.Text)
					break
				}
			}
		}
	}
}

func TestTextFallbackJoinsWithSpace(t *testing.T) {
	got := TextFallback([]Block{b(Understood, "已收到你的需求。"), b(NextStep, "還想請你補充：收件地址。")})
	if got != "已收到你的需求。 還想請你補充：收件地址。" {
		t.Errorf("got %q", got)
	}
	if TextFallback(nil) != "" {
		t.Error("empty blocks must give an empty string")
	}
}

func TestRejectionReasonsInZhTW(t *testing.T) {
	want := map[slots.Reason]string{
		slots.ReasonEmpty:              "空值，未採用",
		slots.ReasonTruncated:          "超過 200 字，已截斷",
		slots.ReasonQuantityRange:      "數量需介於 1 與 1000000 之間",
		slots.ReasonQuantityNotInteger: "數量請填整數",
		slots.ReasonBudgetRange:        "單價預算需介於 1 與 10000000 元之間",
		slots.ReasonUnitNotAllowed:     "單位不在允許清單內：件、組、箱、包、雙、公斤、公尺",
		slots.ReasonDateFormat:         "日期格式需為 YYYY-MM-DD",
		slots.ReasonDateMissingYear:    "缺少西元年份，請補上年份（例如 2026-08-20）",
		slots.ReasonDatePast:           "到貨日不可早於今天",
		slots.ReasonDateTooFar:         "到貨日不可超過 365 天後",
		slots.ReasonResolutionNoItem:   "品項未確定，無法指定品項分類",
	}
	for reason, text := range want {
		if got := RejectionReason(zh, slots.Rejection{Key: slots.Item, Reason: reason}); got != text {
			t.Errorf("%s = %q, want %q", reason, got, text)
		}
	}
	for _, r := range []slots.Reason{
		slots.ReasonEmpty, slots.ReasonTruncated, slots.ReasonQuantityRange, slots.ReasonQuantityNotInteger, slots.ReasonBudgetRange, slots.ReasonUnitNotAllowed,
		slots.ReasonDateFormat, slots.ReasonDateMissingYear, slots.ReasonDatePast, slots.ReasonDateTooFar,
		slots.ReasonResolutionNoItem, slots.ReasonResolutionNoLabel, slots.ReasonResolutionUnknownKind,
	} {
		for _, l := range []uitext.Locale{zh, en} {
			if got := RejectionReason(l, slots.Rejection{Reason: r}); got == "" || got == string(r) {
				t.Errorf("%s/%s has no text (got %q)", l, r, got)
			}
		}
	}
}

func TestSlotLabelsInZhTW(t *testing.T) {
	want := map[model.SlotKey]string{
		slots.Item: "品項", slots.ItemResolution: "品項分類", slots.Quantity: "數量", slots.Unit: "單位", slots.Spec: "規格",
		slots.BudgetPerUnit: "單價預算", slots.DeliveryAddress: "收件地址", slots.DeliveryDate: "到貨日期",
	}
	for k, w := range want {
		if got := SlotLabel(zh, k); got != w {
			t.Errorf("SlotLabel(%s) = %q, want %q", k, got, w)
		}
		if got := SlotLabel(en, k); got == "" || got == string(k) || got == w {
			t.Errorf("SlotLabel(en, %s) = %q", k, got)
		}
	}
}

func TestQuestionTextParity(t *testing.T) {
	prompts := map[model.SlotKey]string{
		slots.Item: "這次想採購什麼品項？", slots.DeliveryAddress: "要送到哪個縣市與行政區呢？", slots.Spec: "有指定的品牌、型號、尺寸或顏色嗎？",
		slots.BudgetPerUnit: "單價預算大概抓多少？", slots.DeliveryDate: "希望什麼時候送達？",
	}
	for k, w := range prompts {
		if got := Question(zh, planner.BuildFor(k, slots.Set{})).Prompt; got != w {
			t.Errorf("prompt(%s) = %q, want %q", k, got, w)
		}
	}
	both := Question(zh, planner.BuildFor(slots.Quantity, slots.Set{}))
	if both.Prompt != "大概需要多少數量？" {
		t.Errorf("compound prompt = %q", both.Prompt)
	}
	var units []string
	for _, o := range both.UnitOptions {
		units = append(units, o.ID+"="+o.Label)
	}
	if want := []string{"unit-piece=件", "unit-set=組", "unit-box=箱", "unit-pack=包", "unit-pair=雙", "unit-kilogram=公斤", "unit-meter=公尺"}; !reflect.DeepEqual(units, want) {
		t.Errorf("unit options = %v", units)
	}
	followUp := Question(zh, planner.BuildFor(slots.Quantity, slots.Set{Quantity: ptr(int32(5))}))
	if followUp.Prompt != "這批貨要用什麼單位計算？" {
		t.Errorf("unit follow-up prompt = %q", followUp.Prompt)
	}
	address := Question(zh, planner.BuildFor(slots.DeliveryAddress, slots.Set{}))
	if len(address.Options) != 0 || address.AllowFreeText || address.CanSkip {
		t.Errorf("address question = %+v", address)
	}

	choices := Question(zh, planner.BuildItemDisambiguation([]planner.ItemCandidate{{CategoryID: categoryID(18), Label: "有機小白菜"}}))
	if choices.Prompt != "找到幾個相符的品項，麻煩選一下你要的是哪一個：" || choices.Options[0].Label != "有機小白菜" || choices.Options[1].Label != "其他（自己輸入）" {
		t.Errorf("choices = %+v", choices)
	}
	none := Question(zh, planner.BuildItemDisambiguation(nil))
	if none.Prompt != "找不到符合的品項，請描述你要的品項：" || none.Options[0].Label != "自行描述品項" {
		t.Errorf("none = %+v", none)
	}
	if Question(zh, nil) != nil {
		t.Error("nil question must stay nil")
	}
}

func ptr[T any](v T) *T { return &v }

func TestAdjustedValueWarnsInsideTheNormalAct(t *testing.T) {
	plan := planner.Plan{Act: planner.RequestBasicsReady, Adjusted: []slots.Rejection{{Key: slots.Item, Reason: slots.ReasonTruncated}}}
	got := Render(zh, plan, Args{Rejected: plan.Adjusted})
	want := []Block{
		b(Understood, "好的，資料都齊了。"), b(NextStep, "需求已齊，可以開始找候選。"),
		b(Warning, "有幾個內容我調整過了：品項：超過 200 字，已截斷"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
	rejected := planner.Plan{Act: planner.InputRejected, Adjusted: plan.Adjusted}
	args := Args{Rejected: []slots.Rejection{{Key: slots.Item, Reason: slots.ReasonTruncated}, {Key: slots.Unit, Reason: slots.ReasonUnitNotAllowed}}}
	blocks := Render(zh, rejected, args)
	if strings.Contains(blocks[0].Text, "截斷") {
		t.Errorf("the rejection list must not repeat the adjustment: %q", blocks[0].Text)
	}
}

func TestCorrectionCarriesTheNextStep(t *testing.T) {
	salient := []slots.Recorded{{Key: slots.Item, Value: "富士蘋果"}}
	disamb := planner.BuildItemDisambiguation([]planner.ItemCandidate{{CategoryID: categoryID(1), Label: "蘋果"}})
	got := Render(zh, planner.Plan{Act: planner.CorrectionApplied, Salient: salient, Question: disamb}, Args{})
	if len(got) != 2 || got[1].Kind != NextStep || got[1].Text != "找到幾個相符的品項，麻煩選一下你要的是哪一個：" {
		t.Errorf("disambiguation: %v", got)
	}
	got = Render(zh, planner.Plan{Act: planner.CorrectionApplied, Salient: salient, Question: disamb}, Args{Missing: []model.SlotKey{slots.DeliveryAddress, slots.Unit}})
	if len(got) != 2 || got[1].Kind != NextStep || got[1].Text != "找到幾個相符的品項，麻煩選一下你要的是哪一個：" {
		t.Errorf("disambiguation outranks missing required fields: %v", got)
	}
	got = Render(zh, planner.Plan{Act: planner.CorrectionApplied, Salient: salient}, Args{Missing: []model.SlotKey{slots.DeliveryAddress, slots.Unit}})
	if len(got) != 2 || got[1].Kind != NextStep || got[1].Text != "還想請你補充：收件地址、單位" {
		t.Errorf("missing required: %v", got)
	}
	got = Render(zh, planner.Plan{Act: planner.CorrectionApplied, Salient: salient}, Args{})
	if len(got) != 1 {
		t.Errorf("nothing pending: %v", got)
	}
}

func TestRejectedAndCorrectionRepliesEndWithThePendingQuestion(t *testing.T) {
	disamb := planner.BuildItemDisambiguation([]planner.ItemCandidate{{CategoryID: categoryID(1), Label: "蘋果"}})
	rej := Args{Rejected: []slots.Rejection{{Key: slots.DeliveryDate, Reason: slots.ReasonDatePast}}}
	got := Render(zh, planner.Plan{Act: planner.InputRejected, Question: disamb}, rej)
	want := []Block{b(Warning, "有幾個內容我沒辦法直接採用：到貨日期：到貨日不可早於今天"), b(NextStep, "找到幾個相符的品項，麻煩選一下你要的是哪一個：")}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rejected + disambiguation:\n got %v\nwant %v", got, want)
	}
	opt := planner.BuildFor(slots.Spec, slots.Set{})
	got = Render(zh, planner.Plan{Act: planner.InputRejected, Question: opt}, rej)
	if len(got) != 2 || got[1].Text != "麻煩再確認一下。" {
		t.Errorf("rejected with a non-disambiguation question keeps the generic next step: %v", got)
	}
}

func TestCorrectionOptionalQuestionIsTheLastNextStep(t *testing.T) {
	salient := []slots.Recorded{{Key: slots.Quantity, Value: "50"}}
	got := Render(zh, planner.Plan{Act: planner.CorrectionApplied, Salient: salient, Question: planner.BuildFor(slots.Spec, slots.Set{})}, Args{})
	if len(got) != 2 || got[1].Kind != NextStep || got[1].Text != "有指定的品牌、型號、尺寸或顏色嗎？" {
		t.Errorf("optional question: %v", got)
	}
}

func TestEveryUnitHasDisplayTextInBothLocales(t *testing.T) {
	want := map[string][2]string{
		"PIECE": {"件", "pc"}, "SET": {"組", "set"}, "BOX": {"箱", "box"}, "PACK": {"包", "pack"},
		"PAIR": {"雙", "pair"}, "KILOGRAM": {"公斤", "kg"}, "METER": {"公尺", "m"},
	}
	if len(want) != len(slots.AllowedUnits) {
		t.Fatalf("AllowedUnits = %v", slots.AllowedUnits)
	}
	for _, code := range slots.AllowedUnits {
		got := [2]string{
			RecordedValue(zh, slots.Recorded{Key: slots.Unit, Value: code}),
			RecordedValue(en, slots.Recorded{Key: slots.Unit, Value: code}),
		}
		if got != want[code] {
			t.Errorf("%s 的顯示文字 = %v，要 %v", code, got, want[code])
		}
	}
}

func TestTruncationNamesTheLimitOfTheSlot(t *testing.T) {
	for key, want := range map[model.SlotKey]string{slots.Spec: "超過 500 字，已截斷", slots.Item: "超過 200 字，已截斷"} {
		if got := RejectionReason(uitext.ZhTW, slots.Rejection{Key: key, Reason: slots.ReasonTruncated}); got != want {
			t.Errorf("%s = %q，要 %q", key, got, want)
		}
	}
}
