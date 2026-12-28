package procurement

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
)

func TestEachConstructorWiresItsOwnPorts(t *testing.T) {
	t.Parallel()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	serve := portsOf(Deps{Preservation: &preservation.Module{}, DB: &db.DB{}, Now: time.Now, Logger: log, Events: events.NewBus(), Jobs: jobs.NewDiscard(), Sellers: &seller.Module{}, Orders: &ordering.Module{}, Buyers: &buyer.Module{}, Media: &media.Module{}})
	worker := workerPortsOf(WorkerDeps{Preservation: &preservation.Module{}, DB: &db.DB{}, Now: time.Now, Logger: log, Events: events.NewBus(), Jobs: jobs.NewDiscard(), Sellers: &seller.Module{}, Orders: &ordering.Module{}, Entitlements: &buyer.Module{}, Media: &media.Module{}, Catalog: &catalog.Module{}, LLM: llm.NewFakeModel(llm.NewFake())})
	subscriber := subscriberPortsOf(SubscriberDeps{Preservation: &preservation.Module{}, DB: &db.DB{}, Now: time.Now, Logger: log, Events: events.NewBus(), Jobs: jobs.NewDiscard(), Media: &media.Module{}})
	for name, c := range map[string]struct {
		got  ports
		want map[string]bool
	}{
		"serve":      {serve, map[string]bool{"Sellers": true, "Stores": true, "Orders": true, "Buyers": true, "Entitlements": true, "Taxonomy": false, "Search": false}},
		"worker":     {worker, map[string]bool{"Sellers": true, "Stores": false, "Orders": true, "Buyers": false, "Entitlements": true, "Taxonomy": true, "Search": true}},
		"subscriber": {subscriber, map[string]bool{"Sellers": false, "Stores": false, "Orders": false, "Buyers": false, "Entitlements": false, "Taxonomy": false, "Search": false}},
	} {
		p := c.got
		got := map[string]bool{"Sellers": p.Sellers != nil, "Stores": p.Stores != nil, "Orders": p.Orders != nil, "Buyers": p.Buyers != nil, "Entitlements": p.Entitlements != nil, "Taxonomy": p.Taxonomy != nil, "Search": p.Search != nil}
		for field, want := range c.want {
			if got[field] != want {
				t.Errorf("%s：%s 接上 = %v，要 %v", name, field, got[field], want)
			}
		}
		if p.Jobs == nil || p.Enqueuer == nil || p.Media == nil || p.Parties.Buyers == nil || p.Parties.Stores == nil {
			t.Errorf("%s：jobs、media 或保存當事人沒有接上", name)
		}
	}
}
