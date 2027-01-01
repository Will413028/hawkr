package review

import (
	"log/slog"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func TestNewNamesEveryMissingDependency(t *testing.T) {
	t.Parallel()
	complete := func() Deps {
		return Deps{
			Logger:       slog.New(slog.DiscardHandler),
			Preservation: &preservation.Module{},
			DB:           &db.DB{},
			Events:       events.NewBus(),
			Media:        &media.Module{},
			Jobs:         &jobs.Client{},
			Buyers:       &buyer.Module{},
			Stores:       &seller.Module{},
			Orders:       &ordering.Reader{},
			Catalog:      &catalog.Module{},
			NewID:        uuid.NewV7,
			Now:          time.Now,
		}
	}
	New(complete())
	for name, drop := range map[string]func(*Deps){
		"Preservation": func(d *Deps) { d.Preservation = nil },
		"DB":           func(d *Deps) { d.DB = nil },
		"Events":       func(d *Deps) { d.Events = nil },
		"Media":        func(d *Deps) { d.Media = nil },
		"Jobs":         func(d *Deps) { d.Jobs = nil },
		"Buyers":       func(d *Deps) { d.Buyers = nil },
		"Stores":       func(d *Deps) { d.Stores = nil },
		"Orders":       func(d *Deps) { d.Orders = nil },
		"Catalog":      func(d *Deps) { d.Catalog = nil },
		"NewID":        func(d *Deps) { d.NewID = nil },
		"Now":          func(d *Deps) { d.Now = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := complete()
			drop(&d)
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "review.New：Deps."+name+" ") {
					t.Errorf("缺 %s：panic = %q，預期啟動時就失敗並指名欄位", name, msg)
				}
			}()
			New(d)
		})
	}
}
