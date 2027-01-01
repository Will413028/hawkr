package offboarding

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func TestNewNamesEveryMissingDependency(t *testing.T) {
	t.Parallel()
	complete := func() Deps {
		return Deps{
			Logger:   slog.New(slog.DiscardHandler),
			DB:       &db.DB{},
			Identity: &identity.Module{},
			Buyer:    &buyer.Module{},
			Seller:   &seller.Module{},
			Ordering: &ordering.Module{},
			Events:   events.NewBus(),
			Jobs:     &jobs.Client{},
			Now:      time.Now,
		}
	}
	New(complete())
	for name, drop := range map[string]func(*Deps){
		"DB":       func(d *Deps) { d.DB = nil },
		"Identity": func(d *Deps) { d.Identity = nil },
		"Buyer":    func(d *Deps) { d.Buyer = nil },
		"Seller":   func(d *Deps) { d.Seller = nil },
		"Ordering": func(d *Deps) { d.Ordering = nil },
		"Events":   func(d *Deps) { d.Events = nil },
		"Jobs":     func(d *Deps) { d.Jobs = nil },
		"Now":      func(d *Deps) { d.Now = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := complete()
			drop(&d)
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "offboarding.New：Deps."+name+" ") {
					t.Errorf("缺 %s：panic = %q，預期啟動時就失敗並指名欄位", name, msg)
				}
			}()
			New(d)
		})
	}
}
