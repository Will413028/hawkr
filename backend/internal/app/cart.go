package app

import (
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func newCart(d *db.DB, catalogModule *catalog.Module, sellers *seller.Module, buyers *buyer.Module) *cart.Module {
	return cart.New(cart.Deps{DB: d, Catalog: catalogModule, Stores: sellers, Buyers: buyers, Now: time.Now})
}

func subscribeCartEvents(bus *events.Bus, m *cart.Module) {
	events.SubscribeNamed(bus, "cart.buyer_deleted", m.OnBuyerDeleted)
}
