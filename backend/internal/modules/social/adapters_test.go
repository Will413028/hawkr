package social

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type productLinksFunc func(context.Context, uuid.UUID, int64) error

func (f productLinksFunc) VerifyLinkable(ctx context.Context, productID uuid.UUID, storeID int64) error {
	return f(ctx, productID, storeID)
}

func TestSocialProductsTranslatesCatalogLinkErrors(t *testing.T) {
	other := errors.New("database unavailable")
	for name, c := range map[string]struct{ from, want error }{
		"linkable":    {nil, nil},
		"unavailable": {catalog.ErrLinkProductUnavailable, ErrProductNotAvailable},
		"not owned":   {catalog.ErrLinkProductNotOwned, ErrProductNotOwned},
		"other":       {other, other},
	} {
		productID := uuid.NewV7()
		a := catalogProducts{catalog: productLinksFunc(func(_ context.Context, gotProduct uuid.UUID, gotStore int64) error {
			if gotProduct != productID || gotStore != idfixture.Store(7) {
				t.Fatalf("%s: VerifyLinkable(%s, %d), want (%s, 7)", name, gotProduct, gotStore, productID)
			}
			return c.from
		})}
		if got := a.VerifyProduct(context.Background(), productID, idfixture.Store(7)); !errors.Is(got, c.want) || errors.Unwrap(got) != nil {
			t.Errorf("%s: VerifyProduct = %v, want %v", name, got, c.want)
		}
	}
}

func TestSellersSupplyTheStoreBlocksAndTheStores(t *testing.T) {
	sellers := &seller.Module{}
	p := portsOf(Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, Sellers: sellers, NewID: uuid.NewV7, Now: time.Now})
	if p.StoreBlocks != sellers || p.Stores != sellers {
		t.Fatalf("StoreBlocks=%v Stores=%v，要是 seller 模組", p.StoreBlocks, p.Stores)
	}
}
