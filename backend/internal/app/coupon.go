package app

import (
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

func accountParties(d *db.DB) preservation.PartyAccounts {
	return preservation.PartyAccounts{Buyers: buyer.AccountLookup(d), Stores: seller.AccountLookup(d)}
}

func newCoupon(d *db.DB, jc *jobs.Client, sellers *seller.Module, buyers *buyer.Module, bus *events.Bus) *coupon.Module {
	return coupon.New(coupon.Deps{DB: d, Stores: sellers, Buyers: buyers, Events: bus, Jobs: jc, NewID: uuid.NewV7, Now: time.Now})
}

func subscribeCouponEvents(bus *events.Bus, m *coupon.Module) {
	events.SubscribeNamed(bus, "coupon.buyer_deleted", m.OnBuyerDeleted)
	events.SubscribeNamed(bus, "coupon.buyer_erasable", m.OnBuyerErasable)
}
