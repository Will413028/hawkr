package accountsuspension

import (
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func TestNewNamesEveryMissingDependency(t *testing.T) {
	t.Parallel()
	complete := func() Deps {
		return Deps{
			DB:       &db.DB{},
			Events:   events.NewBus(),
			Identity: &identity.Module{},
			Seller:   &seller.Module{},
		}
	}
	New(complete())
	for name, drop := range map[string]func(*Deps){
		"DB":       func(d *Deps) { d.DB = nil },
		"Events":   func(d *Deps) { d.Events = nil },
		"Identity": func(d *Deps) { d.Identity = nil },
		"Seller":   func(d *Deps) { d.Seller = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := complete()
			drop(&d)
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "accountsuspension.New：Deps."+name+" ") {
					t.Errorf("缺 %s：panic = %q，預期啟動時就失敗並指名欄位", name, msg)
				}
			}()
			New(d)
		})
	}
}
