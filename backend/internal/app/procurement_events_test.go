package app

import (
	"io"
	"log/slog"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func TestProcurementServeDependenciesRequireTheEventBus(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	deps := func(bus *events.Bus) procurement.Deps {
		return procurementServeDeps(new(db.DB), jobs.NewDiscard(), &buyer.Module{}, &seller.Module{}, &ordering.Module{}, &media.Module{}, bus, log)
	}
	if procurement.New(deps(events.NewBus())) == nil {
		t.Fatal("serve 角色的採購模組沒組出來")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("沒有事件匯流排，組裝要失敗")
		}
	}()
	procurement.New(deps(nil))
}
