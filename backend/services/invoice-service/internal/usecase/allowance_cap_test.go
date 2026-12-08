//go:build !integration

package usecase

import (
	"context"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	"github.com/Will413028/hawkr/invoice-service/internal/client/amego"
)

func TestAllowance_CompleteRollsBackWhenAllowanceCapExceeded(t *testing.T) {
	h := newAllowanceHarness(t)
	ctx := context.Background()

	h.docs.doc.AllowanceTotalAmount = 900
	h.adjs.adj.Status = codemeta.InvoiceAdjustmentStatusWaitingConfirmation.Value

	snapshot := h.ops.op
	snapshot.Status = codemeta.InvoiceOperationStatusWaitingConfirmation.Value
	h.ops.op.Status = codemeta.InvoiceOperationStatusProviderStatusRecheck.Value
	h.prov.allowanceQueryFn = func(no string) (*amego.AllowanceDetail, error) {
		return &amego.AllowanceDetail{AllowanceNumber: no}, nil
	}

	err := h.uc.ConfirmAllowance(ctx, snapshot)
	if err == nil {
		t.Fatal("落帳超過發票金額卻回 nil —— 交易會 commit，" +
			"allowance_total_amount 停在舊值而 adjustment 已 COMPLETED，零錯誤零告警")
	}
	if !strings.Contains(err.Error(), "allowance cap exceeded") {
		t.Errorf("錯誤訊息認不出是上限問題：%v", err)
	}
	if len(h.docs.allowanceAdd) != 0 {
		t.Errorf("超額的累加被記進去了：%v", h.docs.allowanceAdd)
	}
}
