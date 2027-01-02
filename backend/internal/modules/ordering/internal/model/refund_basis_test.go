package model

import (
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestOnlyAfterSaleAndSellerRefundKeysNameARevocableBasis(t *testing.T) {
	t.Parallel()
	id := uuid.NewV7()
	for key, want := range map[string]RefundBasisKind{
		ReturnRefundKey(ids.From[ids.ReturnRequestID](id)):          RefundBasisReturn,
		NotReceivedRefundKey(ids.From[ids.NotReceivedReportID](id)): RefundBasisNotReceived,
		SellerRefundKey(ids.From[ids.SellerRefundID](id)):           RefundBasisSellerRefund,
	} {
		kind, got, ok := ParseRefundBasis(key)
		if !ok || kind != want || got != id {
			t.Errorf("%s: got %q %v %v, want %q", key, kind, got, ok, want)
		}
	}
	for _, key := range []string{
		"cancel:" + id.String(), LatePaymentRefundKey(ids.From[ids.PaymentID](id), "O1"), "return:", "return:not-an-id", id.String(), "",
	} {
		if kind, _, ok := ParseRefundBasis(key); ok {
			t.Errorf("%q: parsed as %q", key, kind)
		}
	}
}
