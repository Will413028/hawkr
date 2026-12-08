package usecase

import (
	"testing"

	"github.com/Will413028/hawkr/go-pkg/codemeta"

	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

func TestNormalizeBuyerIdentity_CarrierHiddenCodeMirrorsDisplay(t *testing.T) {
	const b2c = "B2C"

	cases := []struct {
		name    string
		carrier string
		value   string
	}{
		{"手機條碼", "3J0002", "/GHI+.2"},
		{"自然人憑證", "CQ0001", "AB12345678901234"},
		{"光貿會員載具", "amego", "a0911222333"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			draft := &domain.IssueDraft{CarrierType: c.carrier, CarrierValue: c.value}
			ct, id1, id2, donation := normalizeBuyerIdentity(b2c, draft, "")
			if ct != c.carrier {
				t.Errorf("carrierType = %q, want %q", ct, c.carrier)
			}
			if id1 != c.value {
				t.Errorf("顯碼 = %q, want %q", id1, c.value)
			}
			if id2 != c.value {
				t.Errorf("隱碼 = %q, want %q（與顯碼相同）—— 留空會讓 AMEGO 回 3040131，"+
					"每一張帶載具的發票都落 ISSUE_FAILED", id2, c.value)
			}
			if donation != "" {
				t.Errorf("有載具時捐贈碼必須為空（chk_invdoc_exclusive），實得 %q", donation)
			}
		})
	}
}

func TestNormalizeBuyerIdentity_NoCarrierLeavesBothEmpty(t *testing.T) {
	t.Run("捐贈", func(t *testing.T) {
		draft := &domain.IssueDraft{CarrierType: domain.AmegoCarrierNone}
		ct, id1, id2, donation := normalizeBuyerIdentity("B2C", draft, "25885")
		if ct != "" || id1 != "" || id2 != "" {
			t.Errorf("捐贈時載具三欄都要空，實得 (%q,%q,%q)", ct, id1, id2)
		}
		if donation != "25885" {
			t.Errorf("捐贈碼 = %q, want 25885", donation)
		}
	})

	t.Run("B2B 不帶載具", func(t *testing.T) {
		draft := &domain.IssueDraft{CarrierType: "3J0002", CarrierValue: "/GHI+.2"}
		ct, id1, id2, donation := normalizeBuyerIdentity(codemeta.InvoiceDocumentKindB2b.Value, draft, "")
		if ct != "" || id1 != "" || id2 != "" || donation != "" {
			t.Errorf("B2B 四欄都要空，實得 (%q,%q,%q,%q)", ct, id1, id2, donation)
		}
	})

	t.Run("draft 為 nil", func(t *testing.T) {
		ct, id1, id2, donation := normalizeBuyerIdentity("B2C", nil, "25885")
		if ct != "" || id1 != "" || id2 != "" || donation != "" {
			t.Errorf("nil draft 四欄都要空，實得 (%q,%q,%q,%q)", ct, id1, id2, donation)
		}
	})
}
