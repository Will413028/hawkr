package app

import (
	"github.com/Will413028/hawkr/backend/internal/assembly"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func subscribeAppEvents(w *assembly.Modules, retention *moderation.Retention) {
	events.Subscribe(w.Bus, w.Ordering.OnPaymentChanged)
	events.Subscribe(w.Bus, w.Ordering.OnRefundWaiverVoided)
	events.Subscribe(w.Bus, w.Ordering.OnStoreSuspended)
	subscribeBuyerLifecycle(w.Bus, w.Buyer)
	subscribeCatalogFavorites(w.Bus, w.Catalog)
	subscribeCatalogBuyerErasure(w.Bus, w.Catalog)
	subscribeCatalogStoreRetired(w.Bus, w.Catalog)
	subscribeCatalogMeasures(w.Bus, w.Catalog)
	subscribeCatalogAuthorityOrders(w.Bus, w.Catalog)
	subscribeCatalogShippingProfiles(w.Bus, w.Catalog)
	subscribeShippingStoreOpened(w.Bus, w.Shipping)
	subscribeSellerPayout(w.Bus, w.Seller)
	subscribeOffboarding(w.Bus, w.Offboarding)
	subscribeSellerBuyerErasure(w.Bus, w.Seller)
	subscribeModuleEvents(w, retention)
	subscribeContentMatchMeasures(w.Bus, w.DB, w.ContentMatch)
}

func subscribeModuleEvents(w *assembly.Modules, retention *moderation.Retention) {
	subscribeCartEvents(w.Bus, w.Cart)
	subscribeCouponEvents(w.Bus, w.Coupon)
	subscribeOrderingBuyerLifecycle(w.Bus, w.Ordering)
	subscribeReview(w.Bus, w.Review)
	subscribeIM(w.Bus, w.IM)
	subscribeCRM(w.Bus, w.CRM)
	subscribeSocial(w.Bus, w.Social)
	subscribeProcurement(w.Bus, w.ProcurementSubscriber)
	subscribeAssistant(w.Bus, w.AssistantRetention)
	subscribeImageAI(w.Bus, w.ImageAI)
	subscribeDelegation(w.Bus, w.Delegation)
	subscribeModeration(w.Bus, retention)
	subscribeNotification(w.Bus, w.Notification)
}

func subscribeOffboarding(bus *events.Bus, m *offboarding.Module) {
	events.Subscribe(bus, m.OnStoreClosingReasonAdded)
	events.Subscribe(bus, m.OnOrderPaid)
	events.Subscribe(bus, m.OnOrderCompleted)
	events.Subscribe(bus, m.OnOrderCancelled)
	events.Subscribe(bus, m.OnReturnRequestRejected)
	events.Subscribe(bus, m.OnReturnReceiptConfirmed)
	events.Subscribe(bus, m.OnReturnRequestLapsed)
	events.Subscribe(bus, m.OnAfterSaleWithdrawn)
	events.Subscribe(bus, m.OnNotReceivedReportApproved)
	events.Subscribe(bus, m.OnNotReceivedReportRejected)
	events.Subscribe(bus, m.OnSellerRefundIssued)
}
