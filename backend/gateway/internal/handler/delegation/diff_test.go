package delegation

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestProject_DropsUnregisteredFields(t *testing.T) {
	got := Project("storefront", map[string]any{
		"name":        "梨山盛花園",
		"bankAccount": "0123456789",
		"birthday":    "1990-01-01",
	})
	if _, leaked := got["bankAccount"]; leaked {
		t.Error("未登記欄位 bankAccount 進了快照")
	}
	if _, leaked := got["birthday"]; leaked {
		t.Error("未登記欄位 birthday 進了快照")
	}
	if got["name"] != "梨山盛花園" {
		t.Errorf("已登記欄位遺失：%v", got)
	}
}

func TestDiff_ComparesRawValuesNotFormattedOnes(t *testing.T) {
	long := strings.Repeat("甲", 199)
	before := map[string]any{"description": long + "乙"}
	after := map[string]any{"description": long + "丙"}

	fields := Diff("product", Project("product", before), Project("product", after), nil)
	if len(fields) != 1 {
		t.Fatalf("changed_fields 長度 = %d, want 1 —— 只改第 200 字仍是一次真實的內容修改", len(fields))
	}
	if fields[0].GetBefore() == "" || fields[0].GetAfter() == "" {
		t.Error("before/after 不得為空字串")
	}
	if fields[0].GetBefore() != fields[0].GetAfter() {
		t.Logf("顯示值不同（截斷邊界之內），仍屬正確")
	}
}

func TestDiff_UnchangedFieldsAreOmitted(t *testing.T) {
	same := map[string]any{"name": "梨山盛花園", "prize": "2025 十大精品水果"}
	if fields := Diff("storefront", same, same, nil); len(fields) != 0 {
		t.Errorf("未變更的欄位不得進 changed_fields，實得 %d 列", len(fields))
	}
}

func TestDiff_MissingSideRendersEmptyForm(t *testing.T) {
	fields := Diff("product",
		map[string]any{},
		map[string]any{"stockQty": "36", "priceMin": "1280"}, nil)

	byField := map[string]string{}
	for _, f := range fields {
		byField[f.GetField()] = f.GetBefore()
	}
	if byField["stockQty"] != "0 件" {
		t.Errorf("qty 空值形態 = %q, want \"0 件\"", byField["stockQty"])
	}
	if byField["priceMin"] != "NT$ 0" {
		t.Errorf("money 空值形態 = %q, want \"NT$ 0\"", byField["priceMin"])
	}
}

func TestDiff_CreateDoesNotInventZeroCountChanges(t *testing.T) {
	after := Project("product", map[string]any{
		"name":   "檸檬",
		"images": "0",
		"skus":   "0",
	})

	got := map[string]string{}
	for _, f := range Diff("product", map[string]any{}, after, nil) {
		got[f.GetField()] = f.GetBefore() + " → " + f.GetAfter()
	}
	if len(got) != 1 || got["name"] == "" {
		t.Fatalf("changed_fields = %v, want 只有 name 一列", got)
	}

	withImages := Project("product", map[string]any{
		"name":   "檸檬",
		"images": "2",
		"skus":   "0",
	})
	real := map[string]string{}
	for _, f := range Diff("product", map[string]any{}, withImages, nil) {
		real[f.GetField()] = f.GetBefore() + " → " + f.GetAfter()
	}
	if real["images"] != "0 張 → 2 張" {
		t.Errorf("images = %q, want \"0 張 → 2 張\"", real["images"])
	}
	if _, invented := real["skus"]; invented {
		t.Errorf("skus 仍被記成變更：%v", real)
	}
}

func TestDiff_MissingSideMatchingEmptyStringIsNotAChange(t *testing.T) {
	after := map[string]any{"origin": "", "description": "", "name": "檸檬"}
	for _, f := range Diff("product", map[string]any{}, after, nil) {
		if f.GetField() != "name" {
			t.Errorf("%s 被記成 %q → %q，但兩側都是「沒有值」",
				f.GetField(), f.GetBefore(), f.GetAfter())
		}
	}
}

func TestDiff_AbsentAfterMatchingZeroBeforeIsNotAChange(t *testing.T) {
	before := Project("product", map[string]any{"images": "0", "name": "檸檬"})
	got := map[string]bool{}
	for _, f := range Diff("product", before, map[string]any{"name": "有機檸檬"}, nil) {
		got[f.GetField()] = true
	}
	if got["images"] {
		t.Error("images 由「0 張」變成缺席被記成變更，但兩側都是「沒有圖」")
	}
	if !got["name"] {
		t.Error("name 的真實變更遺失")
	}
}

