package domain

import (
	"testing"
	"time"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
)

func cutover(t time.Time) *time.Time { return &t }

func baseInput() FulfillmentInput {
	past := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	return FulfillmentInput{
		TotalActualAmount:   1000,
		SellerReviewStatus:  codemeta.SellerTaxReviewStatusApprovedInvoiceRequired.Value,
		ProviderStatus:      codemeta.InvoiceProviderAccountStatusActive.Value,
		AutomationCutoverAt: cutover(past),
		InvoiceDate:         time.Date(2026, time.August, 29, 0, 0, 0, 0, time.UTC),
	}
}

func TestResolveFulfillmentMode(t *testing.T) {
	cases := []struct {
		name       string
		mutate     func(*FulfillmentInput)
		mode       string
		kind       string
		status     string
		naReason   string
		manualCode string
	}{
		{"零元訂單", func(in *FulfillmentInput) { in.TotalActualAmount = 0 },
			codemeta.InvoiceFulfillmentModeLegacyManual.Value,
			codemeta.InvoiceDocumentKindB2c.Value,
			codemeta.InvoiceDocumentStatusNotApplicable.Value,
			codemeta.InvoiceNotApplicableReasonZeroAmount.Value, ""},
		{"免用統一發票 ＋ 已授權 ⇒ 平台代製收據待產製", func(in *FulfillmentInput) {
			in.SellerReviewStatus = codemeta.SellerTaxReviewStatusApprovedInvoiceExempt.Value
			in.SellerReceiptAuthorized = true
		},
			codemeta.InvoiceFulfillmentModePlatformReceipt.Value,
			codemeta.InvoiceDocumentKindReceipt.Value,
			codemeta.InvoiceDocumentStatusPending.Value,
			"", ""},
		{"免用統一發票 ＋ 未授權 ⇒ 轉人工催授權", func(in *FulfillmentInput) {
			in.SellerReviewStatus = codemeta.SellerTaxReviewStatusApprovedInvoiceExempt.Value
			in.SellerReceiptAuthorized = false
		},
			codemeta.InvoiceFulfillmentModePlatformReceipt.Value,
			codemeta.InvoiceDocumentKindReceipt.Value,
			codemeta.InvoiceDocumentStatusAwaitingManual.Value,
			"", codemeta.InvoiceManualReasonReceiptAuthMissing.Value},
		{"具結待審 ⇒ 賣家自行開立", func(in *FulfillmentInput) {
			in.SellerReviewStatus = codemeta.SellerTaxReviewStatusSelfIssuePending.Value
		},
			codemeta.InvoiceFulfillmentModeSellerSelfIssue.Value,
			codemeta.InvoiceDocumentKindB2c.Value,
			codemeta.InvoiceDocumentStatusNotApplicable.Value,
			codemeta.InvoiceNotApplicableReasonSelfIssue.Value, ""},
		{"資格未核准 ⇒ LEGACY_MANUAL", func(in *FulfillmentInput) {
			in.SellerReviewStatus = codemeta.SellerTaxReviewStatusUnderReview.Value
		},
			codemeta.InvoiceFulfillmentModeLegacyManual.Value,
			codemeta.InvoiceDocumentKindB2c.Value,
			codemeta.InvoiceDocumentStatusNotApplicable.Value,
			codemeta.InvoiceNotApplicableReasonTaxProfileNotApproved.Value, ""},
		{"provider 被停權 ⇒ PROVIDER_NOT_ACTIVE", func(in *FulfillmentInput) {
			in.ProviderStatus = codemeta.InvoiceProviderAccountStatusSuspended.Value
		},
			codemeta.InvoiceFulfillmentModeLegacyManual.Value,
			codemeta.InvoiceDocumentKindB2c.Value,
			codemeta.InvoiceDocumentStatusNotApplicable.Value,
			codemeta.InvoiceNotApplicableReasonProviderNotActive.Value, ""},
		{"切點未設定", func(in *FulfillmentInput) { in.AutomationCutoverAt = nil },
			codemeta.InvoiceFulfillmentModeLegacyManual.Value,
			codemeta.InvoiceDocumentKindB2c.Value,
			codemeta.InvoiceDocumentStatusNotApplicable.Value,
			codemeta.InvoiceNotApplicableReasonCutoverNotReached.Value, ""},
		{"發票日早於切點", func(in *FulfillmentInput) {
			in.AutomationCutoverAt = cutover(time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC))
		},
			codemeta.InvoiceFulfillmentModeLegacyManual.Value,
			codemeta.InvoiceDocumentKindB2c.Value,
			codemeta.InvoiceDocumentStatusNotApplicable.Value,
			codemeta.InvoiceNotApplicableReasonCutoverNotReached.Value, ""},
		{"平台出資券 ⇒ AWAITING_MANUAL", func(in *FulfillmentInput) { in.HasPlatformFundedDiscount = true },
			codemeta.InvoiceFulfillmentModeAmegoAuto.Value,
			codemeta.InvoiceDocumentKindB2c.Value,
			codemeta.InvoiceDocumentStatusAwaitingManual.Value, "",
			codemeta.InvoiceManualReasonPlatformFundedDiscount.Value},
		{"和單訂單", func(in *FulfillmentInput) { in.IsConsolidatedOrder = true },
			codemeta.InvoiceFulfillmentModeAmegoAuto.Value,
			codemeta.InvoiceDocumentKindB2c.Value,
			codemeta.InvoiceDocumentStatusAwaitingManual.Value, "",
			codemeta.InvoiceManualReasonConsolidatedOrder.Value},
		{"混合稅別", func(in *FulfillmentInput) { in.HasMixedTaxCategory = true },
			codemeta.InvoiceFulfillmentModeAmegoAuto.Value,
			codemeta.InvoiceDocumentKindB2c.Value,
			codemeta.InvoiceDocumentStatusAwaitingManual.Value, "",
			codemeta.InvoiceManualReasonMixedTaxCategory.Value},
		{"B2C happy path", func(*FulfillmentInput) {},
			codemeta.InvoiceFulfillmentModeAmegoAuto.Value,
			codemeta.InvoiceDocumentKindB2c.Value,
			codemeta.InvoiceDocumentStatusPending.Value, "", ""},
		{"B2B happy path", func(in *FulfillmentInput) { in.BuyerHasTaxID = true },
			codemeta.InvoiceFulfillmentModeAmegoAuto.Value,
			codemeta.InvoiceDocumentKindB2b.Value,
			codemeta.InvoiceDocumentStatusPending.Value, "", ""},
		{"DEGRADED 仍可自動開", func(in *FulfillmentInput) {
			in.ProviderStatus = codemeta.InvoiceProviderAccountStatusDegraded.Value
		},
			codemeta.InvoiceFulfillmentModeAmegoAuto.Value,
			codemeta.InvoiceDocumentKindB2c.Value,
			codemeta.InvoiceDocumentStatusPending.Value, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := baseInput()
			c.mutate(&in)
			got := ResolveFulfillmentMode(in)
			want := FulfillmentDecision{
				FulfillmentMode: c.mode, DocumentKind: c.kind, DocumentStatus: c.status,
				NotApplicableReason: c.naReason, ManualReasonCode: c.manualCode,
			}
			if got != want {
				t.Fatalf("got %+v\nwant %+v", got, want)
			}
		})
	}
}

