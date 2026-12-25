package app

import (
	"context"
	"errors"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"uuid"
)

type productLinksFunc func(context.Context, uuid.UUID, int64) error

func (f productLinksFunc) VerifyLinkable(ctx context.Context, productID uuid.UUID, storeID int64) error {
	return f(ctx, productID, storeID)
}

func TestSocialProductsTranslatesCatalogLinkErrors(t *testing.T) {
	other := errors.New("database unavailable")
	for name, c := range map[string]struct{ from, want error }{
		"linkable":    {nil, nil},
		"unavailable": {catalog.ErrLinkProductUnavailable, social.ErrProductNotAvailable},
		"not owned":   {catalog.ErrLinkProductNotOwned, social.ErrProductNotOwned},
		"other":       {other, other},
	} {
		productID := uuid.NewV7()
		a := socialProducts{catalog: productLinksFunc(func(_ context.Context, gotProduct uuid.UUID, gotStore int64) error {
			if gotProduct != productID || gotStore != 7 {
				t.Fatalf("%s: VerifyLinkable(%s, %d), want (%s, 7)", name, gotProduct, gotStore, productID)
			}
			return c.from
		})}
		if got := a.VerifyProduct(context.Background(), productID, 7); !errors.Is(got, c.want) || errors.Unwrap(got) != nil {
			t.Errorf("%s: VerifyProduct = %v, want %v", name, got, c.want)
		}
	}
}

type fakeSocialSellers struct{}

func (fakeSocialSellers) Store(context.Context, int64) (seller.Store, error) {
	return seller.Store{}, nil
}

func (fakeSocialSellers) StoreBlocksBuyer(context.Context, int64, int64) (bool, error) {
	return false, nil
}

func (fakeSocialSellers) MeasureLinkedAccountIDs(context.Context, db.DBTX, uuid.UUID, int64) ([]int64, error) {
	return nil, nil
}

func TestNewSocialWiresStoreBlocks(t *testing.T) {
	if newSocial(nil, events.NewBus(), nil, nil, fakeSocialSellers{}, nil, nil, socialProducts{}, delegation.NewScheduleAuthorizer(delegation.Deps{StoreAccounts: unitParties().Stores, Events: events.NewBus(), NewID: uuid.NewV7, Seller: fakeSocialSellers{}}), nil) == nil {
		t.Fatal("newSocial 要回傳模組")
	}
}

func (fakeSocialSellers) HasOpenMatchReview(context.Context, seller.ContentRef) (bool, error) {
	return false, nil
}

func (fakeSocialSellers) AssessRepostInTx(context.Context, seller.AssessRepostInput) (seller.AssessRepostResult, error) {
	return seller.AssessRepostResult{}, errors.New("此測試組裝不做重刊比對")
}

func unitParties() preservation.PartyAccounts {
	none := func(context.Context, []int64) (map[int64]int64, error) { return nil, nil }
	return preservation.PartyAccounts{Buyers: none, Stores: none}
}
