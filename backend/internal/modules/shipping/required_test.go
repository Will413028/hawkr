package shipping

import (
	"strings"
	"testing"
	"time"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func TestNewNamesEveryMissingDependency(t *testing.T) {
	t.Parallel()
	complete := func() Deps {
		return Deps{DB: &db.DB{}, Events: events.NewBus(), Stores: &seller.Module{}, Now: time.Now, NewID: uuid.NewV7}
	}
	New(complete())
	for name, drop := range map[string]func(*Deps){
		"DB":     func(d *Deps) { d.DB = nil },
		"Events": func(d *Deps) { d.Events = nil },
		"Stores": func(d *Deps) { d.Stores = nil },
		"Now":    func(d *Deps) { d.Now = nil },
		"NewID":  func(d *Deps) { d.NewID = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := complete()
			drop(&d)
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "shipping.New：Deps."+name+" ") {
					t.Errorf("缺 %s：panic = %q，預期啟動時就失敗並指名欄位", name, msg)
				}
			}()
			New(d)
		})
	}
}
