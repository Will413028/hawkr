package app

import (
	"context"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

type noSeller struct{}

func (noSeller) Store(context.Context, int64) (seller.Store, error) { return seller.Store{}, nil }

type noSocial struct{ delegation.Social }

// events.PublishRequired（指名的 handler 不在就失敗關閉），不在這裡；serve、worker 與 CLI 的組裝（newDelegation、newDelegationOffline）都經過它，
// 所以這個測試確認正式組裝真的接了這些事件，兩條路徑各一次。
func TestNewDelegationSubscribesEveryPostAndProductWriteEvent(t *testing.T) {
	bus := events.NewBus()
	m := newDelegation(bus, delegation.Deps{Seller: noSeller{}, Social: noSocial{}, NewID: uuid.NewV7})
	subscribeDelegation(bus, m)
	assertAuditHandlers(t, bus)
}

func assertAuditHandlers(t *testing.T, bus *events.Bus) {
	t.Helper()
	for name, ok := range map[string]bool{
		"PostCreated":              events.HasNamed[social.PostCreated](bus, delegatedactor.AuditHandler),
		"PostUpdated":              events.HasNamed[social.PostUpdated](bus, delegatedactor.AuditHandler),
		"PostPublished":            events.HasNamed[social.PostPublished](bus, delegatedactor.AuditHandler),
		"PostUnpublished":          events.HasNamed[social.PostUnpublished](bus, delegatedactor.AuditHandler),
		"PostScheduled":            events.HasNamed[social.PostScheduled](bus, delegatedactor.AuditHandler),
		"PostPublishRepeated":      events.HasNamed[social.PostPublishRepeated](bus, delegatedactor.AuditHandler),
		"PostUnpublishRepeated":    events.HasNamed[social.PostUnpublishRepeated](bus, delegatedactor.AuditHandler),
		"ProductCreated":           events.HasNamed[catalog.ProductCreated](bus, delegatedactor.AuditHandler),
		"ProductUpdated":           events.HasNamed[catalog.ProductUpdated](bus, delegatedactor.AuditHandler),
		"ProductPublished":         events.HasNamed[catalog.ProductPublished](bus, delegatedactor.AuditHandler),
		"ProductUnpublished":       events.HasNamed[catalog.ProductUnpublished](bus, delegatedactor.AuditHandler),
		"ProductPublishRepeated":   events.HasNamed[catalog.ProductPublishRepeated](bus, delegatedactor.AuditHandler),
		"ProductUnpublishRepeated": events.HasNamed[catalog.ProductUnpublishRepeated](bus, delegatedactor.AuditHandler),
		"ProductsUnpublished":      events.HasNamed[catalog.ProductsUnpublished](bus, delegatedactor.AuditHandler),
	} {
		if !ok {
			t.Errorf("%s 沒有訂閱者", name)
		}
	}
}
