package app

import (
	"github.com/Will413028/hawkr/invoice-service/internal/client"
	"github.com/Will413028/hawkr/invoice-service/internal/config"
	invoicegrpc "github.com/Will413028/hawkr/invoice-service/internal/grpc"
	"github.com/Will413028/hawkr/invoice-service/internal/infrastructure"
	invoicemq "github.com/Will413028/hawkr/invoice-service/internal/mq"
	"github.com/Will413028/hawkr/invoice-service/internal/repository/postgres"
	"github.com/Will413028/hawkr/invoice-service/internal/usecase"
	"github.com/Will413028/hawkr/invoice-service/internal/worker"
	"go.uber.org/fx"
)

func New() *fx.App { return fx.New(modules()...) }

func modules() []fx.Option {
	return []fx.Option{
		config.Module,
		infrastructure.Module,
		postgres.Module,
		client.Module,
		invoicemq.Module,
		usecase.Module,
		worker.Module,
		invoicegrpc.Module,
	}
}
