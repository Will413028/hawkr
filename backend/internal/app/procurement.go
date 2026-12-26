package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
)

func subscribeProcurement(bus *events.Bus, m *procurement.Module) {
	events.Subscribe(bus, m.OnBuyerDeleted)
	events.SubscribeNamed(bus, "procurement.buyer_erasable", m.OnBuyerErasable)
	events.SubscribeNamed(bus, "procurement.order_personal_data_cleared", m.OnOrderPersonalDataCleared)
	events.Subscribe(bus, m.OnOrderCancelled)
}

func newProcurementSubscriber(d *db.DB, bus *events.Bus, jc *jobs.Client, med *media.Module, log *slog.Logger) *procurement.Module {
	return procurement.NewSubscriber(procurement.SubscriberDeps{DB: d, Now: time.Now, Logger: log, Events: bus, Jobs: jc, Media: med})
}

func procurementServeDeps(d *db.DB, jc *jobs.Client, buyers *buyer.Module, sellers *seller.Module, orders *ordering.Module, med *media.Module, bus *events.Bus, log *slog.Logger) procurement.Deps {
	return procurement.Deps{DB: d, Now: time.Now, Logger: log, Events: bus, Jobs: jc, Sellers: sellers, Orders: orders, Buyers: buyers, Media: med}
}

func procurementWorkerDeps(d *db.DB, jc *jobs.Client, buyers *buyer.Module, bus *events.Bus, model llm.Model, products *catalog.Module, sellers *seller.Module, orders *ordering.Module, med *media.Module, log *slog.Logger) procurement.WorkerDeps {
	return procurement.WorkerDeps{
		DB: d, Now: time.Now, Logger: log, Events: bus, Jobs: jc, Sellers: sellers, Orders: orders, Entitlements: buyers, Media: med, Catalog: products, LLM: model,
	}
}

func startProcurementHub(ctx context.Context, m procurementHubRunner, log *slog.Logger) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := m.RunHub(ctx); err != nil && !errors.Is(err, context.Canceled) {
			log.Error("procurement：run 的 LISTEN 連線結束", "error", err)
		}
	}()
	return func() {
		cancel()
		<-done
	}
}
