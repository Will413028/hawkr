package grpc

import (
	"testing"

	"github.com/Will413028/hawkr/invoice-service/internal/usecase"
	"go.uber.org/fx"
	"go.uber.org/zap"
	grpclib "google.golang.org/grpc"
)

const serviceFullName = "hawkr.invoice.InvoiceService"

func TestModule_RegistersInvoiceService(t *testing.T) {
	server := grpclib.NewServer()

	app := fx.New(
		fx.NopLogger,
		fx.Supply(server, zap.NewNop()),
		fx.Provide(func() *usecase.Checkout { return nil }),
		fx.Provide(func() *usecase.Query { return nil }),
		fx.Provide(func() *usecase.Preference { return nil }),
		fx.Provide(func() *usecase.Complaint { return nil }),
		fx.Provide(func() *usecase.TaxProfile { return nil }),
		fx.Provide(func() *usecase.AdminJob { return nil }),
		fx.Provide(func() *usecase.AdminIssuance { return nil }),
		fx.Provide(func() *usecase.AdminComplaint { return nil }),
		fx.Provide(func() *usecase.ProviderAccount { return nil }),
		fx.Provide(func() *usecase.SellerComplaint { return nil }),
		fx.Provide(func() *usecase.SellerJob { return nil }),
		fx.Provide(func() *usecase.CorrectionIntake { return nil }),
		fx.Provide(func() *usecase.NotificationResend { return nil }),
		fx.Provide(func() *usecase.DocumentFile { return nil }),
		fx.Provide(func() *usecase.BusinessCalendarMirror { return nil }),
		fx.Provide(func() SellerNameResolver { return nil }),
		fx.Provide(func() BuyerNameResolver { return nil }),
		fx.Provide(func() EvidenceMetadataResolver { return nil }),
		Module,
	)
	if err := app.Err(); err != nil {
		t.Fatalf("grpc Module 的 fx 圖解不開：%v", err)
	}

	if _, ok := server.GetServiceInfo()[serviceFullName]; !ok {
		t.Fatalf("%s 沒有被註冊進 gRPC server —— 服務會正常開機，而每一支 RPC 都回 Unimplemented",
			serviceFullName)
	}
}
