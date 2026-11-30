package app

import (
	"log/slog"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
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
	Review       *review.Module
	IM           *im.Module
	CRM          *crm.Module
	Social       *social.Module
	ImageAI      *imageai.Module
	Delegation   *delegation.Module
	Moderation   *moderation.Retention
	Notification *notification.Module
}

type appEventWiring struct {
	moduleEventWiring
	Buyer         *buyer.Module
	Seller        *seller.Module
	Catalog       *catalog.Module
	CalendarRelay bool
}

func subscribeAppEvents(w appEventWiring) {
	if w.Bus == nil || w.DB == nil || w.Logger == nil || w.Jobs == nil ||
		w.Coupon == nil || w.Review == nil || w.IM == nil || w.CRM == nil || w.Social == nil ||
		w.ImageAI == nil || w.Delegation == nil || w.Moderation == nil || w.Notification == nil ||
		w.Buyer == nil || w.Seller == nil || w.Catalog == nil {
		panic("app: incomplete event wiring")
	}
	subscribeBuyerEvents(w.Bus, w.Jobs)
	subscribeSellerRelay(w.Bus, w.Jobs)
	subscribePaymentRelay(w.Bus, w.Jobs)
	subscribeBuyerLifecycle(w.Bus, w.Buyer)
	subscribeCatalogFavorites(w.Bus, w.Catalog)
	subscribeCatalogMeasures(w.Bus, w.Catalog)
	subscribeSellerPayout(w.Bus, w.Seller)
	subscribeSellerViews(w.Bus, w.Seller)
	if w.CalendarRelay {
		subscribeBizCalendarRelay(w.Bus, w.Jobs)
	}
	subscribeModuleEvents(w.moduleEventWiring)
}

func subscribeModuleEvents(w moduleEventWiring) {
	subscribeCouponEvents(w.Bus, w.Coupon)
	subscribeReview(w.Bus, w.Review, w.Jobs)
	subscribeIM(w.Bus, w.IM)
	subscribeCRM(w.Bus, w.CRM)
	subscribeSocial(w.Bus, w.Social)
	subscribeProcurement(w.Bus, w.DB, w.Logger)
	subscribeImageAI(w.Bus, w.ImageAI)
	subscribeDelegation(w.Bus, w.Delegation)
	subscribeModeration(w.Bus, w.Moderation)
	subscribeNotification(w.Bus, w.Notification)
}
