package app

import (
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func newCart(d *db.DB, jc jobs.Enqueuer, catalogModule *catalog.Module, sellers *seller.Module, buyers *buyer.Module) *cart.Module {
	return cart.New(cart.Deps{DB: d, BuyerAccounts: buyer.AccountLookup(d), Catalog: catalogModule, Stores: sellers, Buyers: buyers, Jobs: jc, Now: time.Now})
}

func subscribeCartEvents(bus *events.Bus, m *cart.Module) {
	events.SubscribeNamed(bus, "cart.buyer_erasable", m.OnBuyerErasable)
}
