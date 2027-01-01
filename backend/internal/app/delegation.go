package app

import (
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/assembly"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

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

func subscribeRoleRevocation(d *db.DB, bus *events.Bus, id *identity.Module, jc *jobs.Client, log *slog.Logger) {
	canceler := social.NewScheduleCanceler(social.ScheduleCancelerDeps{DB: d, Events: bus, Now: time.Now, Logger: log})
	revocation := delegation.NewRoleRevocation(delegation.RoleRevocationDeps{DB: d, Events: bus, Identity: id, Social: canceler, NewID: uuid.NewV7, Now: time.Now, Logger: log})
	events.Subscribe(bus, revocation.OnAdminRoleRevoked)
	notices := notification.NewDelegationNotices(notification.DelegationNoticesDeps{Logger: log, Preservation: assembly.NewPreservation(d, time.Now), DB: d, Jobs: jc, Now: time.Now, NewID: uuid.NewV7})
	events.Subscribe(bus, notices.OnDelegationSessionEnded)
}
