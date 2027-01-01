package delegation

import (
	"log/slog"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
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
			Identity:     &identity.Module{},
			Seller:       &seller.Reader{},
			Social:       &social.Module{},
			Jobs:         &jobs.Client{},
			NewID:        uuid.NewV7,
			Now:          time.Now,
		}
	}
	New(complete())
	for name, drop := range map[string]func(*Deps){
		"Preservation": func(d *Deps) { d.Preservation = nil },
		"DB":           func(d *Deps) { d.DB = nil },
		"Events":       func(d *Deps) { d.Events = nil },
		"Identity":     func(d *Deps) { d.Identity = nil },
		"Seller":       func(d *Deps) { d.Seller = nil },
		"Social":       func(d *Deps) { d.Social = nil },
		"Jobs":         func(d *Deps) { d.Jobs = nil },
		"NewID":        func(d *Deps) { d.NewID = nil },
		"Now":          func(d *Deps) { d.Now = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := complete()
			drop(&d)
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "delegation.New：Deps."+name+" ") {
					t.Errorf("缺 %s：panic = %q，預期啟動時就失敗並指名欄位", name, msg)
				}
			}()
			New(d)
		})
	}
}

func TestNewRoleRevocationNamesEveryMissingDependency(t *testing.T) {
	t.Parallel()
	complete := func() RoleRevocationDeps {
		return RoleRevocationDeps{
			Logger:   slog.New(slog.DiscardHandler),
			DB:       &db.DB{},
			Events:   events.NewBus(),
			Identity: &identity.Module{},
			Social:   &social.ScheduleCanceler{},
			NewID:    uuid.NewV7,
			Now:      time.Now,
		}
	}
	NewRoleRevocation(complete())
	for name, drop := range map[string]func(*RoleRevocationDeps){
		"DB":       func(d *RoleRevocationDeps) { d.DB = nil },
		"Events":   func(d *RoleRevocationDeps) { d.Events = nil },
		"Identity": func(d *RoleRevocationDeps) { d.Identity = nil },
		"Social":   func(d *RoleRevocationDeps) { d.Social = nil },
		"NewID":    func(d *RoleRevocationDeps) { d.NewID = nil },
		"Now":      func(d *RoleRevocationDeps) { d.Now = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := complete()
			drop(&d)
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "delegation.NewRoleRevocation：Deps."+name+" ") {
					t.Errorf("缺 %s：panic = %q，預期啟動時就失敗並指名欄位", name, msg)
				}
			}()
			NewRoleRevocation(d)
		})
	}
}
