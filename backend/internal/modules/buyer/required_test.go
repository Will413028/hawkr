package buyer

import (
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type requiredSKUs struct{ model.SKUs }

func TestNewNamesEveryMissingDependency(t *testing.T) {
	t.Parallel()
	complete := func() Deps {
		return Deps{
			DB:     &db.DB{},
			Events: events.NewBus(),
			Media:  &media.Module{},
			SKUs:   requiredSKUs{},
			Jobs:   &jobs.Client{},
			Now:    time.Now,
		}
	}
	New(complete())
	for name, drop := range map[string]func(*Deps){
		"DB":     func(d *Deps) { d.DB = nil },
		"Events": func(d *Deps) { d.Events = nil },
		"Media":  func(d *Deps) { d.Media = nil },
		"SKUs":   func(d *Deps) { d.SKUs = nil },
		"Jobs":   func(d *Deps) { d.Jobs = nil },
		"Now":    func(d *Deps) { d.Now = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := complete()
			drop(&d)
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "buyer.New：Deps."+name+" ") {
					t.Errorf("缺 %s：panic = %q，預期啟動時就失敗並指名欄位", name, msg)
				}
			}()
			New(d)
		})
	}
}

func TestNewEnrollmentNamesEveryMissingDependency(t *testing.T) {
	t.Parallel()
	complete := func() EnrollmentDeps {
		return EnrollmentDeps{
			DB:  &db.DB{},
			Now: time.Now,
		}
	}
	NewEnrollment(complete())
	for name, drop := range map[string]func(*EnrollmentDeps){
		"DB":  func(d *EnrollmentDeps) { d.DB = nil },
		"Now": func(d *EnrollmentDeps) { d.Now = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := complete()
			drop(&d)
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "buyer.NewEnrollment：Deps."+name+" ") {
					t.Errorf("缺 %s：panic = %q，預期啟動時就失敗並指名欄位", name, msg)
				}
			}()
			NewEnrollment(d)
		})
	}
}
