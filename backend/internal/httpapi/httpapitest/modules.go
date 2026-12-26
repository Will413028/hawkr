//go:build integration

package httpapitest

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/accountsuspension"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/content"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/reviewqueue"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/fcm"
	"github.com/Will413028/hawkr/backend/internal/platform/gcis"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/resend"
	"github.com/Will413028/hawkr/backend/internal/platform/seal"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

const (
	unreachableRegistry = "http://127.0.0.1:1"
	suppressionKey      = "hawkr-test-email-suppression-hmac-key"
	mediaOrigin         = "https://media.example.test"
)

type Options struct {
	Now         func() time.Time
	IdentityNow func() time.Time
	Logger      *slog.Logger
	Providers   identity.Providers
	Payments    *payment.Provider
	Charges     *payment.ChargeProvider
	Objects     *sellerfixture.MemoryStore
	RegistryURL string
	LLM         llm.Model
	Images      llm.ImageModel
	Push        *fcm.Sender
	Mail        *resend.Sender
	KYCMAC      *seal.MAC
}

type Modules struct {
	Queue        *jobs.Client
	Objects      *sellerfixture.MemoryStore
	Media        *media.Module
	Audit        *adminaudit.Log
	Calendar     *bizcalendar.Store
	ContentMatch *contentmatch.Module
	Inbox        *inbox.Inbox
	Idempotency  *idempotency.Store
	Identity     *identity.Module
	Buyer        *buyer.Module
	Payment      *payment.Module
	Seller       *seller.Module
	Catalog      *catalog.Module
	Coupon       *coupon.Module
	Cart         *cart.Module
	Ordering     *ordering.Module
	Social       *social.Module
	Review       *review.Module
	IM           *im.Module
	CRM          *crm.Module
	Content      *content.Module
	Delegation   *delegation.Module
	Suspension   *accountsuspension.Module
	Moderation   *moderation.Module
	ImageAI      *imageai.Module
	Notification *notification.Module
	Offboarding  *offboarding.Module
	Discovery    *discovery.Module
	Assistant    *assistant.Module
	Procurement  *procurement.Module
	ReviewQueue  *reviewqueue.Module
}

type skuGuard struct{ reads *catalog.Reader }

func (g skuGuard) LockForSubscription(ctx context.Context, productID, skuID uuid.UUID) (bool, error) {
	return g.reads.LockSKUForSubscription(ctx, productID, skuID)
}

type productStores struct{ reads *catalog.Reader }

func (p productStores) StoreIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]int64, error) {
	return p.reads.ProductStoreIDs(ctx, ids)
}

func Migrations() []testdb.Step {
	return []testdb.Step{testdb.Jobs(), testdb.Migrations(
		migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()},
		migrate.Module{Name: inbox.Schema, Dir: inbox.Migrations()},
		migrate.Module{Name: idempotency.Schema, Dir: idempotency.Migrations()},
		migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
		migrate.Module{Name: bizcalendar.Schema, Dir: bizcalendar.Migrations()},
		migrate.Module{Name: contentmatch.Schema, Dir: contentmatch.Migrations()},
		migrate.Module{Name: "content", Dir: content.Migrations()},
		migrate.Module{Name: "identity", Dir: identity.Migrations()},
		migrate.Module{Name: "media", Dir: media.Migrations()},
		migrate.Module{Name: "delegation", Dir: delegation.Migrations()},
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: "offboarding", Dir: offboarding.Migrations()},
		migrate.Module{Name: "seller", Dir: seller.Migrations()},
		migrate.Module{Name: "discovery", Dir: discovery.Migrations()},
		migrate.Module{Name: "social", Dir: social.Migrations()},
		migrate.Module{Name: "payment", Dir: payment.Migrations()},
		migrate.Module{Name: "moderation", Dir: moderation.Migrations()},
		migrate.Module{Name: "assistant", Dir: assistant.Migrations()},
		migrate.Module{Name: "procurement", Dir: procurement.Migrations()},
		migrate.Module{Name: "review", Dir: review.Migrations()},
		migrate.Module{Name: "im", Dir: im.Migrations()},
		migrate.Module{Name: "crm", Dir: crm.Migrations()},
		migrate.Module{Name: "coupon", Dir: coupon.Migrations()},
		migrate.Module{Name: "imageai", Dir: imageai.Migrations()},
		migrate.Module{Name: "notification", Dir: notification.Migrations()},
		migrate.Module{Name: "catalog", Dir: catalog.Migrations()},
		migrate.Module{Name: "cart", Dir: cart.Migrations()},
		migrate.Module{Name: "ordering", Dir: ordering.Migrations()},
	)}
}

