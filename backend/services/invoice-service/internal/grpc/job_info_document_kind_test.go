package grpc

import (
	"testing"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/usecase"
	"go.uber.org/zap"
)

func TestToJobInfo_CarriesDocumentKind(t *testing.T) {
	s := &InvoiceServer{query: &usecase.Query{}, log: zap.NewNop()}
	op := domain.Operation{
		ID: 7001, DocumentID: 8001,
		OperationType: codemeta.InvoiceOperationTypeIssue.Value,
		Status:        codemeta.InvoiceOperationStatusSucceeded.Value,
	}
	issuer := domain.Issuer{ID: 900, IssuerRefID: 2642010415}

	for _, kind := range []string{
		codemeta.InvoiceDocumentKindReceipt.Value,
		codemeta.InvoiceDocumentKindB2c.Value,
		codemeta.InvoiceDocumentKindB2b.Value,
	} {
		t.Run(kind, func(t *testing.T) {
			doc := domain.Document{
				ID: 8001, DocumentKind: kind,
				Status: codemeta.InvoiceDocumentStatusIssued.Value,
			}
			got := s.toJobInfo(op, doc, issuer)
			if got.GetDocumentKind() != kind {
				t.Fatalf("document_kind 應為 %q，實得 %q —— 前端靠它分辨並列的發票／收據兩個區塊，"+
					"且不得從 operation_type 推導（那個 enum 沒有 RECEIPT）", kind, got.GetDocumentKind())
			}
			wantNotice := shipmentUnaffectedNotice
			if kind == codemeta.InvoiceDocumentKindReceipt.Value {
				wantNotice = shipmentUnaffectedNoticeReceipt
			}
			if got.GetShipmentUnaffectedNotice() != wantNotice {
				t.Fatalf("shipment_unaffected_notice 應為 %q，實得 %q",
					wantNotice, got.GetShipmentUnaffectedNotice())
			}
		})
	}
}
