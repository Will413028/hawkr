package handler

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

var delegatedForbiddenFields = []string{
	"shipmentno", "labelkey", "labelurl", "labelexpireat",
	"odno", "validationno", "partnerid", "pickupstorename",
	"shipmentphotokeys", "receiptphotokeys", "cvsstoreid",
	"transactionid", "providerstatus", "providermessage",
	"refundhistory",
	"review", "isreviewed", "canreview", "reviewdeadline",
	"likecount", "commentcount", "viewcount", "sharecount", "isliked",
	"seotitle", "seodescription", "birthday", "gender", "foodbusinessregno",
	"email", "avatarkey", "avatarurl", "lifecyclestatus", "suspensionreasoncode",
	"overallcertificationstatus", "currentcertificationid",
	"recipientphone", "shippingaddress",
	"imageurl", "imageurls", "logourl", "coverurl", "previewurl",
}

var delegatedForbiddenFieldExceptions = map[string]struct{}{}

func delegatedResponseDTOs() map[string]any {
	return map[string]any{
		"DelegatedAuditLogEntry":          DelegatedAuditLogEntry{},
		"DelegatedSessionSummary":         DelegatedSessionSummary{},
		"DelegatedOperationSessionRecord": DelegatedOperationSessionRecord{},
	}
}

func TestDelegatedDTOs_CarryNoFulfilmentOrFinanceFields(t *testing.T) {
	forbidden := map[string]struct{}{}
	for _, f := range delegatedForbiddenFields {
		forbidden[f] = struct{}{}
	}

	usedExceptions := map[string]bool{}
	for name, dto := range delegatedResponseDTOs() {
		for _, field := range collectJSONFieldNames(reflect.TypeOf(dto), map[reflect.Type]bool{}) {
			if _, bad := forbidden[strings.ToLower(field)]; !bad {
				continue
			}
			key := name + "." + field
			if _, allowed := delegatedForbiddenFieldExceptions[key]; allowed {
				usedExceptions[key] = true
				continue
			}
			t.Errorf("%s 含禁用欄位 %q —— 路徑禁字斷言只掃路徑，DTO 層漏掉它不會 panic、"+
				"不會轉紅，只會靜默把履約／金流／未遮罩 PII 交給代行者", name, field)
		}
	}
	for key := range delegatedForbiddenFieldExceptions {
		if !usedExceptions[key] {
			t.Errorf("例外 %q 已不對應任何 DTO 欄位，請一併移除", key)
		}
	}
}

func TestDelegatedAuditLogEntry_HasNoSnapshotFields(t *testing.T) {
	for _, f := range collectJSONFieldNames(reflect.TypeOf(DelegatedAuditLogEntry{}), map[reflect.Type]bool{}) {
		lower := strings.ToLower(f)
		if strings.Contains(lower, "snapshot") {
			t.Errorf("DelegatedAuditLogEntry 含 %q —— 快照兩欄沒有 API 出口，爭議舉證走維運 SQL", f)
		}
	}
}

func TestDelegatedOperationSessionRecord_FieldSetIsAWhitelist(t *testing.T) {
	want := map[string]bool{
		"sessionId": false, "displayCode": false,
		"target": false, "storeId": false, "sellerAccountId": false, "storeName": false,
		"actor": false, "adminId": false, "displayName": false,
		"reason": false, "code": false, "label": false, "caseReferenceRequired": false,
		"caseReference": false, "capabilities": false,
		"issuedAt": false, "expiresAt": false, "endedAt": false, "status": false,
		"revokedAt": false, "revokedByAdminId": false,
		"revokedByAdminDisplayName": false, "revokeReason": false,
	}
	got := collectJSONFieldNames(reflect.TypeOf(DelegatedOperationSessionRecord{}), map[reflect.Type]bool{})
	for _, f := range got {
		if _, ok := want[f]; !ok {
			t.Errorf("DelegatedOperationSessionRecord 多出欄位 %q —— 這支列的是全平台的代行活動，"+
				"欄位集合是白名單，多抄一欄就是跨店流出且不會有東西轉紅", f)
			continue
		}
		want[f] = true
	}
	for f, seen := range want {
		if !seen {
			t.Errorf("DelegatedOperationSessionRecord 缺少 %q", f)
		}
	}

	for _, f := range got {
		switch strings.ToLower(f) {
		case "operationcredential", "handoffcode", "handoffcodehash", "credentialhash", "idempotencykey":
			t.Errorf("DelegatedOperationSessionRecord 含 %q —— 它是憑證或重放鍵，不是「這次代行做了什麼」的一部分", f)
		}
	}
}

func TestDelegatedRevocationFields_SerialiseAsNullNotAbsent(t *testing.T) {
	for name, v := range map[string]any{
		"DelegatedSessionSummary":         DelegatedSessionSummary{},
		"DelegatedOperationSessionRecord": DelegatedOperationSessionRecord{},
	} {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("marshal %s: %v", name, err)
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("unmarshal %s: %v", name, err)
		}
		for _, key := range []string{"revokedAt", "revokedByAdminId", "revokedByAdminDisplayName", "revokeReason"} {
			got, present := m[key]
			if !present {
				t.Errorf("%s 未撤銷時 %q 整個消失 —— 應為 JSON null（多半是加了 omitempty）", name, key)
				continue
			}
			if got != nil {
				t.Errorf("%s 未撤銷時 %q = %v，應為 null", name, key, got)
			}
		}
	}
}

func collectJSONFieldNames(t reflect.Type, seen map[reflect.Type]bool) []string {
	for t != nil && (t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Array) {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct || seen[t] {
		return nil
	}
	seen[t] = true

	var out []string
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.PkgPath != "" {
			continue
		}
		tag := f.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name := strings.Split(tag, ",")[0]
		if name == "" {
			name = f.Name
		}
		out = append(out, name)
		out = append(out, collectJSONFieldNames(f.Type, seen)...)
	}
	return out
}
