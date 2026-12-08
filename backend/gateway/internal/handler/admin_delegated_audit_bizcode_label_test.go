package handler

import (
	"encoding/json"
	"testing"

	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	accountpb "github.com/Will413028/hawkr/go-pkg/proto/account"
)

func TestDelegatedAuditEntryDTO_FillsBizCodeLabel(t *testing.T) {
	got := delegatedAuditEntryDTO(&accountpb.AuditLogEntry{
		Result:  "FAILED",
		BizCode: bizcode.DelegationResourceVersionConflict,
	})

	want := bizcode.Message(bizcode.DelegationResourceVersionConflict)
	if want == "" {
		t.Fatalf("CodeMeta 未登錄 %d 的訊息，生成表可能是空的",
			bizcode.DelegationResourceVersionConflict)
	}
	if got.BizCodeLabel != want {
		t.Fatalf("bizCodeLabel = %q，預期 %q", got.BizCodeLabel, want)
	}
}

func TestDelegatedAuditEntryDTO_BizCodeLabelEmptyWhenUnmapped(t *testing.T) {
	cases := []struct {
		name    string
		result  string
		bizCode int32
	}{
		{"成功列（bizCode 恆為 0）", "SUCCEEDED", 0},
		{"未登錄的碼", "FAILED", 999999},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := delegatedAuditEntryDTO(&accountpb.AuditLogEntry{
				Result:  tc.result,
				BizCode: tc.bizCode,
			})
			if got.BizCodeLabel != "" {
				t.Fatalf("bizCodeLabel = %q，預期空字串", got.BizCodeLabel)
			}
		})
	}
}

func TestDelegatedAuditEntryDTO_BizCodeLabelKeyAlwaysPresent(t *testing.T) {
	raw, err := json.Marshal(delegatedAuditEntryDTO(&accountpb.AuditLogEntry{
		Result:  "SUCCEEDED",
		BizCode: 0,
	}))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if _, ok := decoded["bizCodeLabel"]; !ok {
		t.Fatalf("回應缺少 bizCodeLabel（實際欄位：%s）", raw)
	}
}
