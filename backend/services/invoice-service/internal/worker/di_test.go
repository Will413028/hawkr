package worker

import (
	"testing"

	"github.com/Will413028/hawkr/invoice-service/internal/client/seller"
	"github.com/Will413028/hawkr/invoice-service/internal/config"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	invoicemq "github.com/Will413028/hawkr/invoice-service/internal/mq"
	"github.com/Will413028/hawkr/invoice-service/internal/usecase"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

func TestModule_GraphResolves(t *testing.T) {
	cfg := &config.Config{}
	cfg.Schedule.IssueMaxRetry = 13
	cfg.Schedule.BackoffBaseSeconds = 30
	cfg.Schedule.BackoffMaxSeconds = 1800
	cfg.Schedule.IssueBatchSize = 50
	cfg.Schedule.IssueLeaseSeconds = 120
	cfg.Schedule.IssuePollIntervalSeconds = 10
	cfg.MQ.PublishTimeoutSecond = 10

	if err := fx.ValidateApp(
		fx.NopLogger,
		fx.Supply(cfg, zap.NewNop()),
		fx.Provide(
			func() domain.OperationRepository { return nil },
			func() domain.DocumentRepository { return nil },
			func() domain.OutboxRepository { return nil },
			func() *usecase.Issuance { return nil },
			func() *usecase.Voiding { return nil },
			func() *invoicemq.EventPublisher { return nil },
			func() *seller.Client { return nil },
			func() domain.InboxRepository { return nil },
			func() *invoicemq.OrderPaidConsumer { return nil },
			func() *invoicemq.RefundFinalizedConsumer { return nil },
			func() *usecase.Track { return nil },
			func() *usecase.HealthCheck { return nil },
			func() *usecase.Recheck { return nil },
			func() *usecase.Governance { return nil },
			func() *usecase.PDF { return nil },
			func() *usecase.Complaint { return nil },
			func() *usecase.Allowance { return nil },
		),
		Module,
		fx.Invoke(func(*IssueWorker, *OutboxWorker, *DeadlineWorker, *trackWorker, *healthCheckWorker, *recheckWorker, *governanceWorker) {
		}),
	); err != nil {
		t.Fatalf("fx graph 解不開：%v", err)
	}
}

func TestOutboxLeaseExceedsPublisherConfirmTimeout(t *testing.T) {
	for _, confirmSeconds := range []int{1, 5, 10, 30, 60} {
		cfg := &config.Config{}
		cfg.MQ.PublishTimeoutSecond = confirmSeconds
		lease := outboxLeaseFor(cfg)
		confirm := float64(confirmSeconds)
		if lease.Seconds() <= confirm {
			t.Errorf("confirm=%ds 時租約 = %v，必須大於 confirm timeout", confirmSeconds, lease)
		}
		if lease.Seconds() < 30 {
			t.Errorf("confirm=%ds 時租約 = %v，下限 30s（§4.3.3 第 3 組）", confirmSeconds, lease)
		}
	}
}
