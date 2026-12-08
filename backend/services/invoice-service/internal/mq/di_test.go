package mq

import (
	"testing"

	"github.com/Will413028/hawkr/go-pkg/database"
	"github.com/Will413028/hawkr/invoice-service/internal/config"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/usecase"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

func TestModule_GraphResolves(t *testing.T) {
	cfg := &config.Config{}
	if err := fx.ValidateApp(
		fx.NopLogger,
		fx.Supply(cfg, zap.NewNop()),
		fx.Provide(
			func() domain.InboxRepository { return nil },
			func() domain.DocumentRepository { return nil },
			func() *usecase.Issuance { return nil },
			func() *usecase.RefundAdjustment { return nil },
			func() OrderFactsClient { return UnavailableOrderFactsClient{} },
			func() PaymentFactsClient { return UnavailablePaymentFactsClient{} },
			func() database.TxManager { return nil },
			func() domain.CancelledOrderRepository { return nil },
		),
		Module,
		fx.Invoke(func(*OrderPaidConsumer, *RefundFinalizedConsumer, *OrderCancelledConsumer, *EventPublisher) {}),
	); err != nil {
		t.Fatalf("fx graph 解不開：%v", err)
	}
}

func TestAdjustmentApplierIsWired(t *testing.T) {
	got := newAdjustmentApplier(&usecase.RefundAdjustment{})
	if _, unwired := got.(UnimplementedAdjustmentApplier); unwired {
		t.Fatalf(`AdjustmentApplier 退回 UnimplementedAdjustmentApplier 了。

那個狀態下每一則退款事件都會落 inbox FAILED 而**不進 DLQ**（pkg/mq 的 retry 會被
inbox 去重擋掉 ⇒ retry counter 停在 1、mq_consume_total{result="dlq"} 恆為 0），
也就是說：折讓永遠不會開，而 MQ 那一側完全看不見。`)
	}
	if _, ok := got.(refundAdjustmentApplier); !ok {
		t.Fatalf("applier 型別 = %T，want refundAdjustmentApplier —— "+
			"換了實作要連同本測試一起想清楚：它守的是「退款有執行者」這件事", got)
	}
}
