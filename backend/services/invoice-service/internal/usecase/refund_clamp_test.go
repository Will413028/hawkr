//go:build !integration

package usecase

import (
	"context"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

func allowancedDoc(alreadyAllowanced int64) domain.Document {
	d := voidableDoc()
	d.AllowanceTotalAmount = alreadyAllowanced
	return d
}

func remainingLines(total int64) []domain.DocumentLine {
	return []domain.DocumentLine{
		{ID: 8001, LineSeq: 1, LineType: "PRODUCT", Description: "有機高麗菜",
			Quantity: 2, UnitPrice: 300, NetAmount: 600, AllowanceableBase: total, TaxCategory: 1},
	}
}

func TestApply_OverCapRefundIsClampedNotRejected(t *testing.T) {
	h := newRefundHarness(t)
	h.docs.lines = remainingLines(300)
	doc := allowancedDoc(700)

	in := refundInput(800)
	in.CumulativeRefundAmount = 1500

	skip, err := h.uc.Apply(context.Background(), in, doc)
	if err != nil {
		t.Fatalf("超額退款被擋下了：%v\n"+
			"§6.3.2.3 逐字：「不得因此擋住折讓」。回 error ⇒ inbox FAILED ⇒ 訊息進 DLQ "+
			"⇒ 買家一張折讓單都拿不到，而 ADM 對 inbox 零可見性。", err)
	}
	if skip != nil {
		t.Fatalf("回了 SKIP（%s）—— 還有 300 元餘額可以折，不該跳過", skip.Disposition)
	}
	if len(h.adjs.inserted) != 1 {
		t.Fatalf("建了 %d 筆 adjustment，want 1", len(h.adjs.inserted))
	}
	got := h.adjs.inserted[0]
	if got.GrossAmount == nil || *got.GrossAmount != 300 {
		t.Errorf("gross = %v，want 300（＝clamp 到剩餘額）", got.GrossAmount)
	}
	if got.NetAmountExTax != nil && got.TaxAmount != nil &&
		*got.NetAmountExTax+*got.TaxAmount != 300 {
		t.Errorf("net+tax = %d，want 300", *got.NetAmountExTax+*got.TaxAmount)
	}
	if len(h.ops.created) != 1 {
		t.Errorf("建了 %d 筆 operation，want 1 —— 沒有它折讓永遠不會被送出", len(h.ops.created))
	}
}

func TestApply_CapReachedSkipsWithDisposition(t *testing.T) {
	h := newRefundHarness(t)
	h.docs.lines = remainingLines(0)
	doc := allowancedDoc(1000)

	in := refundInput(200)
	in.CumulativeRefundAmount = 1200

	skip, err := h.uc.Apply(context.Background(), in, doc)
	if err != nil {
		t.Fatalf("餘額為 0 時回了 error：%v —— 那會讓這則事件無限重試", err)
	}
	if skip == nil {
		t.Fatal("回了 nil skip —— 呼叫端會標 PROCESSED，事後查「為什麼沒有折讓單」只能靠猜")
	}
	if skip.Disposition != codemeta.InvoiceInboxDispositionAllowanceCapReached.Value {
		t.Errorf("disposition = %q，want %q",
			skip.Disposition, codemeta.InvoiceInboxDispositionAllowanceCapReached.Value)
	}
	if !strings.Contains(skip.Reason, "退款本身不受影響") {
		t.Errorf("reason 沒有說明退款不受影響：%q", skip.Reason)
	}
	if len(h.adjs.inserted) != 0 {
		t.Errorf("建了 %d 筆 adjustment —— 0 元折讓單送出必被 AMEGO 拒絕", len(h.adjs.inserted))
	}
}

func TestApply_WithinCapIsUntouched(t *testing.T) {
	h := newRefundHarness(t)
	skip, err := h.uc.Apply(context.Background(), refundInput(300), issuedDoc())
	if err != nil || skip != nil {
		t.Fatalf("正常退款被 clamp 影響了：err=%v skip=%v", err, skip)
	}
	if len(h.adjs.inserted) != 1 || h.adjs.inserted[0].GrossAmount == nil ||
		*h.adjs.inserted[0].GrossAmount != 300 {
		t.Fatalf("正常退款的金額被動過：%+v", h.adjs.inserted)
	}
}

func TestClampTakesTheSmallerOfTwoCeilings(t *testing.T) {
	cases := []struct {
		name          string
		allowanced    int64
		lineBase      int64
		requested     int64
		wantEffective int64
	}{
		{"文件層較緊", 900, 500, 400, 100},
		{"明細層較緊", 500, 120, 400, 120},
		{"都夠 ⇒ 不動", 0, 1000, 400, 400},
		{"文件層已滿", 1000, 300, 400, 0},
		{"反正規化欄漂到負數 ⇒ 折到 0", 1200, 300, 400, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, req := clampAllowanceToRemaining(allowancedDoc(c.allowanced), remainingLines(c.lineBase), c.requested)
			if got != c.wantEffective {
				t.Errorf("effective = %d, want %d", got, c.wantEffective)
			}
			if req != c.requested {
				t.Errorf("requested 回傳被改動：%d, want %d", req, c.requested)
			}
		})
	}
}
