package usecase

import (
	"testing"
	"time"

	"github.com/Will413028/hawkr/go-pkg/codemeta"

	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

func TestCanRequestTaxExtension_MatchesEndpoint20Guard(t *testing.T) {
	pending := codemeta.SellerTaxReviewStatusSelfIssuePending.Value

	cases := []struct {
		name   string
		status string
		count  int32
		want   bool
	}{
		{"SELF_ISSUE_PENDING ＋ 尚未延長 → 可申請", pending, 0, true},
		{"SELF_ISSUE_PENDING ＋ 已延長一次 → 不可（T11 只給一次）", pending, 1, false},

		{"SUBMITTED → 不可（#3021）", codemeta.SellerTaxReviewStatusSubmitted.Value, 0, false},
		{"DRAFT → 不可", codemeta.SellerTaxReviewStatusDraft.Value, 0, false},
		{"APPROVED_INVOICE_REQUIRED → 不可", codemeta.SellerTaxReviewStatusApprovedInvoiceRequired.Value, 0, false},
		{"REJECTED → 不可", codemeta.SellerTaxReviewStatusRejected.Value, 0, false},
		{"未送過審（空狀態）→ 不可", "", 0, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := CanRequestTaxExtension(domain.SellerTaxProfile{
				ReviewStatus:   tc.status,
				ExtensionCount: int16(tc.count),
			})
			if got != tc.want {
				t.Fatalf("canRequestTaxExtension = %v, want %v（旗標與端點 20 的守衛必須一致，"+
					"否則賣家看得到按鈕、按下去回 9321）", got, tc.want)
			}
		})
	}
}

func TestDocumentFileUnavailableReason_NotApplicableBeatsCarrier(t *testing.T) {
	now := time.Date(2026, 9, 4, 0, 0, 0, 0, time.UTC)
	carrier := codemeta.InvoiceCarrierTypeMobileBarcode.Value
	issued := now.Add(-24 * time.Hour)

	cases := []struct {
		name string
		doc  domain.Document
		want string
	}{
		{
			name: "NOT_APPLICABLE ＋ 有載具 ⇒ NOT_APPLICABLE",
			doc: domain.Document{
				Status:      codemeta.InvoiceDocumentStatusNotApplicable.Value,
				CarrierType: &carrier,
			},
			want: FileUnavailableNotApplicable,
		},
		{
			name: "ISSUED ＋ 有載具 ⇒ CARRIER_NOT_WON",
			doc: domain.Document{
				Status:      codemeta.InvoiceDocumentStatusIssued.Value,
				CarrierType: &carrier,
			},
			want: FileUnavailableCarrierNotWon,
		},
		{
			name: "ISSUED ＋ 無載具 ＋ 超過保存期 ⇒ EXPIRED",
			doc: domain.Document{
				Status:           codemeta.InvoiceDocumentStatusIssued.Value,
				ProviderIssuedAt: &issued,
			},
			want: FileUnavailableExpired,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := c.doc
			if c.want == FileUnavailableExpired {
				old := now.Add(-providerFileRetention - time.Hour)
				d.ProviderIssuedAt = &old
			}
			if got := documentFileUnavailableReason(d, now); got != c.want {
				t.Fatalf("reason = %q，want %q", got, c.want)
			}
		})
	}
}

func TestIntakeLimitApplies_PredicateIsReviewStatusNotFieldPresence(t *testing.T) {
	for _, st := range codemeta.AllSellerTaxReviewStatuss {
		p := domain.SellerTaxProfile{
			ReviewStatus:           st.Value,
			PendingOrderLimitCount: 50, PendingOrderLimitAmount: 100000,
		}
		want := st.Value == codemeta.SellerTaxReviewStatusSelfIssuePending.Value ||
			st.Value == codemeta.SellerTaxReviewStatusSupplementRequired.Value
		if got := IntakeLimitApplies(p); got != want {
			t.Errorf("IntakeLimitApplies(%s) = %v，want %v", st.Value, got, want)
		}
	}
	pending := domain.SellerTaxProfile{
		ReviewStatus:           codemeta.SellerTaxReviewStatusSelfIssuePending.Value,
		PendingOrderLimitCount: 50, PendingOrderLimitAmount: 100000,
	}
	if !intakeLimitOf(pending).Applicable {
		t.Fatal("結帳端與讀端的判準分家了")
	}
}
