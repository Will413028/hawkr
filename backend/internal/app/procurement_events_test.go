package app

import (
	"io"
	"log/slog"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func TestProcurementServeDependenciesRequireTheEventBus(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if procurement.New(procurementServeDeps(new(db.DB), nil, nil, nil, nil, nil, media.NewFake(), events.NewBus(), log)) == nil {
		t.Fatal("serve 角色的採購模組沒組出來")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("沒有事件匯流排，組裝要失敗")
		}
	}()
	procurement.New(procurementServeDeps(new(db.DB), nil, nil, nil, nil, nil, media.NewFake(), nil, log))
}
