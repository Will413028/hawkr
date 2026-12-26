//go:build integration

package httpapitest

import (
	"encoding/base64"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/assembly"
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
	"github.com/Will413028/hawkr/backend/internal/modules/prospect"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/reviewqueue"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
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
	"github.com/Will413028/hawkr/backend/internal/platform/viewerkey"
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
	Shipping     *shipping.Module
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
	Prospect     *prospect.Module
	ReviewQueue  *reviewqueue.Module
}

func Migrations() []testdb.Step {
	return []testdb.Step{testdb.Jobs(), testdb.Migrations(
		migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()},
		migrate.Module{Name: inbox.Schema, Dir: inbox.Migrations()},
		migrate.Module{Name: idempotency.Schema, Dir: idempotency.Migrations()},
		migrate.Module{Name: viewerkey.Schema, Dir: viewerkey.Migrations()},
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
		migrate.Module{Name: "prospect", Dir: prospect.Migrations()},
		migrate.Module{Name: "shipping", Dir: shipping.Migrations()},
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
	queue, err := jobs.NewInsertOnly(d)
	if err != nil {
		t.Fatal(err)
	}
	keyring, err := media.ParseKeyring("k1:" + base64.StdEncoding.EncodeToString(make([]byte, 32)))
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
	shared := assembly.New(assembly.Resources{
		CoreResources: assembly.CoreResources{
			DB: d, Bus: bus, Jobs: queue, Logger: o.Logger, Now: o.Now, IdentityNow: o.IdentityNow,
			MediaStore: o.Objects.ObjectStore(), MediaKeyring: keyring, Providers: o.Providers, KYCMAC: o.KYCMAC,
			Registry: registry, Payment: o.Payments, Charge: o.Charges,
		},
		Images: o.Images, ImageMaxConcurrent: 1, Push: o.Push, Mail: o.Mail,
		PushImagePrefix: images.Prefix(rpc.PushImagePreset), SuppressionKeys: notification.SuppressionKeys{Current: []byte(suppressionKey)},
	})
	events.SubscribeNamed(bus, seller.StoreOpenedShippingSubscriber, shared.Shipping.OnStoreOpened)
	events.SubscribeNamed(bus, catalog.ContentSubscriber, shared.RepostQueue.OnProductContentChanged)
	events.SubscribeNamed(bus, social.ContentSubscriber, shared.RepostQueue.OnPostContentChanged)
	serve := assembly.NewServe(shared, assembly.ServeResources{AssistantModel: o.LLM})
	sanctions := serve.Moderation.Sanctions()
	events.SubscribeNamed(bus, moderation.StoreOpenedMeasureSubscriber, sanctions.OnStoreOpened)
	events.SubscribeNamed(bus, moderation.StoreClosedMeasureSubscriber, sanctions.OnStoreClosed)
	events.SubscribeNamed(bus, moderation.StoreRetiredMeasureSubscriber, sanctions.OnStoreRetired)
	return &Modules{
		Queue: queue, Objects: o.Objects, Media: shared.Media, Audit: shared.Audit, Calendar: shared.Calendar, ContentMatch: shared.ContentMatch,
		Inbox: shared.Inbox, Idempotency: shared.Idempotency, Identity: shared.Identity, Buyer: shared.Buyer, Payment: shared.Payment,
		Seller: shared.Seller, Shipping: shared.Shipping, Catalog: shared.Catalog, Coupon: shared.Coupon, Cart: shared.Cart, Ordering: shared.Ordering,
		Social: shared.Social, Review: shared.Review, IM: shared.IM, CRM: shared.CRM, Content: serve.Content, Delegation: shared.Delegation,
		Suspension: serve.Suspension, Moderation: serve.Moderation, ImageAI: shared.ImageAI, Notification: shared.Notification,
		Offboarding: shared.Offboarding, Discovery: shared.Discovery, Assistant: serve.Assistant, Procurement: serve.Procurement,
		ReviewQueue: serve.ReviewQueue, Prospect: shared.Prospect,
	}
}
