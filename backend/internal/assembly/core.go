package assembly

import (
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/gcis"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/seal"
)

type CoreResources struct {
	DB           *db.DB
	Bus          *events.Bus
	Jobs         *jobs.Client
	Logger       *slog.Logger
	Now          func() time.Time
	IdentityNow  func() time.Time
	MediaStore   *media.ObjectStore
	MediaKeyring *media.Keyring
	Providers    identity.Providers
	KYCMAC       *seal.MAC
	Registry     *gcis.Client
	Payment      *payment.Provider
	Charge       *payment.ChargeProvider
}

type Core struct {
	DB           *db.DB
	Bus          *events.Bus
	Jobs         *jobs.Client
	Logger       *slog.Logger
	Now          func() time.Time
	Preservation *preservation.Module
	Media        *media.Module
	Audit        *adminaudit.Log
	Calendar     *bizcalendar.Store
	ContentMatch *contentmatch.Module
	Identity     *identity.Module
	Inbox        *inbox.Inbox
	Buyer        *buyer.Module
	Payment      *payment.Module
	Seller       *seller.Module
	Shipping     *shipping.Module
	Catalog      *catalog.Module
	RepostQueue  *moderation.RepostQueue
}

func NewPreservation(d *db.DB, now func() time.Time) *preservation.Module {
	return preservation.New(preservation.Deps{DB: d, Now: now})
}

func NewCore(r CoreResources) Core {
	d, bus, queue, log, now := r.DB, r.Bus, r.Jobs, r.Logger, r.Now
	c := Core{DB: d, Bus: bus, Jobs: queue, Logger: log, Now: now}
	c.Preservation = NewPreservation(d, now)
	c.Media = media.New(media.Deps{DB: d, Jobs: queue, Store: r.MediaStore, NewID: uuid.NewV7, Now: now, Logger: log, Keyring: r.MediaKeyring})
	c.Audit = adminaudit.New(d, now)
	c.Calendar = bizcalendar.New(d, c.Audit)
	c.ContentMatch = contentmatch.New(contentmatch.Deps{DB: d, Now: now, NewID: uuid.NewV7})
	c.Identity = identity.New(identity.Deps{NewID: uuid.NewV7, DB: d, Events: bus, Jobs: queue, Providers: r.Providers, Now: r.IdentityNow, Logger: log, Preservation: NewPreservation(d, r.IdentityNow)})
	c.Buyer = buyer.New(buyer.Deps{Preservation: c.Preservation, DB: d, Events: bus, Media: c.Media, Jobs: queue, NewID: uuid.NewV7, Now: now, Logger: log})
	c.Inbox = inbox.New(inbox.Deps{DB: d, Jobs: queue, Now: now, Logger: log})
	c.Payment = payment.New(payment.Deps{Preservation: c.Preservation, DB: d, Events: bus, Jobs: queue, Inbox: c.Inbox, Audit: c.Audit, Provider: r.Payment, Charge: r.Charge, Identity: c.Identity, Now: now, Logger: log})
	c.Seller = seller.New(seller.Deps{
		NewID:        uuid.NewV7,
		Preservation: c.Preservation,
		DB:           d, Events: bus, Jobs: queue, Identity: c.Identity, Media: c.Media, Buyer: c.Buyer, KYCMAC: r.KYCMAC,
		Payment: c.Payment, Registry: seller.NewRegistry(r.Registry), Now: now, Logger: log,
		Audit: c.Audit,
	})
	c.Shipping = shipping.New(shipping.Deps{DB: d, Events: bus, Stores: c.Seller, Now: now, NewID: uuid.NewV7})
	c.RepostQueue = moderation.NewRepostQueue(queue)
	c.Catalog = catalog.New(catalog.Deps{
		Preservation: c.Preservation,
		DB:           d, Events: bus, Jobs: queue, Media: c.Media, Buyer: c.Buyer, Seller: c.Seller, Shipping: c.Shipping, ContentMatch: c.ContentMatch, NewID: uuid.NewV7, Now: now, Logger: log,
	})
	return c
}
