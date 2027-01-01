package content

import (
	"log/slog"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

func TestNewNamesEveryMissingDependency(t *testing.T) {
	t.Parallel()
	complete := func() Deps {
		return Deps{
			Logger:   slog.New(slog.DiscardHandler),
			DB:       &db.DB{},
			Social:   &social.Module{},
			Products: &catalog.Module{},
			Media:    &media.Module{},
			NewID:    uuid.NewV7,
			Now:      time.Now,
		}
	}
	New(complete())
	for name, drop := range map[string]func(*Deps){
		"DB":       func(d *Deps) { d.DB = nil },
		"Social":   func(d *Deps) { d.Social = nil },
		"Products": func(d *Deps) { d.Products = nil },
		"Media":    func(d *Deps) { d.Media = nil },
		"NewID":    func(d *Deps) { d.NewID = nil },
		"Now":      func(d *Deps) { d.Now = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := complete()
			drop(&d)
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "content.New：Deps."+name+" ") {
					t.Errorf("缺 %s：panic = %q，預期啟動時就失敗並指名欄位", name, msg)
				}
			}()
			New(d)
		})
	}
}
