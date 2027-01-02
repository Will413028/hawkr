//go:build integration

package sellerfixture

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"log/slog"
	"strings"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/seal"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func NewModule(d *db.DB, now func() time.Time) (*seller.Module, error) {
	return NewModuleWithEvents(d, events.NewBus(), now)
}

func NewModuleWithEvents(d *db.DB, bus *events.Bus, now func() time.Time) (*seller.Module, error) {
	return newModule(d, bus, now)
}

func newModule(d *db.DB, bus *events.Bus, now func() time.Time, configure ...func(*seller.Deps)) (*seller.Module, error) {
	return newModuleWithSetup(d, bus, now, nil, configure...)
}

func newModuleWithSetup(d *db.DB, bus *events.Bus, now func() time.Time, setup []func(*events.Bus, *seller.Module), configure ...func(*seller.Deps)) (*seller.Module, error) {
	if d == nil || now == nil {
		return nil, fmt.Errorf("sellerfixture: database and clock are required")
	}
	if bus == nil {
		bus = events.NewBus()
	}
	queue := jobs.NewDiscard()
	identityModule := NewIdentity(d, bus, queue, now, discardLogger())
	media, err := NewMedia(d, queue, NewMemoryStore(), now, discardLogger())
	if err != nil {
		return nil, err
	}
	registry, err := NewRegistry()
	if err != nil {
		return nil, err
	}
	mac, err := seal.ParseMAC("fixture:" + base64.StdEncoding.EncodeToString([]byte(strings.Repeat("s", 32))))
	if err != nil {
		return nil, err
	}
	deps := seller.Deps{
		NewID:        uuid.NewV7,
		Logger:       discardLogger(),
		Preservation: preservation.New(preservation.Deps{DB: d, Now: now}),
		DB:           d, Events: bus, Identity: identityModule, Jobs: queue, Media: media, Registry: registry,
		Buyer:  buyer.New(buyer.Deps{NewID: uuid.NewV7, Preservation: preservation.New(preservation.Deps{DB: d, Now: now}), DB: d, Events: bus, Media: media, Jobs: queue, Now: now, Logger: discardLogger()}),
		KYCMAC: mac, Payment: NewPayment(d, bus, queue, now, discardLogger()), Now: now,
	}
	for _, c := range configure {
		c(&deps)
	}
	module := seller.New(deps)
	for _, s := range setup {
		s(bus, module)
	}
	FillStoreSubscribers(bus)
	return module, nil
}

func stageLogo(ctx context.Context, d *db.DB, accountID ids.AccountID, now func() time.Time) (string, error) {
	assets, err := NewMedia(d, jobs.NewDiscard(), NewMemoryStore(), now, discardLogger())
	if err != nil {
		return "", err
	}
	var logo bytes.Buffer
	if err := png.Encode(&logo, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		return "", err
	}
	staged, err := assets.PutPublic(ctx, Uploader{AccountID: accountID}, &logo)
	if err != nil {
		return "", err
	}
	return staged.Token, nil
}

func FillStoreSubscribers(bus *events.Bus) {
	fillSubscriber[seller.StoreOpened](bus, seller.StoreOpenedShippingSubscriber)
	fillSubscriber[seller.StoreOpened](bus, seller.StoreOpenedMeasureSubscriber)
	fillSubscriber[seller.StoreClosed](bus, seller.StoreClosedMeasureSubscriber)
	fillSubscriber[seller.StoreRetired](bus, seller.StoreRetiredMeasureSubscriber)
}

func fillSubscriber[E any](bus *events.Bus, name string) {
	if !events.HasNamed[E](bus, name) {
		events.SubscribeNamed(bus, name, func(context.Context, E) error { return nil })
	}
}

func ExposableStore(ctx context.Context, d *db.DB, accountID ids.AccountID, now time.Time, setup ...func(*events.Bus, *seller.Module)) (ids.StoreID, error) {
	return ExposableStoreNamed(ctx, d, accountID, now, "測試店", setup...)
}

func NewAccount(ctx context.Context, d *db.DB, now time.Time) (ids.AccountID, error) {
	bus := events.NewBus()
	events.Subscribe(bus, enrollment(d, func() time.Time { return now }).OnAccountCreated)
	module := identity.New(identity.Deps{NewID: uuid.NewV7, Preservation: preservation.New(preservation.Deps{DB: d, Now: func() time.Time { return now }}), Jobs: jobs.NewDiscard(), DB: d, Events: bus, Now: func() time.Time { return now }, Logger: discardLogger()})
	subject := uuid.NewV7().String()
	login, err := module.Login(ctx, identity.LoginInput{
		Identity: identity.ProviderIdentity{Provider: identity.ProviderGoogle, Subject: subject, Name: subject},
		Client:   identity.ClientApp,
	})
	if err != nil {
		return ids.AccountID{}, err
	}
	return login.AccountID, nil
}

