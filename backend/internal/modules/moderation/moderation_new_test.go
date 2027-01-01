package moderation

import (
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func TestNewRefusesAMissingJobsClient(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		build func()
		want  string
	}{
		"模組": {func() {
			New(Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, DB: &db.DB{}, Events: &events.Bus{}, Social: &social.Module{}, Review: &review.Module{}, IM: &im.Module{}, Seller: &seller.Module{}, Buyer: &buyer.Module{}, Catalog: &catalog.Module{}, Identity: &identity.Module{}, Media: &media.Module{}, Payment: &payment.Module{}, Calendar: &bizcalendar.Store{}, ContentMatch: &contentmatch.Module{}, Orders: &ordering.Reader{}, NewID: uuid.NewV7, Now: time.Now})
		}, "moderation.New：Deps.Jobs 必填"},
		"保存期清除": {func() {
			NewRetention(RetentionDeps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, DB: &db.DB{}, Buyer: &buyer.Module{}, Seller: &seller.Module{}, Media: &media.Module{}, Now: time.Now})
		}, "moderation.NewRetention：Deps.Jobs 必填"},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if got := recover(); got != c.want {
					t.Errorf("panic = %v，預期 %q", got, c.want)
				}
			}()
			c.build()
		})
	}
}
