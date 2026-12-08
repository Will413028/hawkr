package grpc

import (
	"context"
	"testing"
	"time"

	pb "github.com/Will413028/hawkr/go-pkg/proto/invoice"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/usecase"
	"go.uber.org/zap"
)

const (
	ocOrderNo   = "O320270909"
	ocBuyerID   = int64(2623900520)
	ocOtherByer = int64(2688637900)
)

type ocNoDocuments struct{ domain.DocumentRepository }

func (ocNoDocuments) ListOrderDocumentsForBuyer(context.Context, string, int64) ([]domain.Document, error) {
	return nil, nil
}

func ocServer(t *testing.T, cancelled qCancelled) *InvoiceServer {
	t.Helper()
	q := usecase.NewQuery(
		rIssuers{}, qProfiles{}, qAccounts{}, qPrefs{},
		ocNoDocuments{}, qOperations{}, qComplaints{}, &qAudit{},
		qAdjustments{}, qCorrections{}, qOverview{},
		qBizDays{synced: syncedNow(time.Now().UTC())},
		qCutovers{}, qUnlocks{},
		cancelled,
		usecase.IssuanceConfig{MaxAttempts: 13, BaseBackoff: 30 * time.Second, MaxBackoff: 30 * time.Minute},
		zap.NewNop(),
	)
	return NewInvoiceServer(nil, q, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, zap.NewNop())
}

func ocGet(t *testing.T, s *InvoiceServer, buyerID int64) *pb.OrderInvoiceData {
	t.Helper()
	resp, err := s.GetOrderInvoice(context.Background(), &pb.GetOrderInvoiceRequest{
		BuyerId: buyerID, OrderNo: ocOrderNo,
	})
	if err != nil {
		t.Fatalf("不應回 gRPC error：%v", err)
	}
	if resp.GetCode() != 0 {
		t.Fatalf("code = %d，端點 8 對「沒有文件」的正確答案不是業務錯誤", resp.GetCode())
	}
	return resp.GetData()
}

func TestGetOrderInvoice_CancelledOrderDoesNotPromiseAnInvoice(t *testing.T) {
	s := ocServer(t, qCancelled{rows: map[qCancelledKey]bool{
		{orderNo: ocOrderNo, buyerID: ocBuyerID}: true,
	}})
	data := ocGet(t, s, ocBuyerID)

	if data.GetState() != "ORDER_CANCELLED" {
		t.Errorf("state = %q, want ORDER_CANCELLED", data.GetState())
	}
	if got := data.GetStateNotice(); got != "訂單已取消，不會開立發票" {
		t.Errorf("stateNotice = %q, want 「訂單已取消，不會開立發票」", got)
	}
	if data.GetStateNotice() == "付款完成後會立即開立發票" {
		t.Error("🔴 已取消的訂單仍在承諾開立發票 —— 那句話對它永遠不會成真")
	}
	if len(data.GetDocuments()) != 0 {
		t.Errorf("documents 應為空，得 %d 筆", len(data.GetDocuments()))
	}
}

func TestGetOrderInvoice_UncancelledOrderStillAwaitsPayment(t *testing.T) {
	s := ocServer(t, qCancelled{})
	data := ocGet(t, s, ocBuyerID)

	if data.GetState() != "AWAITING_PAYMENT" {
		t.Errorf("state = %q, want AWAITING_PAYMENT（還沒付款的訂單不該被告知不會開發票）", data.GetState())
	}
	if got := data.GetStateNotice(); got != "付款完成後會立即開立發票" {
		t.Errorf("stateNotice = %q, want 「付款完成後會立即開立發票」", got)
	}
}

func TestGetOrderInvoice_CancellationIsNotAnExistenceOracle(t *testing.T) {
	s := ocServer(t, qCancelled{rows: map[qCancelledKey]bool{
		{orderNo: ocOrderNo, buyerID: ocBuyerID}: true,
	}})

	other := ocGet(t, s, ocOtherByer)
	if other.GetState() != "AWAITING_PAYMENT" {
		t.Errorf("越權查詢得到 state=%q —— 它洩漏了「這張訂單存在且已取消」", other.GetState())
	}

	fresh := ocServer(t, qCancelled{})
	baseline := ocGet(t, fresh, ocOtherByer)
	if other.GetState() != baseline.GetState() || other.GetStateNotice() != baseline.GetStateNotice() {
		t.Errorf("越權回應與「不存在」不一致：got (%q,%q) want (%q,%q)",
			other.GetState(), other.GetStateNotice(), baseline.GetState(), baseline.GetStateNotice())
	}
}
