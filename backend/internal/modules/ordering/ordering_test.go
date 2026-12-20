package ordering

import (
	"context"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type stubCalendar struct{}

func (stubCalendar) Load(context.Context) (*bizcalendar.Calendar, error) {
	return &bizcalendar.Calendar{}, nil
}

func TestNewFailsAtConstructionWithoutRequiredDependencies(t *testing.T) {
	t.Parallel()
	full := func() Deps {
		return Deps{
			DB:       &db.DB{},
			Calendar: stubCalendar{},
			Now:      time.Now,
		}
	}
	for name, mutate := range map[string]func(*Deps){
		"DB":       func(d *Deps) { d.DB = nil },
		"Calendar": func(d *Deps) { d.Calendar = nil },
		"Now":      func(d *Deps) { d.Now = nil },
	} {
		d := full()
		mutate(&d)
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("缺 %s 時 New 要在建構時 panic", name)
				}
			}()
			New(d)
		}()
	}
	if New(full()) == nil {
		t.Fatal("依賴齊全時 New 要成功")
	}
}
