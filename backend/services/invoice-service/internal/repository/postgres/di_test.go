package postgres

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/fx"

	"github.com/Will413028/hawkr/go-pkg/crypto"
	"github.com/Will413028/hawkr/invoice-service/internal/config"
)

func TestModule_GraphResolves(t *testing.T) {
	cfg := &config.Config{}
	cfg.Encryption.MasterKeyVersion = 1
	cfg.Encryption.LookupHMACKey = "lookup"

	cipher, err := crypto.New("master")
	if err != nil {
		t.Fatalf("crypto.New: %v", err)
	}

	if err := fx.ValidateApp(
		fx.NopLogger,
		fx.Supply(cfg, cipher, (*pgxpool.Pool)(nil)),
		Module,
		fx.Invoke(func(RepositorySet) {}),
	); err != nil {
		t.Fatalf("fx graph 解不開：%v", err)
	}
}