func defaults(t testing.TB, o Options) Options {
	t.Helper()
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.IdentityNow == nil {
		o.IdentityNow = o.Now
	}
	if o.Logger == nil {
		o.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if o.Objects == nil {
		o.Objects = sellerfixture.NewMemoryStore()
	}
	if o.RegistryURL == "" {
		o.RegistryURL = unreachableRegistry
	}
	if o.LLM == (llm.Model{}) {
		o.LLM = llm.NewFakeModel(llm.NewFake())
	}
	if o.Images == (llm.ImageModel{}) {
		o.Images = llm.DisabledImage()
	}
	if o.Push == nil {
		o.Push = fcm.NewFakeSender(fcm.NewFake(o.Logger))
	}
	if o.Mail == nil {
		o.Mail = resend.NewFakeSender(resend.NewFake(o.Logger))
	}
	if o.KYCMAC == nil {
		o.KYCMAC = sealtest.MAC(t)
	}
	return o
}

func New(t testing.TB, d *db.DB, bus *events.Bus, options Options) *Modules {
	t.Helper()
	o := defaults(t, options)
	now, log := o.Now, o.Logger
	queue, err := jobs.NewInsertOnly(d)
	if err != nil {
		t.Fatal(err)
	}
	med, err := sellerfixture.NewMedia(d, queue, o.Objects, now, log)
	if err != nil {
		t.Fatal(err)
	}
	registry, err := gcis.New(gcis.Config{BaseURL: o.RegistryURL, Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	images, err := rpc.NewImages(mediaOrigin)
	if err != nil {
		t.Fatal(err)
	}
	m := &Modules{Queue: queue, Objects: o.Objects, Media: med}
	m.Audit = adminaudit.New(d, now)
	m.Calendar = bizcalendar.New(d, m.Audit)
	m.ContentMatch = contentmatch.New(d, now, uuid.NewV7)
	m.Idempotency = idempotency.NewStore(idempotency.Deps{DB: d, Now: now})
	m.Identity = identity.New(identity.Deps{DB: d, Events: bus, Jobs: queue, Providers: o.Providers, Now: o.IdentityNow, Logger: log})
	catalogReads := catalog.NewReader(d, now)
	m.Buyer = buyer.New(buyer.Deps{DB: d, Events: bus, Media: med, SKUs: skuGuard{catalogReads}, Jobs: queue, Now: now, Logger: log})
	m.Inbox = inbox.New(inbox.Deps{DB: d, Jobs: queue, Now: now, Logger: log})
	orderReads := ordering.NewReader(d, now)
	m.Payment = payment.New(payment.Deps{DB: d, Events: bus, Jobs: queue, Inbox: m.Inbox, Audit: m.Audit, Provider: o.Payments, Charge: o.Charges, Identity: m.Identity, Now: now, Logger: log})
	m.Seller = seller.New(seller.Deps{
		DB: d, Events: bus, Jobs: queue, Identity: m.Identity, Media: med, KYCMAC: o.KYCMAC,
		ProductStores: productStores{catalogReads}, Payment: m.Payment, Registry: seller.NewRegistry(registry), Now: now, Logger: log,
		Calendar: m.Calendar, ContentMatch: m.ContentMatch, Audit: m.Audit,
	})
	m.Catalog = catalog.New(catalog.Deps{DB: d, Events: bus, Jobs: queue, Media: med, Buyer: m.Buyer, Seller: m.Seller, ContentMatch: m.ContentMatch, NewID: uuid.NewV7, Now: now, Logger: log})
	m.Coupon = coupon.New(coupon.Deps{DB: d, Stores: m.Seller, Buyers: m.Buyer, Events: bus, Jobs: queue, NewID: uuid.NewV7, Now: now})
	m.Cart = cart.New(cart.Deps{DB: d, Catalog: m.Catalog, Stores: m.Seller, Buyers: m.Buyer, Jobs: queue, Now: now})
	m.Ordering = ordering.New(ordering.Deps{DB: d, Events: bus, Jobs: queue, Calendar: m.Calendar, Buyers: m.Buyer, Stores: m.Seller, Catalog: m.Catalog, Cart: m.Cart, Coupon: m.Coupon, Payments: m.Payment, Media: med, NewID: uuid.NewV7, Now: now, Logger: log})
	m.Social = social.New(social.Deps{DB: d, Events: bus, Media: med, ContentMatch: m.ContentMatch, Jobs: queue, Buyers: m.Buyer, Sellers: m.Seller, Catalog: m.Catalog, NewID: uuid.NewV7, Now: now, Logger: log})
	m.Review = review.New(review.Deps{DB: d, Events: bus, Media: med, Jobs: queue, Buyers: m.Buyer, Stores: m.Seller, Orders: orderReads, Catalog: m.Catalog, NewID: uuid.NewV7, Now: now, Logger: log})
	m.IM = im.New(im.Deps{DB: d, Events: bus, Jobs: queue, Media: med, Buyers: m.Buyer, Stores: m.Seller, Orders: orderReads, NewID: uuid.NewV7, Now: now, Logger: log})
	m.CRM = crm.New(crm.Deps{DB: d, Jobs: queue, Buyers: m.Buyer, Stores: m.Seller, NewID: uuid.NewV7, Now: now, Logger: log})
	m.Content = content.New(content.Deps{DB: d, Social: m.Social, Products: m.Catalog, Media: med, NewID: uuid.NewV7, Now: now, Logger: log})
	m.Delegation = delegation.New(delegation.Deps{DB: d, Events: bus, Identity: m.Identity, Seller: seller.NewReader(d, now), Social: m.Social, Jobs: queue, NewID: uuid.NewV7, Now: now, Logger: log})
	m.Suspension = accountsuspension.New(accountsuspension.Deps{DB: d, Events: bus, Identity: m.Identity, Seller: m.Seller, Logger: log})
	m.Moderation = moderation.New(moderation.Deps{DB: d, Jobs: queue, Events: bus, Social: m.Social, Review: m.Review, IM: m.IM, Seller: m.Seller, Buyer: m.Buyer, Suspension: m.Suspension, NewID: uuid.NewV7, Now: now, Logger: log})
	m.ImageAI = imageai.New(imageai.Deps{DB: d, Now: now, Seller: m.Seller, Images: o.Images, Log: log, MaxConcurrent: 1, Media: med, NewID: uuid.NewV7})
	m.Notification = notification.New(notification.Deps{
		DB: d, Identity: m.Identity, Buyer: m.Buyer, Seller: m.Seller, Coupons: m.Coupon, Cases: moderation.NewCaseReader(d), Jobs: queue, Now: now, NewID: uuid.NewV7, Logger: log,
		Push: o.Push, Mail: o.Mail, PushImagePrefix: images.Prefix(rpc.PushImagePreset), SuppressionKeys: notification.SuppressionKeys{Current: []byte(suppressionKey)}, Inbox: m.Inbox,
	})
	m.Offboarding = offboarding.New(offboarding.Deps{DB: d, Buyer: m.Buyer, Seller: m.Seller, Identity: m.Identity, Ordering: m.Ordering, Events: bus, Jobs: queue, Now: now, NewID: uuid.NewV7, Logger: log})
	m.Discovery = discovery.New(discovery.Deps{DB: d, Orders: orderReads, Products: m.Catalog, Reviews: m.Review, Stores: m.Seller, Audit: m.Audit, Now: now, Logger: log})
	m.Assistant = assistant.New(assistant.Deps{DB: d, LLM: o.LLM, Orders: m.Ordering, Sellers: m.Seller, Buyers: m.Buyer, Now: now})
	m.Procurement = procurement.New(procurement.Deps{DB: d, Now: now, Logger: log, Events: bus, Jobs: queue, Sellers: m.Seller, Orders: m.Ordering, Buyers: m.Buyer, Media: med})
	m.ReviewQueue = reviewqueue.New(reviewqueue.Deps{DB: d})
	return m
}
