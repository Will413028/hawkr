package client

import (
	"testing"

	"github.com/Will413028/hawkr/invoice-service/internal/client/amego"
	"github.com/Will413028/hawkr/invoice-service/internal/client/seller"
	"github.com/Will413028/hawkr/invoice-service/internal/config"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

func TestModule_GraphResolves(t *testing.T) {
	if err := fx.ValidateApp(
		fx.NopLogger,
		fx.Supply(&config.Config{}, zap.NewNop()),
		fx.Provide(func() domain.AuditRepository { return nil }),
		Module,
		fx.Invoke(func(amego.Client, *seller.Client) {}),
	); err != nil {
		t.Fatalf("fx graph 解不開：%v", err)
	}
}
