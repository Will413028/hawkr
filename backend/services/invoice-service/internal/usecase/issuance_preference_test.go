package usecase

import (
	"context"
	"testing"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

func TestPrepare_PreferenceOwnershipMismatchGoesToAwaitingManual(t *testing.T) {
	h := newHarness(t, approvedProfile(1), activeAccount())
	in := baseInput()
	in.PreferenceOwnershipMismatch = true

	got, err := h.uc.Prepare(context.Background(), in)
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	if got.DocumentStatus != codemeta.InvoiceDocumentStatusAwaitingManual.Value {
		t.Fatalf("status = %q, want AWAITING_MANUAL（fallback 成無載具照常開票 ＝ 把 IDOR 吞掉）",
			got.DocumentStatus)
	}
	if got.ManualReasonCode != codemeta.InvoiceManualReasonPreferenceOwnershipMismatch.Value {
		t.Fatalf("manual_reason_code = %q, want %q（用 BUYER_INFO_CONFLICT 之類會讓 ADM 看到指錯方向的理由）",
			got.ManualReasonCode, codemeta.InvoiceManualReasonPreferenceOwnershipMismatch.Value)
	}
	if n := len(h.provider.requests); n != 0 {
		t.Fatalf("provider 收到 %d 次請求，歸屬驗證失敗的訂單不得送出", n)
	}
	if got.OperationID != 0 {
		t.Fatalf("AWAITING_MANUAL 不應建立 operation，卻建了 %d", got.OperationID)
	}
	if len(h.docs.awaitingManual) != 1 ||
		h.docs.awaitingManual[0] != codemeta.InvoiceManualReasonPreferenceOwnershipMismatch.Value {
		t.Fatalf("manual_reason_code 未與狀態同一交易寫入：%v", h.docs.awaitingManual)
	}
}

func TestPrepare_PreferenceOwnershipMismatchDoesNotHijackOtherLeaves(t *testing.T) {
	draft := domain.SellerTaxProfile{ReviewStatus: codemeta.SellerTaxReviewStatusDraft.Value}
	h := newHarness(t, draft, activeAccount())
	in := baseInput()
	in.PreferenceOwnershipMismatch = true

	got, err := h.uc.Prepare(context.Background(), in)
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	if got.DocumentStatus == codemeta.InvoiceDocumentStatusAwaitingManual.Value {
		t.Fatalf("LEGACY_MANUAL 的葉節點不該被歸屬錯誤改寫成 AWAITING_MANUAL")
	}
	if got.ManualReasonCode != "" {
		t.Fatalf("manual_reason_code = %q，不開票的葉節點不該帶它", got.ManualReasonCode)
	}
}

func TestPrepare_NoMismatchKeepsHappyPath(t *testing.T) {
	h := newHarness(t, approvedProfile(1), activeAccount())
	in := baseInput()
	in.PreferenceOwnershipMismatch = false

	got, err := h.uc.Prepare(context.Background(), in)
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	if got.DocumentStatus != codemeta.InvoiceDocumentStatusPending.Value {
		t.Fatalf("status = %q, want PENDING", got.DocumentStatus)
	}
	if got.ManualReasonCode != "" {
		t.Fatalf("manual_reason_code = %q, want 空", got.ManualReasonCode)
	}
}
