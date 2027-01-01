package assembly

import (
	"log/slog"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/prospect"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/fcm"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
	"github.com/Will413028/hawkr/backend/internal/platform/resend"
	"github.com/Will413028/hawkr/backend/internal/platform/viewerkey"
)

type Resources struct {
	CoreResources
	Images              llm.ImageModel
	ImageMaxConcurrent  int
	Push                *fcm.Sender
	Mail                *resend.Sender
	PushImagePrefix     string
	SuppressionKeys     notification.SuppressionKeys
	ResendWebhookSecret string
}

type Modules struct {
	Core
	OrderReads            *ordering.Reader
	Coupon                *coupon.Module
	Cart                  *cart.Module
	Ordering              *ordering.Module
	Social                *social.Module
	Review                *review.Module
	IM                    *im.Module
	CRM                   *crm.Module
	Delegation            *delegation.Module
	Idempotency           *idempotency.Store
	ViewerKeys            *viewerkey.Store
	ImageAI               *imageai.Module
	Prospect              *prospect.Module
	Notification          *notification.Module
	Offboarding           *offboarding.Module
	Discovery             *discovery.Module
	AssistantRetention    *assistant.Retention
	ProcurementSubscriber *procurement.Module
}

func New(r Resources) *Modules {
	m := &Modules{Core: NewCore(r.CoreResources)}
	d, bus, queue, log, now := m.DB, m.Bus, m.Jobs, m.Logger, m.Now
	m.OrderReads = ordering.NewReader(d, now)
	m.Coupon = coupon.New(coupon.Deps{Preservation: m.Preservation, DB: d, Stores: m.Seller, Buyers: m.Buyer, Events: bus, Jobs: queue, NewID: uuid.NewV7, Now: now, Logger: log})
	m.Cart = cart.New(cart.Deps{Preservation: m.Preservation, DB: d, Catalog: m.Catalog, Stores: m.Seller, Shipping: m.Shipping, Buyers: m.Buyer, Jobs: queue, Now: now})
	m.Ordering = ordering.New(ordering.Deps{Preservation: m.Preservation, DB: d, Events: bus, Jobs: queue, Calendar: m.Calendar, Buyers: m.Buyer, Stores: m.Seller, Shipping: m.Shipping, Catalog: m.Catalog, Cart: m.Cart, Coupon: m.Coupon, Payments: m.Payment, Media: m.Media, NewID: uuid.NewV7, Now: now, Logger: log})
	m.Social = social.New(social.Deps{Preservation: m.Preservation, DB: d, Events: bus, Media: m.Media, ContentMatch: m.ContentMatch, Jobs: queue, Buyers: m.Buyer, Sellers: m.Seller, Catalog: m.Catalog, NewID: uuid.NewV7, Now: now, Logger: log})
	m.Review = review.New(review.Deps{Preservation: m.Preservation, DB: d, Events: bus, Media: m.Media, Jobs: queue, Buyers: m.Buyer, Stores: m.Seller, Orders: m.OrderReads, Catalog: m.Catalog, NewID: uuid.NewV7, Now: now, Logger: log})
	m.IM = im.New(im.Deps{Preservation: m.Preservation, DB: d, Events: bus, Jobs: queue, Media: m.Media, Buyers: m.Buyer, Stores: m.Seller, Orders: m.OrderReads, NewID: uuid.NewV7, Now: now, Logger: log})
	m.CRM = crm.New(crm.Deps{Preservation: m.Preservation, DB: d, Jobs: queue, Buyers: m.Buyer, Stores: m.Seller, NewID: uuid.NewV7, Now: now, Logger: log})
	m.Delegation = delegation.New(delegation.Deps{Preservation: m.Preservation, DB: d, Events: bus, Identity: m.Identity, Seller: seller.NewReader(d, now, log), Social: m.Social, Jobs: queue, NewID: uuid.NewV7, Now: now, Logger: log})
	m.Idempotency = idempotency.NewStore(idempotency.Deps{DB: d, Now: now})
	m.ViewerKeys = viewerkey.NewStore(viewerkey.Deps{DB: d, Now: now})
	m.ImageAI = imageai.New(imageai.Deps{DB: d, Now: now, Seller: m.Seller, Images: r.Images, Log: log, MaxConcurrent: r.ImageMaxConcurrent, Media: m.Media, NewID: uuid.NewV7})
	m.Prospect = prospect.New(prospect.Deps{DB: d, Stores: m.Seller, Media: m.Media, NewID: uuid.NewV7, Now: now})
	m.Notification = notification.New(notification.Deps{
		Preservation: m.Preservation,
		DB:           d, Identity: m.Identity, Buyer: m.Buyer, Seller: m.Seller, Coupons: m.Coupon, Cases: moderation.NewCaseReader(d), Jobs: queue, Now: now, NewID: uuid.NewV7, Logger: log,
		Push: r.Push, Mail: r.Mail, PushImagePrefix: r.PushImagePrefix, SuppressionKeys: r.SuppressionKeys, Inbox: m.Inbox, ResendWebhookSecret: r.ResendWebhookSecret,
	})
	m.Offboarding = offboarding.New(offboarding.Deps{DB: d, Buyer: m.Buyer, Seller: m.Seller, Identity: m.Identity, Ordering: m.Ordering, Events: bus, Jobs: queue, Now: now, NewID: uuid.NewV7, Logger: log})
	m.Discovery = discovery.New(discovery.Deps{DB: d, Orders: m.OrderReads, Products: m.Catalog, Reviews: m.Review, Stores: m.Seller, Audit: m.Audit, Now: now, Logger: log})
	m.AssistantRetention = assistant.NewRetention(assistant.RetentionDeps{Preservation: m.Preservation, DB: d, Jobs: queue, Now: now, Logger: log})
	m.ProcurementSubscriber = procurement.NewSubscriber(procurement.SubscriberDeps{Preservation: m.Preservation, DB: d, Now: now, Logger: log, Events: bus, Jobs: queue, Media: m.Media})
	return m
}

func (Resources) LogValue() slog.Value { return slog.StringValue("***") }
