package ordering

import (
	"log/slog"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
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
			Jobs:         &jobs.Client{},
			Calendar:     &bizcalendar.Store{},
			Buyers:       &buyer.Module{},
			Stores:       &seller.Module{},
			Shipping:     &shipping.Module{},
			Catalog:      &catalog.Module{},
			Cart:         &cart.Module{},
			Coupon:       &coupon.Module{},
			Payments:     &payment.Module{},
			Media:        &media.Module{},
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
		"Calendar":     func(d *Deps) { d.Calendar = nil },
		"Buyers":       func(d *Deps) { d.Buyers = nil },
		"Stores":       func(d *Deps) { d.Stores = nil },
		"Shipping":     func(d *Deps) { d.Shipping = nil },
		"Catalog":      func(d *Deps) { d.Catalog = nil },
		"Cart":         func(d *Deps) { d.Cart = nil },
		"Coupon":       func(d *Deps) { d.Coupon = nil },
		"Payments":     func(d *Deps) { d.Payments = nil },
		"Media":        func(d *Deps) { d.Media = nil },
		"NewID":        func(d *Deps) { d.NewID = nil },
		"Now":          func(d *Deps) { d.Now = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := complete()
			drop(&d)
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "ordering.New：Deps."+name+" ") {
					t.Errorf("缺 %s：panic = %q，預期啟動時就失敗並指名欄位", name, msg)
				}
			}()
			New(d)
		})
	}
}
