package delegation

import (
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func TestNewFailsAtConstructionWithoutEventsOrIDs(t *testing.T) {
	full := func() Deps {
		return Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, DB: &db.DB{}, Identity: &identity.Module{}, Jobs: jobs.NewDiscard(), Seller: &seller.Reader{}, Social: &social.Module{}, Events: events.NewBus(), NewID: uuid.NewV7, Now: time.Now}
	}
	for name, mutate := range map[string]func(*Deps){
		"Preservation": func(d *Deps) { d.Preservation = nil },
		"Events":       func(d *Deps) { d.Events = nil },
		"NewID":        func(d *Deps) { d.NewID = nil },
	} {
		d := full()
		mutate(&d)
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("缺 %s 時 New 要在建構時 panic，不能等到第一次結束代行", name)
				}
			}()
			New(d)
		}()
	}
	if New(full()) == nil {
		t.Fatal("依賴齊全時 New 要成功")
	}
}

func TestADelegatedScheduleWithoutBackgroundJobsFails(t *testing.T) {
	p := portsOf(Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, DB: &db.DB{}, Identity: &identity.Module{}, Seller: &seller.Reader{}, Social: &social.Module{}, Events: events.NewBus(), NewID: uuid.NewV7, Now: time.Now})
	p.Jobs = nil
	m := newModule(p)
	err := m.OnPostScheduled(t.Context(), social.PostScheduled{ScheduledBy: social.ScheduledBy{Kind: social.ScheduleByDelegation}})
	if err == nil {
		t.Fatal("沒有背景工作時不能收下代行排程：它永遠不會發布")
	}
}