func TestResolveFulfillmentMode_ProviderStatusIsNotOptional(t *testing.T) {
	for _, status := range []string{
		codemeta.InvoiceProviderAccountStatusNotConfigured.Value,
		codemeta.InvoiceProviderAccountStatusCredentialSubmitted.Value,
		codemeta.InvoiceProviderAccountStatusCredentialVerifying.Value,
		codemeta.InvoiceProviderAccountStatusInvalidCredential.Value,
		codemeta.InvoiceProviderAccountStatusProviderRejected.Value,
		codemeta.InvoiceProviderAccountStatusProviderUnavailable.Value,
		codemeta.InvoiceProviderAccountStatusRotationPending.Value,
		codemeta.InvoiceProviderAccountStatusSuspended.Value,
		codemeta.InvoiceProviderAccountStatusRevoked.Value,
		codemeta.InvoiceProviderAccountStatusNotStarted.Value,
		codemeta.InvoiceProviderAccountStatusConfigError.Value,
	} {
		in := baseInput()
		in.ProviderStatus = status
		if got := ResolveFulfillmentMode(in); got.FulfillmentMode == codemeta.InvoiceFulfillmentModeAmegoAuto.Value {
			t.Errorf("provider status %s must not reach AMEGO_AUTO", status)
		}
	}
}

func TestResolveFulfillmentMode_UnknownReviewStatusIsDenyByDefault(t *testing.T) {
	in := baseInput()
	in.SellerReviewStatus = "SOME_FUTURE_STATUS"
	got := ResolveFulfillmentMode(in)
	if got.FulfillmentMode != codemeta.InvoiceFulfillmentModeLegacyManual.Value ||
		got.NotApplicableReason != codemeta.InvoiceNotApplicableReasonTaxProfileNotApproved.Value {
		t.Fatalf("got %+v", got)
	}
}

func TestSelfIssueEffectiveMatchesFulfillmentDecision(t *testing.T) {
	if len(codemeta.AllSellerTaxReviewStatuss) == 0 {
		t.Fatal("值域是空的，這支測試沒有鑑別力")
	}
	seenTrue := false
	for _, st := range codemeta.AllSellerTaxReviewStatuss {
		in := baseInput()
		in.SellerReviewStatus = st.Value
		selfIssuedByTree := ResolveFulfillmentMode(in).FulfillmentMode ==
			codemeta.InvoiceFulfillmentModeSellerSelfIssue.Value
		effective := SellerTaxProfile{ReviewStatus: st.Value}.SelfIssueEffective()
		if effective != selfIssuedByTree {
			t.Fatalf("%s：SelfIssueEffective=%v 但決策樹判 SELLER_SELF_ISSUE=%v —— "+
				"畫面的法律告知與後端行為分岔了", st.Value, effective, selfIssuedByTree)
		}
		seenTrue = seenTrue || effective
	}
	if !seenTrue {
		t.Fatal("整個值域都是 false ⇒ 兩邊一起壞掉也會通過，這支測試沒有鑑別力")
	}
}
