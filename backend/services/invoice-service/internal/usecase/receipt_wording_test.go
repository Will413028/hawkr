package usecase

import (
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
)

func TestReceiptStateNotices_NeverSayInvoice(t *testing.T) {
	receiptKind := codemeta.InvoiceDocumentKindReceipt.Value
	for state := range receiptStateNotices {
		got := StateNoticeFor(receiptKind, state)
		if strings.Contains(got, "發票") {
			t.Errorf("收據 state=%s 的文案含「發票」：%q", state, got)
		}
		if got == "" {
			t.Errorf("收據 state=%s 沒有文案", state)
		}
	}
	if strings.Contains(ShippingFeeNoticeFor(receiptKind), "發票") {
		t.Errorf("收據的運費說明含「發票」：%q", ShippingFeeNoticeFor(receiptKind))
	}
}

func TestInvoiceStateNotices_Unchanged(t *testing.T) {
	for _, kind := range []string{codemeta.InvoiceDocumentKindB2c.Value, codemeta.InvoiceDocumentKindB2b.Value, ""} {
		if got := StateNoticeFor(kind, orderInvoiceStateIssued); !strings.Contains(got, "發票") {
			t.Errorf("kind=%q 的已開立文案不再提發票：%q", kind, got)
		}
		if got := ShippingFeeNoticeFor(kind); got != ShippingFeeNotice {
			t.Errorf("kind=%q 的運費說明被改動：%q", kind, got)
		}
	}
}

func TestCarrierSummary_SuppressedForReceipt(t *testing.T) {
	const mobileBarcode = domain.AmegoCarrierMobileBarcode
	if got, ct := carrierPresentationOf(
		codemeta.InvoiceDocumentKindReceipt.Value, mobileBarcode, "/DEF5678", "0000000000"); got != "" || ct != "" {
		t.Errorf("收據仍顯示載具 summary=%q type=%q", got, ct)
	}
	if got, ct := carrierPresentationOf(
		codemeta.InvoiceDocumentKindB2c.Value, mobileBarcode, "/DEF5678", "0000000000"); got != "/DEF5678" ||
		ct != codemeta.InvoiceCarrierTypeMobileBarcode.Value {
		t.Errorf("B2C 的載具被誤擋：summary=%q type=%q", got, ct)
	}
	if got, ct := carrierPresentationOf(
		codemeta.InvoiceDocumentKindB2b.Value, "", "", "77777177"); got != "77777177" || ct != "" {
		t.Errorf("B2B 的統編摘要被誤擋：summary=%q type=%q", got, ct)
	}
}

func TestCarrierPresentation_TaxIdIsNotACarrier(t *testing.T) {
	summary, carrierType := carrierPresentationOf(
		codemeta.InvoiceDocumentKindB2b.Value,
		"",
		"",
		"22223223",
	)
	if summary != "22223223" {
		t.Errorf("summary = %q，want 統編 —— 裁決 B 明訂統編摘要要留著", summary)
	}
	if carrierType != "" {
		t.Fatalf("carrierType = %q，want 空字串 —— 統編不是載具。"+
			"非空會讓前端把「買受人統編」標成「載具」，那正是 #3084", carrierType)
	}
}

func TestCarrierTypeFromAmegoCoversEveryCarrier(t *testing.T) {
	for _, ct := range codemeta.AllInvoiceCarrierTypes {
		if !domain.CarrierUsesAmegoCarrierField(ct) {
			continue
		}
		amego, ok := domain.CarrierTypeToAmego(ct)
		if !ok || amego == "" {
			t.Fatalf("%s 宣稱會帶 AMEGO CarrierType，卻換不出詞彙", ct.Value)
		}
		back, ok := domain.CarrierTypeFromAmego(amego)
		if !ok || back.Value != ct.Value {
			t.Errorf("%s → %q → 換不回來（got %q ok=%v）—— "+
				"carrier_type 對這種載具會回空，前端會把它標成買受人統編",
				ct.Value, amego, back.Value, ok)
		}
	}
}
