package shipping

import (
	"context"
	"embed"
	"io/fs"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping/internal/devseed"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping/internal/shipprofile"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping/internal/zone"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

//go:embed db/migrations/*.sql db/migrations/atlas.sum
var migrationFiles embed.FS

func Migrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "db/migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

type Deps struct {
	DB     *db.DB
	Events *events.Bus
	Stores *seller.Module
	Now    func() time.Time
	NewID  func() uuid.UUID
}

type ports struct {
	DB     *db.DB
	Events *events.Bus
	Stores shipprofile.Stores
	Now    func() time.Time
	NewID  func() uuid.UUID
}

type Module struct {
	d           ports
	shipProfile *shipprofile.Service
}

func New(d Deps) *Module {
	required.Deps("shipping.New", map[string]bool{"DB": d.DB == nil, "Events": d.Events == nil, "Stores": d.Stores == nil, "Now": d.Now == nil, "NewID": d.NewID == nil})
	return newModule(ports{DB: d.DB, Events: d.Events, Stores: d.Stores, Now: d.Now, NewID: d.NewID})
}

func newModule(p ports) *Module {
	return &Module{d: p, shipProfile: shipprofile.New(shipprofile.Deps{DB: p.DB, Events: p.Events, Stores: p.Stores, Now: p.Now, NewID: p.NewID})}
}

const ShippingProfileCatalogSubscriber = model.ShippingProfileCatalogSubscriber

type ShippingProfileDeleted = model.ShippingProfileDeleted

type ShippingProfile = model.ShippingProfile
type ShippingProfileInput = model.ShippingProfileInput
type ShippingQuoteLine = model.QuoteLine
type ShippingProfileQuote = model.ProfileQuote
type ShippingQuote = model.ShippingQuote
type ShippingOptionQuote = model.OptionQuote
type ShippingOption = model.ShippingOption
type ShippingOptionInput = model.ShippingOptionInput
type ShippingTemplate = zone.Template
type ShippingRateQuote = model.RateQuote
type Profile = zone.Profile
type Zone = zone.Zone
type Member = zone.Member
type Rate = zone.Rate
type RateKind = zone.RateKind

const (
	RateFlat    = zone.RateFlat
	RatePerItem = zone.RatePerItem

	TemplateTaiwanOffshoreIslands = zone.TemplateTaiwanOffshoreIslands
)

const (
	MinHandlingDays      = model.MinHandlingDays
	MaxHandlingDays      = model.MaxHandlingDays
	CombinedOptionHandle = model.CombinedOptionHandle
	MaxOptionsPerStore   = model.MaxOptionsPerStore
	MaxRatesPerZone      = model.MaxRatesPerZone
)

func QuoteShippingRate(locale uitext.Locale, rate Rate, quantity int32, subtotal int64) (ShippingRateQuote, error) {
	return model.QuoteRate(locale, rate, quantity, subtotal)
}

func ShippingTemplates() []ShippingTemplate { return zone.Templates() }

func (m *Module) OnStoreOpened(ctx context.Context, e seller.StoreOpened) error {
	return m.shipProfile.CreateDefaultOption(ctx, e.StoreID)
}

func (m *Module) SeedDevStores(ctx context.Context, storeIDs []ids.StoreID) error {
	return devseed.Seed(ctx, m.d.DB, storeIDs, m.d.Now().UTC())
}

func (m *Module) ShippingProfiles(ctx context.Context, storeID ids.StoreID) ([]ShippingProfile, error) {
	return m.shipProfile.List(ctx, storeID)
}

func (m *Module) ShippingProfile(ctx context.Context, storeID ids.StoreID, profileID ids.ShippingProfileID) (ShippingProfile, error) {
	return m.shipProfile.Get(ctx, storeID, profileID)
}

func (m *Module) ShippingOptions(ctx context.Context, storeID ids.StoreID) ([]ShippingOption, error) {
	return m.shipProfile.Options(ctx, storeID)
}

func (m *Module) CreateShippingOption(ctx context.Context, in ShippingOptionInput) (ShippingOption, error) {
	return m.shipProfile.CreateOption(ctx, in)
}

func (m *Module) UpdateShippingOption(ctx context.Context, in ShippingOptionInput) (ShippingOption, error) {
	return m.shipProfile.UpdateOption(ctx, in)
}

func (m *Module) DeleteShippingOption(ctx context.Context, storeID ids.StoreID, optionID ids.ShippingOptionID, expectedVersion int64) error {
	return m.shipProfile.DeleteOption(ctx, storeID, optionID, expectedVersion)
}

func (m *Module) ShippingFeeConfigured(ctx context.Context, storeID ids.StoreID) (bool, error) {
	return m.shipProfile.Configured(ctx, storeID)
}

func (m *Module) ShippingProfileInStore(ctx context.Context, storeID ids.StoreID, profileID ids.ShippingProfileID) (bool, error) {
	return m.shipProfile.InStore(ctx, storeID, profileID)
}

func (m *Module) CreateShippingProfile(ctx context.Context, in ShippingProfileInput) (ShippingProfile, error) {
	return m.shipProfile.Create(ctx, in)
}

func (m *Module) UpdateShippingProfile(ctx context.Context, in ShippingProfileInput) (ShippingProfile, error) {
	return m.shipProfile.Update(ctx, in)
}

func (m *Module) DeleteShippingProfile(ctx context.Context, storeID ids.StoreID, profileID ids.ShippingProfileID, expectedVersion int64) error {
	return m.shipProfile.Delete(ctx, storeID, profileID, expectedVersion)
}

func (m *Module) QuoteStoreShippingFee(ctx context.Context, storeID ids.StoreID, lines []ShippingQuoteLine, dest postaladdr.Address) (ShippingQuote, error) {
	return m.shipProfile.Quote(ctx, storeID, lines, dest)
}
