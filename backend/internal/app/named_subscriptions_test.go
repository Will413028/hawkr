package app

import (
	"log/slog"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/assembly"

	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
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
			Bus: bus, DB: &db.DB{}, Logger: slog.New(slog.DiscardHandler),
			Buyer: &buyer.Module{}, Seller: &seller.Module{}, Shipping: &shipping.Module{}, Catalog: &catalog.Module{}, ContentMatch: &contentmatch.Module{},
		},
		Coupon: &coupon.Module{}, Cart: &cart.Module{}, Review: &review.Module{}, IM: &im.Module{}, CRM: &crm.Module{},
		Social: &social.Module{}, ImageAI: &imageai.Module{}, Delegation: &delegation.Module{},
		AssistantRetention: &assistant.Retention{}, Notification: &notification.Module{}, ProcurementSubscriber: &procurement.Module{}, Ordering: &ordering.Module{},
		Offboarding: &offboarding.Module{},
	}, &moderation.Retention{})
	assertNamedSubscriptions(t, bus)
}
