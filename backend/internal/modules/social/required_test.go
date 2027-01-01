package social

import (
	"log/slog"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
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
			ContentMatch: &contentmatch.Module{},
			Jobs:         &jobs.Client{},
			Buyers:       &buyer.Module{},
			Sellers:      &seller.Module{},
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
		"ContentMatch": func(d *Deps) { d.ContentMatch = nil },
		"Jobs":         func(d *Deps) { d.Jobs = nil },
		"Buyers":       func(d *Deps) { d.Buyers = nil },
		"Sellers":      func(d *Deps) { d.Sellers = nil },
		"Catalog":      func(d *Deps) { d.Catalog = nil },
		"NewID":        func(d *Deps) { d.NewID = nil },
		"Now":          func(d *Deps) { d.Now = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := complete()
			drop(&d)
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "social.New：Deps."+name+" ") {
					t.Errorf("缺 %s：panic = %q，預期啟動時就失敗並指名欄位", name, msg)
				}
			}()
			New(d)
		})
	}
}

func TestNewRecounterNamesEveryMissingDependency(t *testing.T) {
	t.Parallel()
	complete := func() RecounterDeps {
		return RecounterDeps{
			Logger: slog.New(slog.DiscardHandler),
			DB:     &db.DB{},
			Events: events.NewBus(),
			Jobs:   &jobs.Client{},
			Stores: &seller.Reader{},
			Now:    time.Now,
		}
	}
	NewRecounter(complete())
	for name, drop := range map[string]func(*RecounterDeps){
		"DB":     func(d *RecounterDeps) { d.DB = nil },
		"Events": func(d *RecounterDeps) { d.Events = nil },
		"Jobs":   func(d *RecounterDeps) { d.Jobs = nil },
		"Stores": func(d *RecounterDeps) { d.Stores = nil },
		"Now":    func(d *RecounterDeps) { d.Now = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := complete()
			drop(&d)
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "social.NewRecounter：Deps."+name+" ") {
					t.Errorf("缺 %s：panic = %q，預期啟動時就失敗並指名欄位", name, msg)
				}
			}()
			NewRecounter(d)
		})
	}
}

func TestNewScheduleCancelerNamesEveryMissingDependency(t *testing.T) {
	t.Parallel()
	complete := func() ScheduleCancelerDeps {
		return ScheduleCancelerDeps{
			Logger: slog.New(slog.DiscardHandler),
			DB:     &db.DB{},
			Events: events.NewBus(),
			Now:    time.Now,
		}
	}
	NewScheduleCanceler(complete())
	for name, drop := range map[string]func(*ScheduleCancelerDeps){
		"DB":     func(d *ScheduleCancelerDeps) { d.DB = nil },
		"Events": func(d *ScheduleCancelerDeps) { d.Events = nil },
		"Now":    func(d *ScheduleCancelerDeps) { d.Now = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := complete()
			drop(&d)
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "social.NewScheduleCanceler：Deps."+name+" ") {
					t.Errorf("缺 %s：panic = %q，預期啟動時就失敗並指名欄位", name, msg)
				}
			}()
			NewScheduleCanceler(d)
		})
	}
}
