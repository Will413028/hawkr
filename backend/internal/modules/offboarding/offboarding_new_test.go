package offboarding

import (
	"log/slog"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func TestNewRefusesMissingDependencies(t *testing.T) {
	t.Parallel()
	full := Deps{Logger: slog.New(slog.DiscardHandler), DB: &db.DB{}, Identity: &identity.Module{}, Buyer: &buyer.Module{}, Seller: &seller.Module{}, Ordering: &ordering.Module{Reader: &ordering.Reader{}}, Events: &events.Bus{}, Jobs: jobs.NewDiscard(), Now: time.Now}
	for name, omit := range map[string]func(*Deps){
		"Ordering": func(d *Deps) { d.Ordering = nil },
		"Jobs":     func(d *Deps) { d.Jobs = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := full
			omit(&d)
			defer func() {
				if got := recover(); got != "offboarding.New：Deps."+name+" 必填" {
					t.Errorf("panic = %v，預期缺依賴", got)
				}
			}()
			New(d)
		})
	}
}
