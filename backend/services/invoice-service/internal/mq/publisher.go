package mq

import (
	"context"
	"errors"

	pkgmq "github.com/Will413028/hawkr/go-pkg/mq"
	"go.uber.org/zap"
)

var ErrPublisherUnavailable = errors.New("invoice: MQ publisher is unavailable")

type EventPublisher struct {
	pub *pkgmq.Publisher
	log *zap.Logger
}

func NewEventPublisher(url string, log *zap.Logger) *EventPublisher {
	l := orNopLogger(log)
	if url == "" {
		l.Error("invoice.mq.publisher_disabled", zap.String("reason", "RABBITMQ_URL is empty"))
		return &EventPublisher{log: l}
	}
	p, err := pkgmq.NewPublisher(url)
	if err != nil {
		l.Error("invoice.mq.publisher_init_failed", zap.Error(err))
		return &EventPublisher{log: l}
	}
	return &EventPublisher{pub: p, log: l}
}

func (p *EventPublisher) PublishRaw(ctx context.Context, exchange, routingKey string, body []byte) error {
	if p.pub == nil {
		return ErrPublisherUnavailable
	}
	return p.pub.PublishRaw(ctx, exchange, routingKey, body)
}

func (p *EventPublisher) Close() error {
	if p.pub == nil {
		return nil
	}
	return p.pub.Close()
}
