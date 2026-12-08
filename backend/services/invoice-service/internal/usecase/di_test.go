package usecase

import (
	"testing"

	"github.com/Will413028/hawkr/go-pkg/database"
	"github.com/Will413028/hawkr/invoice-service/internal/client/amego"
	"github.com/Will413028/hawkr/invoice-service/internal/client/media"
	"github.com/Will413028/hawkr/invoice-service/internal/config"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

func TestModule_GraphResolves(t *testing.T) {
	cfg := &config.Config{}
	cfg.Schedule.IssueMaxRetry = 13
	cfg.Schedule.BackoffBaseSeconds = 30
	cfg.Schedule.BackoffMaxSeconds = 1800
	cfg.Schedule.IssueLeaseSeconds = 120

	if err := fx.ValidateApp(
		fx.NopLogger,
		fx.Supply(cfg, zap.NewNop()),
		fx.Provide(
			func() database.TxManager { return directTx{} },
			func() amego.Client { return nil },
			func() domain.IssuerRepository { return nil },
			func() domain.SellerTaxProfileRepository { return nil },
			func() domain.ProviderAccountRepository { return nil },
			func() domain.DocumentRepository { return nil },
			func() domain.OperationRepository { return nil },
			func() domain.CorrectionRequestRepository { return nil },
			func() domain.OutboxRepository { return nil },
			func() domain.AuditRepository { return nil },
			func() domain.BuyerPreferenceRepository { return nil },
			func() *media.Client { return nil },
		),
		Module,
		fx.Invoke(func(*Issuance) {}),
		fx.Invoke(func(*Checkout) {}),
		fx.Invoke(func(*TaxProfile) {}),
	); err != nil {
		t.Fatalf("fx graph 解不開：%v", err)
	}
}
