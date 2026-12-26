package seller

import (
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/gcis"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/seal"
)

type requiredProductStores struct{ ProductStores }

func TestNewNamesEveryMissingDependency(t *testing.T) {
	t.Parallel()
	complete := func() Deps {
		return Deps{
			DB:            &db.DB{},
			Events:        events.NewBus(),
			Jobs:          &jobs.Client{},
			Identity:      &identity.Module{},
			Media:         &media.Module{},
			KYCMAC:        &seal.MAC{},
			Payment:       &payment.Module{},
			Registry:      NewRegistry(&gcis.Client{}),
			ProductStores: requiredProductStores{},
			Now:           time.Now,
			Calendar:      &bizcalendar.Store{},
			ContentMatch:  &contentmatch.Module{},
		}
	}
	New(complete())
	for name, drop := range map[string]func(*Deps){
		"DB":            func(d *Deps) { d.DB = nil },
		"Events":        func(d *Deps) { d.Events = nil },
		"Jobs":          func(d *Deps) { d.Jobs = nil },
		"Identity":      func(d *Deps) { d.Identity = nil },
		"Media":         func(d *Deps) { d.Media = nil },
		"KYCMAC":        func(d *Deps) { d.KYCMAC = nil },
		"Payment":       func(d *Deps) { d.Payment = nil },
		"Registry":      func(d *Deps) { d.Registry = nil },
		"ProductStores": func(d *Deps) { d.ProductStores = nil },
		"Now":           func(d *Deps) { d.Now = nil },
		"Calendar":      func(d *Deps) { d.Calendar = nil },
		"ContentMatch":  func(d *Deps) { d.ContentMatch = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := complete()
			drop(&d)
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "seller.New：Deps."+name+" ") {
					t.Errorf("缺 %s：panic = %q，預期啟動時就失敗並指名欄位", name, msg)
				}
			}()
			New(d)
		})
	}
}