func TestDiff_EnumLabelsComeFromCodeMeta(t *testing.T) {
	fields := Diff("product",
		map[string]any{"status": "4003"},
		map[string]any{"status": "4004"}, nil)
	if len(fields) != 1 {
		t.Fatalf("changed_fields 長度 = %d, want 1", len(fields))
	}
	if fields[0].GetBefore() != "未上架" || fields[0].GetAfter() != "已上架" {
		t.Errorf("enum label = %q → %q, want 未上架 → 已上架", fields[0].GetBefore(), fields[0].GetAfter())
	}
	if fields[0].GetLabel() != "發布狀態" {
		t.Errorf("label = %q, want 發布狀態", fields[0].GetLabel())
	}
}

func TestMarshalSnapshot_OversizeBecomesValidPlaceholder(t *testing.T) {
	huge := map[string]any{"description": strings.Repeat("字", 40000)}
	payload, oversize := MarshalSnapshot(huge)
	if !oversize {
		t.Fatal("40000 個中文字（>64 KB）應判為超限")
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(payload), &decoded); err != nil {
		t.Fatalf("佔位物件不是合法 JSON：%v", err)
	}
	if decoded["_truncated"] != true || decoded["_reason"] != "snapshot_too_large" {
		t.Errorf("佔位物件形狀不正確：%v", decoded)
	}
}

func TestMarshalSnapshot_NormalSizePassesThrough(t *testing.T) {
	payload, oversize := MarshalSnapshot(map[string]any{"name": "梨山盛花園"})
	if oversize {
		t.Fatal("小快照不應判為超限")
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(payload), &decoded); err != nil {
		t.Fatalf("快照不是合法 JSON：%v", err)
	}
	if decoded["name"] != "梨山盛花園" {
		t.Errorf("快照內容不正確：%v", decoded)
	}
}

func TestDiff_OrderRuleTableIsEmpty(t *testing.T) {
	if len(DelegationDiffRules["order"]) != 0 {
		t.Error("order 的規則表必須是空的——訂單面唯讀")
	}
	if fields := Diff("order", map[string]any{"recipientPhone": "0912341234"}, map[string]any{}, nil); len(fields) != 0 {
		t.Error("order 不得產生任何 changed_fields")
	}
}

func TestDiff_UnscopedComparisonInventsChangesForAbsentKeys(t *testing.T) {
	before := Project("storefront", map[string]any{
		"name": "梨山盛花園", "city": "台中市", "district": "和平區",
		"contactPhone": "0911111111", "logoKey": "old.png",
	})
	after := Project("storefront", map[string]any{"logoKey": "new.jpg"})

	if got := len(Diff("storefront", before, after, nil)); got != 5 {
		t.Fatalf("未收窄時 changed_fields 長度 = %d, want 5（1 真 + 4 假）", got)
	}

	scoped := Diff("storefront", before, after, []string{"logoKey"})
	if len(scoped) != 1 || scoped[0].GetField() != "logoKey" {
		t.Fatalf("收窄後 changed_fields = %v, want 只有 logoKey 一列", scoped)
	}
	if scoped[0].GetBefore() != "old.png" || scoped[0].GetAfter() != "new.jpg" {
		t.Errorf("logoKey %q → %q, want old.png → new.jpg", scoped[0].GetBefore(), scoped[0].GetAfter())
	}
}

func TestDiff_ScopeAlsoContainsZeroValuedPresentKeys(t *testing.T) {
	before := Project("product", map[string]any{"status": "4003", "hashtags": "無籽檸檬", "name": "檸檬"})
	after := Project("product", map[string]any{"status": "4004", "hashtags": "", "name": "檸檬"})

	if got := len(Diff("product", before, after, nil)); got != 2 {
		t.Fatalf("未收窄時 changed_fields 長度 = %d, want 2（status 真 + hashtags 假）", got)
	}

	scoped := Diff("product", before, after, ScopeProductStatus())
	if len(scoped) != 1 || scoped[0].GetField() != "status" {
		t.Fatalf("收窄後 changed_fields = %v, want 只有 status 一列（56 號 §6.1.11）", scoped)
	}
}

