package discovery

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

func TestNewNamesEveryMissingDependency(t *testing.T) {
	t.Parallel()
	complete := func() Deps {
		return Deps{
			Logger:   slog.New(slog.DiscardHandler),
			DB:       &db.DB{},
			Orders:   &ordering.Reader{},
			Products: &catalog.Module{},
			Reviews:  &review.Module{},
			Stores:   &seller.Module{},
			Audit:    &adminaudit.Log{},
			Now:      time.Now,
		}
	}
	New(complete())
	for name, drop := range map[string]func(*Deps){
		"DB":       func(d *Deps) { d.DB = nil },
		"Orders":   func(d *Deps) { d.Orders = nil },
		"Products": func(d *Deps) { d.Products = nil },
		"Reviews":  func(d *Deps) { d.Reviews = nil },
		"Stores":   func(d *Deps) { d.Stores = nil },
		"Audit":    func(d *Deps) { d.Audit = nil },
		"Now":      func(d *Deps) { d.Now = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := complete()
			drop(&d)
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "discovery.New：Deps."+name+" ") {
					t.Errorf("缺 %s：panic = %q，預期啟動時就失敗並指名欄位", name, msg)
				}
			}()
			New(d)
		})
	}
}
