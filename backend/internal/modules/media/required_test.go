package media_test

import (
	"log/slog"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func TestNewNamesEveryMissingDependency(t *testing.T) {
	t.Parallel()
	complete := func() media.Deps {
		return media.Deps{
			Logger: slog.New(slog.DiscardHandler),
			DB:     &db.DB{},
			Jobs:   &jobs.Client{},
			Store:  mediatest.NewMemoryStore().ObjectStore(),
			NewID:  uuid.NewV7,
			Now:    time.Now,
		}
	}
	media.New(complete())
	for name, drop := range map[string]func(*media.Deps){
		"DB":    func(d *media.Deps) { d.DB = nil },
		"Jobs":  func(d *media.Deps) { d.Jobs = nil },
		"Store": func(d *media.Deps) { d.Store = nil },
		"NewID": func(d *media.Deps) { d.NewID = nil },
		"Now":   func(d *media.Deps) { d.Now = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := complete()
			drop(&d)
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "media.New：Deps."+name+" ") {
					t.Errorf("缺 %s：panic = %q，預期啟動時就失敗並指名欄位", name, msg)
				}
			}()
			media.New(d)
		})
	}
}
