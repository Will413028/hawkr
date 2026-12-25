package app

import (
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func newDelegation(bus *events.Bus, d delegation.Deps) *delegation.Module {
	d.Events = bus
	return delegation.New(d)
}

func subscribeDelegation(bus *events.Bus, m *delegation.Module) {
	events.Subscribe(bus, m.OnAdminRoleRevoked)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnPostPublished)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnPostCreated)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnPostUpdated)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnPostUnpublished)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnPostScheduled)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnPostPublishRepeated)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnPostUnpublishRepeated)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnPostUnscheduled)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnPostUnscheduleRepeated)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnPostDeleted)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnProductCreated)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnProductUpdated)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnProductPublished)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnProductUnpublished)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnProductPublishRepeated)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnProductUnpublishRepeated)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnProductsUnpublished)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnProductDrafted)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnProductDraftRepeated)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnProductDeleted)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnProductStockAdjusted)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnProductStockSet)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnStoreProfileUpdated)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnStoreProfileUpdateRepeated)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnOrderShipped)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnOrderCancelled)
	events.SubscribeNamed(bus, delegatedactor.AuditHandler, m.OnSellerRefundIssued)
	events.Subscribe(bus, m.OnStoreSuspended)
	events.Subscribe(bus, m.OnStoreClosed)
	events.Subscribe(bus, m.OnStoreClosing)
}

func newDelegationOffline(d *db.DB, bus *events.Bus, id *identity.Module, log *slog.Logger) (*delegation.Module, error) {
	jc, err := jobs.NewInsertOnly(d)
	if err != nil {
		return nil, err
	}
	reader := seller.NewReader(d, time.Now)
	deps := delegation.Deps{DB: d, StoreAccounts: seller.AccountLookup(d), Identity: id, Seller: reader, NewID: uuid.NewV7, Now: time.Now, Logger: log}
	deps.Social = social.New(social.Deps{
		DB: d, Parties: accountParties(d), Events: bus, Jobs: jc, Stores: reader, StoreBlocks: noStoreBlocks{},
		ScheduleAuthorizers: scheduleAuthorizers(delegation.NewScheduleAuthorizer(deps)),
		NewID:               uuid.NewV7, Now: time.Now, Logger: log,
	})
	m := newDelegation(bus, deps)
	subscribeDelegation(bus, m)
	subscribeNotification(bus, newNotificationOffline(d, id, jc, log))
	return m, nil
}
