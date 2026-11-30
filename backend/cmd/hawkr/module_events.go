package main

import (
	"log/slog"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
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