func ExposableStoreNamed(ctx context.Context, d *db.DB, accountID ids.AccountID, now time.Time, name string, setup ...func(*events.Bus, *seller.Module)) (ids.StoreID, error) {
	clock := func() time.Time { return now }
	module, err := newModuleWithSetup(d, events.NewBus(), clock, setup)
	if err != nil {
		return ids.StoreID{}, err
	}
	identityModule := identity.New(identity.Deps{NewID: uuid.NewV7, Preservation: preservation.New(preservation.Deps{DB: d, Now: clock}), Jobs: jobs.NewDiscard(), DB: d, Events: events.NewBus(), Now: clock, Logger: discardLogger()})
	_, ok, err := identityModule.ContactEmail(ctx, accountID)
	if err != nil {
		return ids.StoreID{}, err
	}
	if !ok {
		if _, err := identityModule.SetSelfEnteredEmail(ctx, accountID, fmt.Sprintf("sellerfixture-%s@example.test", accountID)); err != nil {
			return ids.StoreID{}, err
		}
	}
	created, err := module.Apply(ctx, seller.ApplyInput{
		AccountID: accountID, StoreName: name, ContactPhone: "0912345678", Address: &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000010", Lines: []string{"測試路一號"}},
		AcceptedAgreements: seller.CurrentApplyAcceptances(),
	})
	if err != nil {
		return ids.StoreID{}, err
	}
	logoToken, err := stageLogo(ctx, d, accountID, clock)
	if err != nil {
		return ids.StoreID{}, err
	}
	supportEmail := fmt.Sprintf("sellerfixture-support-%s@example.test", accountID)
	if _, err := module.UpdateProfile(ctx, seller.UpdateProfileInput{
		StoreID: created.StoreID, ExpectedVersion: created.Version, LogoToken: logoToken, UploaderID: accountID, SupportEmail: &supportEmail,
	}, nil); err != nil {
		return ids.StoreID{}, err
	}
	sellerType := seller.KYCIndividual
	productType := "蔬果"
	draft, err := module.SaveKYCDraft(ctx, seller.KYCDraftInput{AccountID: accountID, SellerType: &sellerType, ProductType: &productType})
	if err != nil {
		return ids.StoreID{}, err
	}
	submitted, err := module.SubmitKYC(ctx, seller.SubmitKYCInput{
		AcceptedAgreements: seller.CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: draft.Version,
	})
	if err != nil {
		return ids.StoreID{}, err
	}
	if _, err := module.ApproveKYC(ctx, seller.ApproveKYCInput{
		ApplicationID: submitted.ID, ExpectedVersion: submitted.Version, AdminID: idfixture.Admin(1),
	}); err != nil {
		return ids.StoreID{}, err
	}
	if err := d.InTx(ctx, func(txCtx context.Context) error {
		return module.OnPayoutAccountChanged(txCtx, payment.PayoutAccountChanged{
			OccurredAt: now, StoreID: created.StoreID, Provider: "fixture", TransfersActive: true,
		})
	}); err != nil {
		return ids.StoreID{}, err
	}
	exposed, err := module.ExposableStores(ctx, []ids.StoreID{created.StoreID})
	if err != nil {
		return ids.StoreID{}, err
	}
	if len(exposed) != 1 || exposed[0].StoreID != created.StoreID {
		return ids.StoreID{}, fmt.Errorf("sellerfixture: store %s was not exposable after seller operations", created.StoreID)
	}
	return created.StoreID, nil
}

func SetPayoutCapability(ctx context.Context, d *db.DB, storeID ids.StoreID, now time.Time, active bool) error {
	module, err := NewModule(d, func() time.Time { return now })
	if err != nil {
		return err
	}
	return d.InTx(ctx, func(txCtx context.Context) error {
		return module.OnPayoutAccountChanged(txCtx, payment.PayoutAccountChanged{
			OccurredAt: now, StoreID: storeID, Provider: "fixture", TransfersActive: active,
		})
	})
}

func BlockBuyer(ctx context.Context, d *db.DB, storeID ids.StoreID, buyerID ids.BuyerID, now time.Time) error {
	module, err := NewModule(d, func() time.Time { return now })
	if err != nil {
		return err
	}
	_, err = module.BlockBuyer(ctx, storeID, buyerID)
	return err
}
