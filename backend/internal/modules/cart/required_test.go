package cart

import (
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func TestNewNamesEveryMissingDependency(t *testing.T) {
	t.Parallel()
	complete := func() Deps {
		return Deps{
			Preservation: &preservation.Module{},
			DB:           &db.DB{},
			Catalog:      &catalog.Module{},
			Stores:       &seller.Module{},
			Shipping:     &shipping.Module{},
			Buyers:       &buyer.Module{},
			Jobs:         &jobs.Client{},
			Now:          time.Now,
		}
	}
	New(complete())
	for name, drop := range map[string]func(*Deps){
		"Preservation": func(d *Deps) { d.Preservation = nil },
		"DB":           func(d *Deps) { d.DB = nil },
		"Catalog":      func(d *Deps) { d.Catalog = nil },
		"Stores":       func(d *Deps) { d.Stores = nil },
		"Shipping":     func(d *Deps) { d.Shipping = nil },
		"Buyers":       func(d *Deps) { d.Buyers = nil },
		"Jobs":         func(d *Deps) { d.Jobs = nil },
		"Now":          func(d *Deps) { d.Now = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := complete()
			drop(&d)
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "cart.New：Deps."+name+" ") {
					t.Errorf("缺 %s：panic = %q，預期啟動時就失敗並指名欄位", name, msg)
				}
			}()
			New(d)
		})
	}
}
