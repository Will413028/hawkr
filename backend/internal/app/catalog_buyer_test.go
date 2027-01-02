package app

import (
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestProductInfoMapsTheCatalogCard(t *testing.T) {
	card := catalog.ProductCard{ProductSummary: catalog.ProductSummary{ID: ids.New[ids.ProductID](uuid.NewV7), StoreID: idfixture.Store(9), Title: "蘋果", CoverKey: "public/apple", MinPrice: 10, MaxPrice: 30, Status: catalog.StatusActive, TotalStock: 4}, Visible: true}
	got := productInfo(card)
	if got.ID != card.ID || got.StoreID != idfixture.Store(9) || got.Name != "蘋果" || got.ImageKey != "public/apple" || got.MinPrice != 10 || got.MaxPrice != 30 || got.Availability != catalog.AvailabilityInStock || !got.Visible || got.Rating != nil {
		t.Fatalf("info=%+v", got)
	}
	card.ReviewCount, card.RatingAverage = 3, 4.5
	if got = productInfo(card); got.Rating == nil || *got.Rating != 4.5 {
		t.Fatalf("rating=%v", got.Rating)
	}
	for name, c := range map[string]struct {
		mutate func(*catalog.ProductCard)
		want   catalog.Availability
	}{
		"sold out":          {func(c *catalog.ProductCard) { c.TotalStock = 0 }, catalog.AvailabilityOutOfStock},
		"archived":          {func(c *catalog.ProductCard) { c.Status = catalog.StatusArchived }, catalog.AvailabilityDiscontinued},
		"archived sold out": {func(c *catalog.ProductCard) { c.Status, c.TotalStock = catalog.StatusArchived, 0 }, catalog.AvailabilityDiscontinued},
		"draft":             {func(c *catalog.ProductCard) { c.Status = catalog.StatusDraft }, catalog.AvailabilityDiscontinued},
	} {
		mutated := card
		c.mutate(&mutated)
		if got := productInfo(mutated).Availability; got != c.want {
			t.Fatalf("%s: availability=%s want %s", name, got, c.want)
		}
	}
}

func TestProductInfoCarriesTheVisibleFlag(t *testing.T) {
	card := catalog.ProductCard{ProductSummary: catalog.ProductSummary{ID: ids.New[ids.ProductID](uuid.NewV7), StoreID: idfixture.Store(9), Status: catalog.StatusActive, TotalStock: 4}}
	if productInfo(card).Visible {
		t.Fatal("a card the catalog marks not visible must stay not visible")
	}
	card.Visible = true
	if !productInfo(card).Visible {
		t.Fatal("a visible card must map to a visible info")
	}
}
