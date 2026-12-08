package grpc

import (
	invoicepb "github.com/Will413028/hawkr/go-pkg/proto/invoice"
)

func NewInvoiceServiceClientForTest(c invoicepb.InvoiceServiceClient) *InvoiceServiceClient {
	return &InvoiceServiceClient{client: c}
}
