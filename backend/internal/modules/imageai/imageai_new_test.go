package imageai

import (
	"log/slog"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
)

func TestNewRefusesEachMissingModuleAndProvider(t *testing.T) {
	t.Parallel()
	full := func() Deps {
		return Deps{Log: slog.New(slog.DiscardHandler), NewID: uuid.NewV7, DB: &db.DB{}, Now: time.Now, Seller: &seller.Module{}, Media: &media.Module{}, Images: llm.DisabledImage()}
	}
	New(full())
	for want, drop := range map[string]func(*Deps){
		"Deps.Seller": func(d *Deps) { d.Seller = nil },
		"Deps.Media":  func(d *Deps) { d.Media = nil },
		"Deps.Images": func(d *Deps) { d.Images = llm.ImageModel{} },
	} {
		func() {
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, want) {
					t.Errorf("panic = %q，要指名 %s", msg, want)
				}
			}()
			d := full()
			drop(&d)
			New(d)
		}()
	}
}
