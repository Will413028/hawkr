package usecase

import (
	"strings"
	"testing"
)

func TestOrderInvoiceStateNoticesCoverEveryState(t *testing.T) {
	states := []string{
		orderInvoiceStateAwaitingPayment,
		orderInvoiceStateProcessing,
		orderInvoiceStateIssued,
		orderInvoiceStateVoided,
		orderInvoiceStateAllowanceApplied,
		orderInvoiceStateFailed,
		orderInvoiceStateSellerWillIssue,
		orderInvoiceStateSelfIssued,
		orderInvoiceStateOrderCancelled,
	}
	for _, st := range states {
		if orderInvoiceStateNotices[st] == "" {
			t.Errorf("state %q 沒有對應的 stateNotice —— 買家會看到一個沒有說明的橫幅", st)
		}
	}
	if len(orderInvoiceStateNotices) != len(states) {
		t.Errorf("notices 有 %d 條、本測試列了 %d 個 state：\n"+
			"多出來的那條永遠不會被讀到；少列的那個代表這份清單自己過期了",
			len(orderInvoiceStateNotices), len(states))
	}
}

func TestOrderInvoiceStatesAreNotPrefixesOfDocumentStatuses(t *testing.T) {
	if len(orderInvoiceStateNotices) == 0 || len(documentStatusToBuyerState) == 0 {
		t.Fatal("兩份值域之一是空的 —— 這支測試會恆綠")
	}
	checked := 0
	for state := range orderInvoiceStateNotices {
		for docStatus := range documentStatusToBuyerState {
			checked++
			if state == docStatus {
				continue
			}
			if strings.HasPrefix(state, docStatus) || strings.HasPrefix(docStatus, state) {
				t.Errorf("buyer state %q 與 InvoiceDocumentStatus %q 互為前綴 —— "+
					"任何 HasPrefix 判斷都會把兩者混在一起", state, docStatus)
			}
		}
	}
	if checked == 0 {
		t.Fatal("一組都沒比到")
	}
}

func TestOrderCancelledStateIsPrefixFree(t *testing.T) {
	const rejected = "NOT_APPLICABLE_CANCELLED"
	hit := false
	for docStatus := range documentStatusToBuyerState {
		if rejected != docStatus && strings.HasPrefix(rejected, docStatus) {
			hit = true
		}
	}
	if !hit {
		t.Fatal("反例沒有被抓到：NOT_APPLICABLE_CANCELLED 以 document status " +
			"NOT_APPLICABLE 為前綴，前綴檢查竟然看不到它")
	}
	for docStatus := range documentStatusToBuyerState {
		if orderInvoiceStateOrderCancelled != docStatus &&
			(strings.HasPrefix(orderInvoiceStateOrderCancelled, docStatus) ||
				strings.HasPrefix(docStatus, orderInvoiceStateOrderCancelled)) {
			t.Errorf("採用的 %q 與 %q 互為前綴", orderInvoiceStateOrderCancelled, docStatus)
		}
	}
}
