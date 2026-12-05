package app

import (
	"context"
	"errors"
	"log/slog"
	"net"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/legacy/invoiceservice"
	"github.com/Will413028/hawkr/backend/internal/legacy/orderservice"
	"github.com/Will413028/hawkr/backend/internal/legacy/rabbitmq"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/config"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
)

type appOptions struct {
	env               *config.Env
	logger            *slog.Logger
	bus               *events.Bus
	openDB            func(context.Context, db.Config) (*db.DB, error)
	openMediaStore    func(media.StoreConfig) (media.ObjectStore, error)
	newOrders         func(string, string) (*orderservice.Client, error)
	newInvoices       func(string, string) (*invoiceservice.Client, error)
	newImages         func(string) (rpc.Images, error)
	newWebOrigin      func(string) (rpc.WebOrigin, error)
	newPublisher      func(string) (rabbitmq.Sender, func() error, error)
	newLLMModel       func(llm.Role, llm.Config, *slog.Logger) llm.Model
	newImageGenerator func(llm.Config, *slog.Logger) llm.ImageGenerator
	listen            func(context.Context, string, string) (net.Listener, error)
}

func productionAppOptions(e *config.Env) appOptions {
	return appOptions{
		env: e, logger: newLogger(), bus: events.NewBus(),
		openDB: db.Open, openMediaStore: media.OpenStore,
		newOrders: orderservice.New, newInvoices: invoiceservice.New,
		newImages: rpc.NewImages, newWebOrigin: rpc.NewWebOrigin,
		newPublisher: func(url string) (rabbitmq.Sender, func() error, error) {
			publisher, err := rabbitmq.New(url)
			if err != nil {
				return nil, nil, err
			}
			return publisher, publisher.Close, nil
		},
		newLLMModel: func(role llm.Role, cfg llm.Config, logger *slog.Logger) llm.Model {
			return llm.New(role, cfg, logger)
		},
		newImageGenerator: func(cfg llm.Config, logger *slog.Logger) llm.ImageGenerator {
			return llm.NewImage(cfg, logger).Generator()
		},
		listen: func(ctx context.Context, network, address string) (net.Listener, error) {
			return new(net.ListenConfig).Listen(ctx, network, address)
		},
	}
}

func (o appOptions) validate(role string) error {
	if o.env == nil {
		return errors.New("app: missing required option Env")
	}
	if o.logger == nil {
		return errors.New("app: missing required option Logger")
	}
	if o.bus == nil {
		return errors.New("app: missing required option Bus")
	}
	if o.openDB == nil {
		return errors.New("app: missing required option OpenDB")
	}
	if o.openMediaStore == nil {
		return errors.New("app: missing required option OpenMediaStore")
	}
	if o.newOrders == nil {
		return errors.New("app: missing required option NewOrders")
	}
	if o.newInvoices == nil {
		return errors.New("app: missing required option NewInvoices")
	}
	if o.newImages == nil {
		return errors.New("app: missing required option NewImages")
	}
	if o.newLLMModel == nil {
		return errors.New("app: missing required option NewLLMModel")
	}
	if role == "serve" {
		if o.newWebOrigin == nil {
			return errors.New("app: missing required option NewWebOrigin")
		}
		if o.newImageGenerator == nil {
			return errors.New("app: missing required option NewImageGenerator")
		}
		if o.listen == nil {
			return errors.New("app: missing required option Listen")
		}
	}
	if role == "worker" && o.newPublisher == nil {
		return errors.New("app: missing required option NewPublisher")
	}
	return nil
}
