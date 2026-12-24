package app

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func TestConstructedBusRegistersBuyerErasureHandlers(t *testing.T) {
	bus := events.NewBus()
	subscribeReview(bus, new(review.Module))
	subscribeIM(bus, new(im.Module))
	subscribeSocial(bus, new(social.Module))
	subscribeCRM(bus, new(crm.Module))
	subscribeSellerBuyerErasure(bus, new(seller.Module))
	for _, name := range []string{"review.buyer_erasable", "im.buyer_erasable", "social.buyer_erasable", "crm.buyer_erasable", "seller.buyer_erasable"} {
		if !events.HasNamed[buyer.BuyerErasable](bus, name) {
			t.Errorf("%s 沒有訂閱 BuyerErasable", name)
		}
	}
}
