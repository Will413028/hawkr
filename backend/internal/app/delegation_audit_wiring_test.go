package app

import (
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func TestNewDelegationSubscribesEveryDelegatedWriteEvent(t *testing.T) {
	bus := events.NewBus()
	m := delegation.New(delegation.Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, DB: &db.DB{}, Identity: &identity.Module{}, Jobs: jobs.NewDiscard(), Now: time.Now, Events: bus, Seller: &seller.Reader{}, Social: &social.Module{}, NewID: uuid.NewV7})
	subscribeDelegation(bus, m)
	assertAuditHandlers(t, bus)
}

func assertAuditHandlers(t *testing.T, bus *events.Bus) {
	t.Helper()
	for name, ok := range map[string]bool{
		"PostCreated":                events.HasNamed[social.PostCreated](bus, delegatedactor.AuditHandler),
		"PostUpdated":                events.HasNamed[social.PostUpdated](bus, delegatedactor.AuditHandler),
		"PostPublished":              events.HasNamed[social.PostPublished](bus, delegatedactor.AuditHandler),
		"PostUnpublished":            events.HasNamed[social.PostUnpublished](bus, delegatedactor.AuditHandler),
		"PostScheduled":              events.HasNamed[social.PostScheduled](bus, delegatedactor.AuditHandler),
		"PostPublishRepeated":        events.HasNamed[social.PostPublishRepeated](bus, delegatedactor.AuditHandler),
		"PostUnpublishRepeated":      events.HasNamed[social.PostUnpublishRepeated](bus, delegatedactor.AuditHandler),
		"ProductCreated":             events.HasNamed[catalog.ProductCreated](bus, delegatedactor.AuditHandler),
		"ProductUpdated":             events.HasNamed[catalog.ProductUpdated](bus, delegatedactor.AuditHandler),
		"ProductPublished":           events.HasNamed[catalog.ProductPublished](bus, delegatedactor.AuditHandler),
		"ProductUnpublished":         events.HasNamed[catalog.ProductUnpublished](bus, delegatedactor.AuditHandler),
		"ProductPublishRepeated":     events.HasNamed[catalog.ProductPublishRepeated](bus, delegatedactor.AuditHandler),
		"ProductUnpublishRepeated":   events.HasNamed[catalog.ProductUnpublishRepeated](bus, delegatedactor.AuditHandler),
		"ProductsUnpublished":        events.HasNamed[catalog.ProductsUnpublished](bus, delegatedactor.AuditHandler),
		"ProductDrafted":             events.HasNamed[catalog.ProductDrafted](bus, delegatedactor.AuditHandler),
		"ProductDraftRepeated":       events.HasNamed[catalog.ProductDraftRepeated](bus, delegatedactor.AuditHandler),
		"ProductDeleted":             events.HasNamed[catalog.ProductDeleted](bus, delegatedactor.AuditHandler),
		"ProductStockAdjusted":       events.HasNamed[catalog.ProductStockAdjusted](bus, delegatedactor.AuditHandler),
		"ProductStockSet":            events.HasNamed[catalog.ProductStockSet](bus, delegatedactor.AuditHandler),
		"OrderShipped":               events.HasNamed[ordering.OrderShipped](bus, delegatedactor.AuditHandler),
		"OrderCancelled":             events.HasNamed[ordering.OrderCancelled](bus, delegatedactor.AuditHandler),
		"SellerRefundIssued":         events.HasNamed[ordering.SellerRefundIssued](bus, delegatedactor.AuditHandler),
		"StoreProfileUpdated":        events.HasNamed[seller.StoreProfileUpdated](bus, delegatedactor.AuditHandler),
		"StoreProfileUpdateRepeated": events.HasNamed[seller.StoreProfileUpdateRepeated](bus, delegatedactor.AuditHandler),
	} {
		if !ok {
			t.Errorf("%s 沒有訂閱者", name)
		}
	}
}