func TestDiff_NilScopeStillComparesTheWholeRuleTable(t *testing.T) {
	before := Project("product", map[string]any{"name": "檸檬", "images": "3", "origin": "屏東"})
	after := Project("product", map[string]any{"name": "有機檸檬", "images": "5", "origin": "屏東"})

	got := map[string]bool{}
	for _, f := range Diff("product", before, after, nil) {
		got[f.GetField()] = true
	}
	if len(got) != 2 || !got["name"] || !got["images"] {
		t.Errorf("changed_fields = %v, want {name, images}", got)
	}
}

func TestDiffScopes_OnlyReferenceRegisteredFields(t *testing.T) {
	scopes := map[string]struct {
		resourceType string
		fields       []string
	}{
		"ScopeProductStatus": {"product", ScopeProductStatus()},
	}
	for name, sc := range scopes {
		if len(sc.fields) == 0 {
			t.Errorf("%s 回了空集合 —— 空 scope 等於「什麼都不比較」，要全表請用 nil", name)
		}
		seen := map[string]bool{}
		for _, f := range sc.fields {
			if seen[f] {
				t.Errorf("%s 有重複欄位 %q —— 會產出兩列相同的 changed_field", name, f)
			}
			seen[f] = true
			if _, registered := DelegationDiffRules[sc.resourceType][f]; !registered {
				t.Errorf("%s 含未登記欄位 %q（resourceType=%s）—— 它會被 Diff 靜默略過",
					name, f, sc.resourceType)
			}
		}
	}
}

func TestDiffScopes_ReturnFreshSlices(t *testing.T) {
	a := ScopeProductStatus()
	a = append(a, "name")
	_ = a
	if b := ScopeProductStatus(); len(b) != 1 || b[0] != "status" {
		t.Errorf("ScopeProductStatus() 被呼叫端污染：%v", b)
	}
}

func TestDiff_CertificationCodesResolveToLabels(t *testing.T) {
	fields := Diff("product",
		map[string]any{"certifications": "3701"},
		map[string]any{"certifications": "3701、3702"}, nil)
	if len(fields) != 1 {
		t.Fatalf("changed_fields 長度 = %d, want 1", len(fields))
	}
	if fields[0].GetBefore() != "有機農產品" {
		t.Errorf("before = %q, want 有機農產品（不是碼值）", fields[0].GetBefore())
	}
	if fields[0].GetAfter() != "有機農產品、產銷履歷" {
		t.Errorf("after = %q, want 有機農產品、產銷履歷 —— 多值要逐段解析", fields[0].GetAfter())
	}
	if fields[0].GetLabel() != "產品驗證" {
		t.Errorf("label = %q, want 產品驗證", fields[0].GetLabel())
	}
}

func TestDiff_UnknownCertificationSegmentSurvivesAlongsideKnownOnes(t *testing.T) {
	fields := Diff("product",
		map[string]any{"certifications": "3701"},
		map[string]any{"certifications": "3701、9999"}, nil)
	if len(fields) != 1 {
		t.Fatalf("changed_fields 長度 = %d, want 1", len(fields))
	}
	if fields[0].GetAfter() != "有機農產品、9999" {
		t.Errorf("after = %q, want 有機農產品、9999", fields[0].GetAfter())
	}
}

func TestDiff_EveryRegisteredEnumNameResolves(t *testing.T) {
	probes := map[string]string{
		"ProductStatus":         "4004",
		"OrderStatus":           "10",
		"DelegationAuditAction": "PRODUCT_UPDATE",
		"DelegationReasonCode":  "seller_request",
		"CertificationType":     "3701",
	}

	seen := map[string]bool{}
	for resourceType, rules := range DelegationDiffRules {
		for field, rule := range rules {
			if rule.Formatter != FormatterEnum {
				continue
			}
			seen[rule.Arg] = true
			probe, ok := probes[rule.Arg]
			if !ok {
				t.Errorf("%s.%s 用了 enum %q，但本測試沒有對應探針 —— 補一個已知碼值進 probes",
					resourceType, field, rule.Arg)
				continue
			}
			if got := enumLabel(rule.Arg, probe); got == probe {
				t.Errorf("%s.%s：enumLabel(%q, %q) 原樣回傳碼值 —— switch 缺 case，稽核會顯示數字",
					resourceType, field, rule.Arg, probe)
			}
		}
	}

	if len(seen) == 0 {
		t.Fatal("規則表裡一個 FormatterEnum 都沒掃到 —— 斷言空過")
	}
	if !seen["CertificationType"] {
		t.Error("CertificationType 未出現在規則表的任何 enum 欄位")
	}
}
