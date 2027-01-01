package assistant

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
)

func TestNewRefusesEachMissingModuleAndProvider(t *testing.T) {
	t.Parallel()
	full := func() Deps {
		return Deps{Logger: slog.New(slog.DiscardHandler), DB: &db.DB{}, LLM: llm.NewFakeModel(llm.NewFake()), Orders: &ordering.Module{}, Sellers: &seller.Module{}, Buyers: &buyer.Module{}}
	}
	if err := New(full()).Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	for want, drop := range map[string]func(*Deps){
		"Deps.LLM":     func(d *Deps) { d.LLM = llm.Model{} },
		"Deps.Orders":  func(d *Deps) { d.Orders = nil },
		"Deps.Sellers": func(d *Deps) { d.Sellers = nil },
		"Deps.Buyers":  func(d *Deps) { d.Buyers = nil },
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

func TestNewRetentionRefusesEachMissingDependency(t *testing.T) {
	t.Parallel()
	full := func() RetentionDeps {
		return RetentionDeps{Preservation: &preservation.Module{}, DB: &db.DB{}, Jobs: jobs.NewDiscard(), Now: time.Now, Logger: slog.New(slog.DiscardHandler)}
	}
	NewRetention(full())
	for name, drop := range map[string]func(*RetentionDeps){
		"Preservation": func(d *RetentionDeps) { d.Preservation = nil },
		"DB":           func(d *RetentionDeps) { d.DB = nil },
		"Jobs":         func(d *RetentionDeps) { d.Jobs = nil },
		"Now":          func(d *RetentionDeps) { d.Now = nil },
		"Logger":       func(d *RetentionDeps) { d.Logger = nil },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("缺 %s 要 panic", name)
				}
			}()
			d := full()
			drop(&d)
			NewRetention(d)
		}()
	}
}
