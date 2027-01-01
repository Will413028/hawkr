package media_test

import (
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func TestNewRefusesMissingOrUnbuiltDependencies(t *testing.T) {
	t.Parallel()
	complete := func() media.Deps {
		return media.Deps{Logger: slog.New(slog.DiscardHandler), DB: &db.DB{}, Jobs: jobs.NewDiscard(), Store: mediatest.NewMemoryStore().ObjectStore(), NewID: uuid.NewV7, Now: time.Now}
	}
	for name, breakIt := range map[string]func(*media.Deps){
		"沒有 Jobs":  func(d *media.Deps) { d.Jobs = nil },
		"沒有 Store": func(d *media.Deps) { d.Store = nil },
		"零值 Store": func(d *media.Deps) { d.Store = &media.ObjectStore{} },
	} {
		t.Run(name, func(t *testing.T) {
			d := complete()
			breakIt(&d)
			defer func() {
				if recover() == nil {
					t.Error("New 沒有拒絕")
				}
			}()
			media.New(d)
		})
	}
}
