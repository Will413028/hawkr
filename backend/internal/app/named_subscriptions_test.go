package app

import (
	"log/slog"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/assembly"

	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/gcis"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/seal"
)

func assertNamedSubscriptions(t *testing.T, bus *events.Bus) {
	t.Helper()
	listed, err := os.ReadFile("testdata/named_subscriptions.txt")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.TrimSpace(string(listed)), "\n")
	var got []string
	for _, s := range bus.Named() {
		got = append(got, strings.TrimPrefix(s, "github.com/Will413028/hawkr/backend/"))
	}
	for _, s := range got {
		if !slices.Contains(want, s) {
			t.Errorf("指名訂閱沒登記在 testdata/named_subscriptions.txt：%s", s)
		}
	}
	for _, s := range want {
		if !slices.Contains(got, s) {
			t.Errorf("登記的指名訂閱沒有接上：%s", s)
		}
	}
	if !t.Failed() && !slices.Equal(got, want) {
		t.Errorf("指名訂閱的次數或順序和清單不同：%v", got)
	}
}

func TestEveryListedNamedSubscriptionIsWired(t *testing.T) {
	bus := events.NewBus()
	subscribeAppEvents(&assembly.Modules{
		Core: assembly.Core{
			Bus: bus, DB: &db.DB{}, Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{},
			Buyer: &buyer.Module{}, Seller: seller.New(seller.Deps{
				NewID:        uuid.NewV7,
				Logger:       slog.New(slog.DiscardHandler),
				Preservation: &preservation.Module{},
				DB:           &db.DB{}, Events: bus, Jobs: jobs.NewDiscard(), Identity: &identity.Module{}, Media: &media.Module{}, Buyer: &buyer.Module{}, KYCMAC: &seal.MAC{},
				Payment: &payment.Module{}, Registry: seller.NewRegistry(&gcis.Client{}), Now: time.Now,
			}), Shipping: &shipping.Module{}, Catalog: &catalog.Module{}, ContentMatch: &contentmatch.Module{}, RepostQueue: &moderation.RepostQueue{},
		},
		Coupon: &coupon.Module{}, Cart: &cart.Module{}, Review: &review.Module{}, IM: &im.Module{}, CRM: &crm.Module{},
		Social: &social.Module{}, ImageAI: &imageai.Module{}, Delegation: &delegation.Module{},
		AssistantRetention: &assistant.Retention{}, Notification: &notification.Module{}, ProcurementSubscriber: &procurement.Module{}, Ordering: &ordering.Module{},
		Offboarding: &offboarding.Module{},
	}, &moderation.Retention{}, &moderation.Sanctions{})
	assertNamedSubscriptions(t, bus)
}
