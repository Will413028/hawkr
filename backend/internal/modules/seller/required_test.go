package seller

import (
	"log/slog"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/gcis"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/seal"
)

func TestNewNamesEveryMissingDependency(t *testing.T) {
	t.Parallel()
	complete := func() Deps {
		return Deps{
			Logger:       slog.New(slog.DiscardHandler),
			Preservation: &preservation.Module{},
			DB:           &db.DB{},
			Events:       events.NewBus(),
			Jobs:         &jobs.Client{},
			Identity:     &identity.Module{},
			Media:        &media.Module{},
			Buyer:        &buyer.Module{},
			KYCMAC:       &seal.MAC{},
			Payment:      &payment.Module{},
			Registry:     NewRegistry(&gcis.Client{}),
			NewID:        uuid.NewV7,
			Now:          time.Now,
		}
	}
	New(complete())
	for name, drop := range map[string]func(*Deps){
		"Preservation": func(d *Deps) { d.Preservation = nil },
		"DB":           func(d *Deps) { d.DB = nil },
		"Events":       func(d *Deps) { d.Events = nil },
		"Jobs":         func(d *Deps) { d.Jobs = nil },
		"Identity":     func(d *Deps) { d.Identity = nil },
		"Media":        func(d *Deps) { d.Media = nil },
		"Buyer":        func(d *Deps) { d.Buyer = nil },
		"KYCMAC":       func(d *Deps) { d.KYCMAC = nil },
		"Payment":      func(d *Deps) { d.Payment = nil },
		"Registry":     func(d *Deps) { d.Registry = nil },
		"NewID":        func(d *Deps) { d.NewID = nil },
		"Now":          func(d *Deps) { d.Now = nil },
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
