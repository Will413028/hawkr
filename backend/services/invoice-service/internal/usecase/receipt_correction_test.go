package usecase

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

func TestCanRequestCorrection_FalseForReceipt(t *testing.T) {
	period := "11505"
	receipt := domain.Document{
		DocumentKind:  codemeta.InvoiceDocumentKindReceipt.Value,
		Status:        codemeta.InvoiceDocumentStatusIssued.Value,
		TaxPeriodCode: &period,
	}
	q := (&Query{}).WithClock(func() time.Time {
		return time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	})
	got, err := q.canRequestCorrection(context.Background(), receipt, false)
	if err != nil {
		t.Fatalf("canRequestCorrection: %v", err)
	}
	if got {
		t.Error("收據開了更正入口 —— 那顆按鈕按下去會在 AMEGO 那一段失敗")
	}
}

func TestCanRequestCorrection_ReceiptGuardDoesNotAffectInvoices(t *testing.T) {
	period := "11505"
	q := (&Query{}).WithClock(func() time.Time {
		return time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	})
	base := domain.Document{
		Status:        codemeta.InvoiceDocumentStatusIssued.Value,
		TaxPeriodCode: &period,
	}
	for _, tc := range []struct {
		kind string
		want bool
	}{
		{codemeta.InvoiceDocumentKindReceipt.Value, false},
		{codemeta.InvoiceDocumentKindB2c.Value, true},
		{codemeta.InvoiceDocumentKindB2b.Value, true},
	} {
		doc := base
		doc.DocumentKind = tc.kind
		got, err := q.canRequestCorrection(context.Background(), doc, false)
		if err != nil {
			t.Fatalf("kind=%s: %v", tc.kind, err)
		}
		if got != tc.want {
			t.Errorf("kind=%s canRequestCorrection = %v, want %v", tc.kind, got, tc.want)
		}
	}
}

func TestCorrectionIntake_RejectsReceipt(t *testing.T) {
	u := &CorrectionIntake{deps: CorrectionIntakeDeps{
		Documents: &fakeReceiptDocs{doc: domain.Document{
			ID:           900001,
			DocumentKind: codemeta.InvoiceDocumentKindReceipt.Value,
			Status:       codemeta.InvoiceDocumentStatusIssued.Value,
		}},
	}}
	_, err := u.Submit(context.Background(), SubmitCorrectionRequest{
		OrderNo: "O481452453", BuyerID: 2623900520,
	})
	if err == nil {
		t.Fatal("收據送出更正申請竟然沒有被擋下")
	}
	if !strings.Contains(err.Error(), "收據") {
		t.Errorf("錯誤訊息沒有說明理由：%v", err)
	}
	if !isBizCode(err, int32(bizcode.InvoiceCorrectionNotAllowed)) {
		t.Errorf("業務碼不是 InvoiceCorrectionNotAllowed：%v", err)
	}
}

type fakeReceiptDocs struct {
	domain.DocumentRepository
	doc domain.Document
}

func (f *fakeReceiptDocs) ListOrderDocumentsForBuyer(
	context.Context, string, int64,
) ([]domain.Document, error) {
	return []domain.Document{f.doc}, nil
}

func TestCanRequestCorrection_ClosedBeforeFilingDueIsNotOffered(t *testing.T) {
	period := "11505"
	doc := domain.Document{
		DocumentKind:  codemeta.InvoiceDocumentKindB2c.Value,
		Status:        codemeta.InvoiceDocumentStatusIssued.Value,
		TaxPeriodCode: &period,
	}
	taipeiNoon := func(y int, m time.Month, d int) time.Time {
		return time.Date(y, m, d, 4, 0, 0, 0, time.UTC)
	}
	for _, tc := range []struct {
		name string
		now  time.Time
		want bool
	}{
		{"期中（未申報）⇒ 開入口", taipeiNoon(2026, 10, 15), true},
		{"期末當天仍在期內 ⇒ 開入口", taipeiNoon(2026, 10, 31), true},
		{"期末後第 1 天（UNKNOWN）⇒ 不開", taipeiNoon(2026, 11, 1), false},
		{"期末後第 3 天（UNKNOWN）⇒ 不開", taipeiNoon(2026, 11, 3), false},
		{"關帳牆當天（UNKNOWN）⇒ 不開", taipeiNoon(2026, 11, 5), false},
		{"關帳牆之後 ⇒ 不開", taipeiNoon(2026, 11, 6), false},
		{"申報期限之後 ⇒ 不開", taipeiNoon(2026, 11, 20), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := (&Query{}).WithClock(func() time.Time { return tc.now })
			got, err := q.canRequestCorrection(context.Background(), doc, false)
			if err != nil {
				t.Fatalf("canRequestCorrection: %v", err)
			}
			if got != tc.want {
				t.Fatalf("canRequestCorrection = %v, want %v —— "+
					"讀端與寫端的窗口不一致時，買家看到的是一顆按下去必定失敗的按鈕", got, tc.want)
			}
		})
	}
}
