package usecase

import (
	"testing"
	"time"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	"github.com/Will413028/hawkr/go-pkg/timeutil"

	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

func TestBuildReissueDocument_LegalDateFieldsComputedAtReissue(t *testing.T) {
	tpe := timeutil.LocationTaipei
	origDate := time.Date(2026, 6, 15, 0, 0, 0, 0, tpe)
	origDeadline := time.Date(2026, 6, 17, 23, 59, 59, 0, tpe).UTC()
	origPeriod := "11503"
	now := time.Date(2026, 9, 2, 3, 0, 0, 0, time.UTC)

	orig := domain.Document{
		ID:                  111,
		IssuerID:            222,
		DocumentKind:        codemeta.InvoiceDocumentKindB2c.Value,
		FulfillmentMode:     codemeta.InvoiceFulfillmentModeAmegoAuto.Value,
		SnapshotVersion:     1,
		TaxRateBps:          domain.TaxRateBps,
		InvoiceDateTaipei:   &origDate,
		TaxPeriodCode:       &origPeriod,
		StatutoryDeadlineAt: &origDeadline,
	}
	revised := domain.ReviseDocumentSnapshot{
		RecipientType:  codemeta.InvoiceRecipientTypeBuyer.Value,
		RecipientName:  "買家",
		RecipientTaxID: domain.B2CBuyerIdentifier,
	}
	lines := []domain.NewDocumentLine{{
		LineSeq: 1, LineType: codemeta.InvoiceLineTypeProduct.Value,
		Description: "商品", Quantity: 1, UnitPrice: 100, NetAmount: 100,
		TaxCategory: int16(domain.TaxCategoryTaxable),
	}}

	got := buildReissueDocument(999, orig, revised, lines, "O123456789", 2, now)

	wantDate := domain.InvoiceDateTaipei(now)
	wantPeriod := domain.TaxPeriodCode(wantDate)

	if got.InvoiceDateTaipei == nil {
		t.Fatal("InvoiceDateTaipei 為 nil —— 重開票沒有法定開立日，期別彙總會漏掉它，" +
			"且該票再也不能被更正（#3010）")
	}
	if !got.InvoiceDateTaipei.Equal(wantDate) {
		t.Errorf("InvoiceDateTaipei = %v, want %v（重開當下）", *got.InvoiceDateTaipei, wantDate)
	}
	if got.TaxPeriodCode != wantPeriod {
		t.Errorf("TaxPeriodCode = %q, want %q", got.TaxPeriodCode, wantPeriod)
	}
	if got.StatutoryDeadlineAt == nil {
		t.Fatal("StatutoryDeadlineAt 為 nil —— chk_invdoc_deadline_presence 會當場 23514")
	}

	if got.InvoiceDateTaipei.Equal(origDate) {
		t.Errorf("InvoiceDateTaipei 複製了原票的 %v —— 新票會落在已申報的期別裡", origDate)
	}
	if got.TaxPeriodCode == origPeriod {
		t.Errorf("TaxPeriodCode 複製了原票的 %q", origPeriod)
	}
	if got.StatutoryDeadlineAt.Equal(origDeadline) {
		t.Errorf("StatutoryDeadlineAt 複製了原票的 %v", origDeadline)
	}

	if !got.StatutoryDeadlineAt.After(got.IssueNotBefore) {
		t.Errorf("StatutoryDeadlineAt(%v) 不晚於 IssueNotBefore(%v) —— chk_invdoc_deadline 會 23514",
			*got.StatutoryDeadlineAt, got.IssueNotBefore)
	}
}

func TestBuildReissueDocument_DeadlineFollowsRecomputedKind(t *testing.T) {
	now := time.Date(2026, 9, 2, 3, 0, 0, 0, time.UTC)
	origDate := time.Date(2026, 9, 1, 0, 0, 0, 0, timeutil.LocationTaipei)
	origPeriod := "11505"
	origDeadline := time.Date(2026, 9, 3, 23, 59, 59, 0, timeutil.LocationTaipei).UTC()

	orig := domain.Document{
		ID: 111, IssuerID: 222,
		DocumentKind:    codemeta.InvoiceDocumentKindB2c.Value,
		FulfillmentMode: codemeta.InvoiceFulfillmentModeAmegoAuto.Value,
		SnapshotVersion: 1, TaxRateBps: domain.TaxRateBps,
		InvoiceDateTaipei: &origDate, TaxPeriodCode: &origPeriod,
		StatutoryDeadlineAt: &origDeadline,
	}
	revised := domain.ReviseDocumentSnapshot{
		RecipientType:  codemeta.InvoiceRecipientTypeBuyer.Value,
		RecipientName:  "某某公司",
		RecipientTaxID: "77777177",
	}
	lines := []domain.NewDocumentLine{{
		LineSeq: 1, LineType: codemeta.InvoiceLineTypeProduct.Value,
		Description: "商品", Quantity: 1, UnitPrice: 105, NetAmount: 105,
		TaxCategory: int16(domain.TaxCategoryTaxable),
	}}

	got := buildReissueDocument(999, orig, revised, lines, "O123456789", 2, now)

	if got.DocumentKind != codemeta.InvoiceDocumentKindB2b.Value {
		t.Fatalf("DocumentKind = %q, want B2B（前置條件沒成立，本測試就沒有鑑別力）", got.DocumentKind)
	}
	wantDeadline, ok := domain.StatutoryDeadline(domain.InvoiceDateTaipei(now),
		codemeta.InvoiceDocumentKindB2b.Value)
	if !ok {
		t.Fatal("StatutoryDeadline 對 B2B 回 false")
	}
	if got.StatutoryDeadlineAt == nil || !got.StatutoryDeadlineAt.Equal(wantDeadline) {
		t.Errorf("StatutoryDeadlineAt = %v, want %v（B2B 是 7 個自然日，不是原票 B2C 的 2 日）",
			got.StatutoryDeadlineAt, wantDeadline)
	}
}

func TestBuildReissueDocument_PaidAtIsCopiedNotRecomputed(t *testing.T) {
	tpe := timeutil.LocationTaipei
	paid := time.Date(2026, 6, 15, 3, 21, 0, 0, time.UTC)
	origDate := time.Date(2026, 6, 15, 0, 0, 0, 0, tpe)
	origPeriod := "11503"
	origDeadline := time.Date(2026, 6, 17, 23, 59, 59, 0, tpe).UTC()
	now := time.Date(2026, 9, 2, 3, 0, 0, 0, time.UTC)

	orig := domain.Document{
		ID: 111, IssuerID: 222,
		DocumentKind:    codemeta.InvoiceDocumentKindB2c.Value,
		FulfillmentMode: codemeta.InvoiceFulfillmentModeAmegoAuto.Value,
		SnapshotVersion: 1, TaxRateBps: domain.TaxRateBps,
		InvoiceDateTaipei: &origDate, TaxPeriodCode: &origPeriod,
		StatutoryDeadlineAt: &origDeadline,
		PaidAt:              &paid,
	}
	revised := domain.ReviseDocumentSnapshot{
		RecipientType:  codemeta.InvoiceRecipientTypeBuyer.Value,
		RecipientName:  "買家",
		RecipientTaxID: domain.B2CBuyerIdentifier,
	}
	lines := []domain.NewDocumentLine{{
		LineSeq: 1, LineType: codemeta.InvoiceLineTypeProduct.Value,
		Description: "商品", Quantity: 1, UnitPrice: 100, NetAmount: 100,
		TaxCategory: int16(domain.TaxCategoryTaxable),
	}}

	got := buildReissueDocument(999, orig, revised, lines, "O123456789", 2, now)

	if got.PaidAt == nil {
		t.Fatal("PaidAt 為 nil —— 賣家在 S06 看不到這張重開票對應的款項何時入帳（#3019）")
	}
	if !got.PaidAt.Equal(paid) {
		t.Errorf("PaidAt = %v, want %v（原票的收款時點）", *got.PaidAt, paid)
	}
	if got.PaidAt.Equal(now) || got.PaidAt.Equal(got.IssueNotBefore) {
		t.Errorf("PaidAt 被重算成重開當下（%v）—— 它問的是錢什麼時候進來，不是憑證什麼時候開",
			*got.PaidAt)
	}
}
