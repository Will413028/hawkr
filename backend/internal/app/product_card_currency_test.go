package app

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
)

func productCardIn(currency string) catalog.ProductCard {
	var card catalog.ProductCard
	card.Title, card.MinPrice, card.MaxPrice, card.Currency = "蘋果", 200, 300, currency
	return card
}

func TestBuyerProductInfoCarriesTheCatalogCurrencyWithThePrices(t *testing.T) {
	info := productInfo(productCardIn("USD"))
	if info.Currency != "USD" || info.MinPrice != 200 || info.MaxPrice != 300 {
		t.Fatalf("info=%+v", info)
	}
}

func TestSocialProductInfoCarriesTheCatalogCurrencyWithThePrices(t *testing.T) {
	info := socialProductInfo(productCardIn("USD"))
	if info.Currency != "USD" || info.MinPrice != 200 || info.MaxPrice != 300 {
		t.Fatalf("info=%+v", info)
	}
}
