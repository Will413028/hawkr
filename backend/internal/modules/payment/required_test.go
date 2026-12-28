package payment

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func TestNewNamesEveryMissingDependency(t *testing.T) {
	t.Parallel()
	complete := func() Deps {
		return Deps{
			Preservation: &preservation.Module{},
			DB:           &db.DB{},
			Events:       events.NewBus(),
			Jobs:         &jobs.Client{},
			Inbox:        &inbox.Inbox{},
			Audit:        &adminaudit.Log{},
			Identity:     &identity.Module{},
			Now:          time.Now, Logger: slog.Default(),
		}
	}
	New(complete())
	for name, drop := range map[string]func(*Deps){
		"Preservation": func(d *Deps) { d.Preservation = nil },
		"DB":           func(d *Deps) { d.DB = nil },
		"Events":       func(d *Deps) { d.Events = nil },
		"Jobs":         func(d *Deps) { d.Jobs = nil },
		"Inbox":        func(d *Deps) { d.Inbox = nil },
		"Audit":        func(d *Deps) { d.Audit = nil },
		"Identity":     func(d *Deps) { d.Identity = nil },
		"Now":          func(d *Deps) { d.Now = nil },
		"Logger":       func(d *Deps) { d.Logger = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := complete()
			drop(&d)
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "payment.New：Deps."+name+" ") {
					t.Errorf("缺 %s：panic = %q，預期啟動時就失敗並指名欄位", name, msg)
				}
			}()
			New(d)
		})
	}
}
