package app

import (
	"errors"
	"log/slog"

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
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type moduleEventWiring struct {
	Bus          *events.Bus
	DB           *db.DB
	Logger       *slog.Logger
	Jobs         jobs.Enqueuer
	Coupon       *coupon.Module
	Cart         *cart.Module
	Review       *review.Module
	IM           *im.Module
	CRM          *crm.Module
	Social       *social.Module
	ImageAI      *imageai.Module
	Delegation   *delegation.Module
	Moderation   *moderation.Retention
	Assistant    *assistant.Retention
	Notification *notification.Module
	Media        procurement.MediaAssets
	Runs         procurement.JobQueue
	Ordering     *ordering.Module
}

type appEventWiring struct {
	moduleEventWiring
	Buyer        *buyer.Module
	Seller       *seller.Module
	Catalog      *catalog.Module
	Payment      *payment.Module
	Offboarding  *offboarding.Module
	ContentMatch *contentmatch.Module
}

func validateAppEventWiring(w appEventWiring) error {
	if w.Bus == nil {
		return errors.New("app: missing required event dependency Bus")
	}
	if w.DB == nil {
		return errors.New("app: missing required event dependency DB")
	}
	if w.Logger == nil {
		return errors.New("app: missing required event dependency Logger")
	}
	if w.Jobs == nil {
		return errors.New("app: missing required event dependency Jobs")
	}
	if w.Runs == nil {
		return errors.New("app: missing required event dependency Runs")
	}
	if w.Coupon == nil {
		return errors.New("app: missing required event dependency Coupon")
	}
	if w.Cart == nil {
		return errors.New("app: missing required event dependency Cart")
	}
	if w.Review == nil {
		return errors.New("app: missing required event dependency Review")
	}
	if w.IM == nil {
		return errors.New("app: missing required event dependency IM")
	}
	if w.CRM == nil {
		return errors.New("app: missing required event dependency CRM")
	}
	if w.Social == nil {
		return errors.New("app: missing required event dependency Social")
	}
	if w.ImageAI == nil {
		return errors.New("app: missing required event dependency ImageAI")
	}
	if w.Delegation == nil {
		return errors.New("app: missing required event dependency Delegation")
	}
	if w.Moderation == nil {
		return errors.New("app: missing required event dependency Moderation")
	}
	if w.Assistant == nil {
		return errors.New("app: missing required event dependency Assistant")
	}
	if w.Notification == nil {
		return errors.New("app: missing required event dependency Notification")
	}
	if w.Media == nil {
		return errors.New("app: missing required event dependency Media")
	}
	if w.Buyer == nil {
		return errors.New("app: missing required event dependency Buyer")
	}
	if w.Seller == nil {
		return errors.New("app: missing required event dependency Seller")
	}
	if w.Offboarding == nil {
		return errors.New("app: missing required event dependency Offboarding")
	}
	if w.Payment == nil {
		return errors.New("app: missing required event dependency Payment")
	}
	if w.Catalog == nil {
		return errors.New("app: missing required event dependency Catalog")
	}
	if w.Ordering == nil {
		return errors.New("app: missing required event dependency Ordering")
	}
	if w.ContentMatch == nil {
		return errors.New("app: missing required event dependency ContentMatch")
	}
	return nil
}

func subscribeAppEvents(w appEventWiring) error {
	if err := validateAppEventWiring(w); err != nil {
		return err
	}
	events.Subscribe(w.Bus, w.Ordering.OnPaymentChanged)
	events.Subscribe(w.Bus, w.Ordering.OnRefundWaiverVoided)
	events.Subscribe(w.Bus, w.Ordering.OnStoreSuspended)
	subscribeBuyerLifecycle(w.Bus, w.Buyer)
	subscribeCatalogFavorites(w.Bus, w.Catalog)
	subscribeCatalogStoreRetired(w.Bus, w.Catalog)
	subscribeCatalogMeasures(w.Bus, w.Catalog)
	subscribeCatalogAuthorityOrders(w.Bus, w.Catalog)
	subscribeCatalogShippingProfiles(w.Bus, w.Catalog)
	subscribeSellerPayout(w.Bus, w.Seller)
	subscribePaymentStoreState(w.Bus, w.Payment)
	subscribeOffboarding(w.Bus, w.Offboarding)
	subscribeSellerViews(w.Bus, w.Seller)
	subscribeSellerBuyerErasure(w.Bus, w.Seller)
	subscribeModuleEvents(w.moduleEventWiring)
	subscribeContentMatchMeasures(w.Bus, w.DB, w.ContentMatch)
	return nil
}

func subscribeModuleEvents(w moduleEventWiring) {
	subscribeCartEvents(w.Bus, w.Cart)
	subscribeCouponEvents(w.Bus, w.Coupon)
	subscribeOrderingBuyerLifecycle(w.Bus, w.Ordering)
	subscribeReview(w.Bus, w.Review)
	subscribeIM(w.Bus, w.IM)
	subscribeCRM(w.Bus, w.CRM)
	subscribeSocial(w.Bus, w.Social)
	subscribeProcurement(w.Bus, w.DB, w.Jobs, w.Runs, w.Media, w.Logger)
	subscribeAssistant(w.Bus, w.Assistant)
	subscribeImageAI(w.Bus, w.ImageAI)
	subscribeDelegation(w.Bus, w.Delegation)
	subscribeModeration(w.Bus, w.Moderation)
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
