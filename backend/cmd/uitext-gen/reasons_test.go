package main

import (
	"strings"
	"testing"
)

func withRPCReasons(reasons map[string]Entry, en map[string]Entry) func(*Inputs) {
	return func(in *Inputs) {
		in.Modules = []ModuleInput{{Dir: httpTextDir, Files: map[string]*File{
			"zh-TW": {Reasons: reasons},
			"en":    {Reasons: en},
		}}}
	}
}

func boomEntry() map[string]Entry {
	return map[string]Entry{"BOOM": {Message: "爆炸了", Description: "測試用。"}}
}

func TestReasonSentencesBecomeALookup(t *testing.T) {
	reasons := map[string]Entry{
		"BOOM": {
			Message:     "{count, plural, other {爆炸 {count} 次}}，在 {place}",
			Params:      map[string]ParamSpec{"count": {Type: "integer"}, "place": {Type: "string"}},
			Description: "測試用。",
		},
	}
	_, out := outputs(t, withRPCReasons(reasons, map[string]Entry{"BOOM": {Message: "{count, plural, one {Boom once} other {Boom {count} times}} at {place}"}}))
	src := string(out[httpTextDir+"/text_gen.go"])
	if err := gofmtCheck([]byte(src)); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"func ReasonBoom(l uitext.Locale, a ReasonBoomArgs) uitext.Message",
		"func Reason(l uitext.Locale, reason string, metadata map[string]string) (uitext.Message, bool)",
		`case "BOOM":`,
		`metaInt(metadata, "count")`,
		`metaString(metadata, "place")`,
		"ReasonBoomArgs{Count: p0, Place: p1}",
		"return uitext.Message{}, false",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("text_gen.go 缺 %q\n%s", want, src)
		}
	}
}

func TestReasonSentencesAreNeverEmittedToTheClients(t *testing.T) {
	_, out := outputs(t, withRPCReasons(boomEntry(), map[string]Entry{"BOOM": {Message: "Boom"}}))
	for p, b := range out {
		if strings.HasPrefix(p, tsDir) && strings.Contains(string(b), "爆炸了") {
			t.Errorf("%s 含有 reason 句子，client 只讀 LocalizedMessage", p)
		}
	}
}

func TestReasonKeyThatIsNotANonZeroMemberFails(t *testing.T) {
	for name, key := range map[string]string{"拼錯": "BOMM", "零值": "UNSPECIFIED", "小寫": "boom"} {
		t.Run(name, func(t *testing.T) {
			wantError(t, withRPCReasons(map[string]Entry{key: {Message: "x", Description: "x"}}, nil), "reasons "+key, "不是 ErrorReason 的非零成員")
		})
	}
}

func TestReasonSentencesBelongToTheRPCSetOnly(t *testing.T) {
	wantError(t, func(in *Inputs) {
		in.Modules = []ModuleInput{{Dir: moduleDir, Files: map[string]*File{"zh-TW": {Reasons: boomEntry()}, "en": {}}}}
	}, "reasons 段只在 "+httpTextDir)
	wantError(t, func(in *Inputs) {
		in.Catalog["zh-TW"].Reasons = boomEntry()
	}, "catalog/zh-TW.json：reasons 段只屬於")
}

func TestReasonSentenceNeedsDescriptionAndEveryRequiredLocale(t *testing.T) {
	wantError(t, withRPCReasons(map[string]Entry{"BOOM": {Message: "爆炸了"}}, nil), "reasons.BOOM：缺 description")
	wantError(t, func(in *Inputs) {
		in.Config.Required = []string{"zh-TW", "en"}
		withRPCReasons(boomEntry(), nil)(in)
	}, "en.json reasons.BOOM：缺 required 語系的文字")
}

func TestReasonParamsMustBeUsedAndDeclared(t *testing.T) {
	wantError(t, withRPCReasons(map[string]Entry{"BOOM": {Message: "在 {place}", Description: "x"}}, nil), "沒有宣告的參數 place")
	wantError(t, withRPCReasons(map[string]Entry{"BOOM": {Message: "爆炸", Description: "x", Params: map[string]ParamSpec{"place": {Type: "string"}}}}, nil), "宣告了參數 place")
}

func TestApperrReasonConstantsComeFromTheDescriptor(t *testing.T) {
	_, out := outputs(t, nil)
	src := string(out[apperrDir+"/reasons_gen.go"])
	if err := gofmtCheck([]byte(src)); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"package apperr", `ReasonBoom = Reason{name: "BOOM"}`, "var allReasons = []Reason{", "ReasonBoom,"} {
		if !strings.Contains(src, want) {
			t.Errorf("reasons_gen.go 缺 %q\n%s", want, src)
		}
	}
}

func TestReasonConstantNamesKeepInitialisms(t *testing.T) {
	for in, want := range map[string]string{
		"PROSPECT_TAX_ID_HELD": "ReasonProspectTaxIDHeld",
		"RESTOCK_SKU_IN_STOCK": "ReasonRestockSKUInStock",
		"CRM_TAG_NAME_TAKEN":   "ReasonCrmTagNameTaken",
		"RFQ_RESPONSE_EXPIRED": "ReasonRfqResponseExpired",
	} {
		if got := reasonConstName(in); got != want {
			t.Errorf("reasonConstName(%q) = %q，預期 %q", in, got, want)
		}
	}
}

func TestReviewTableListsEachRequestedReasonWithBothSentences(t *testing.T) {
	m := mustBuild(t, withRPCReasons(boomEntry(), map[string]Entry{"BOOM": {Message: "Boom"}}))
	table, err := m.ReasonReviewTable([]string{"BOOM"})
	if err != nil {
		t.Fatal(err)
	}
	got := string(table)
	for _, want := range []string{"| reason | 模組 | 畫面 | client 動作 | zh-TW | en |", "| `BOOM` |", "爆炸了", "Boom"} {
		if !strings.Contains(got, want) {
			t.Errorf("審稿表缺 %q\n%s", want, got)
		}
	}
	if _, err := m.ReasonReviewTable([]string{"NOPE"}); err == nil {
		t.Error("不存在的 reason 要失敗")
	}
}

func TestEveryNonZeroReasonNeedsExactlyOneSentencePerLocale(t *testing.T) {
	withBOOM := func(zh, en map[string]Entry) func(*Inputs) {
		return func(in *Inputs) {
			in.Modules = []ModuleInput{{Dir: httpTextDir, Files: map[string]*File{"zh-TW": {Reasons: zh}, "en": {Reasons: en}}}}
		}
	}
	enOnly := map[string]Entry{"BOOM": {Message: "Boom"}}
	wantError(t, withBOOM(boomEntry(), nil), "reasons.BOOM：ErrorReason 成員缺 en 句子")
	wantError(t, withBOOM(nil, enOnly), "reasons.BOOM：ErrorReason 成員缺 zh-TW 句子")
	wantError(t, withBOOM(boomEntry(), map[string]Entry{"BOOM": {Message: "  "}}), "reasons.BOOM：ErrorReason 成員缺 en 句子")
	in := validInputs()
	in.Modules = nil
	if _, err := Build(in); err == nil || !strings.Contains(err.Error(), "reasons.BOOM：ErrorReason 成員缺 en 句子") {
		t.Errorf("沒有 rpc 文字集要失敗：%v", err)
	}
	mustBuild(t, withBOOM(boomEntry(), enOnly))
}
