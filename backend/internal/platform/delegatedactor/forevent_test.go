package delegatedactor

import (
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestForEventDerivesADistinctDeterministicAuditID(t *testing.T) {
	a := &Actor{SessionID: ids.MustParse[ids.DelegationSessionID]("0196a2b0-0000-7000-8000-000000000009"), RequestID: "r", AuditID: ids.New[ids.AdminAuditLogID](uuid.New)}
	p := a.ForEvent("publish")
	if p.AuditID == a.AuditID || p.AuditID != a.ForEvent("publish").AuditID || p.AuditID == a.ForEvent("other").AuditID {
		t.Fatalf("派生 ID %s、原 ID %s", p.AuditID, a.AuditID)
	}
	if p.SessionID != a.SessionID || p.RequestID != "r" || p == a {
		t.Fatalf("其餘欄位要原樣帶過：%+v", p)
	}
	if (*Actor)(nil).ForEvent("x") != nil {
		t.Fatal("nil 代行者派生後仍是 nil")
	}
	if z := (&Actor{}).ForEvent("x"); !z.AuditID.IsZero() {
		t.Fatalf("沒有預先產生的 ID 時保持空值，讓稽核自己產生：%s", z.AuditID)
	}
}
