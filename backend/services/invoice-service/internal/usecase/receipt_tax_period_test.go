package usecase

import (
	"testing"
	"time"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

func TestTaxPeriodFor_EmptyForReceipt(t *testing.T) {
	d := time.Date(2026, 9, 2, 0, 0, 0, 0, time.UTC)
	if got := taxPeriodFor(codemeta.InvoiceDocumentKindReceipt.Value, d); got != "" {
		t.Errorf("收據拿到稅期別 %q —— 它不申報也沒有作廢期限，不該有期別", got)
	}
}

func TestTaxPeriodFor_UnchangedForInvoices(t *testing.T) {
	d := time.Date(2026, 9, 2, 0, 0, 0, 0, time.UTC)
	want := domain.TaxPeriodCode(d)
	if want == "" {
		t.Fatal("測試前提壞了：domain.TaxPeriodCode 對正常日期回空字串")
	}
	for _, kind := range []string{
		codemeta.InvoiceDocumentKindB2c.Value,
		codemeta.InvoiceDocumentKindB2b.Value,
	} {
		if got := taxPeriodFor(kind, d); got != want {
			t.Errorf("kind=%s 的期別碼 = %q, want %q", kind, got, want)
		}
	}
}
