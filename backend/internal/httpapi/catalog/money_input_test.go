package catalog

import (
	"errors"
	"slices"
	"testing"
	"uuid"

	moneypb "google.golang.org/genproto/googleapis/type/money"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func fieldsOf(t *testing.T, err error) []string {
	t.Helper()
	var e *apperr.Error
	if !errors.As(err, &e) || e.Kind() != apperr.KindInvalidInput {
		t.Fatalf("error = %v，預期 invalid input", err)
	}
	var out []string
	for _, v := range e.FieldViolations() {
		out = append(out, v.Field)
	}
	return out
}

func inputWithSku(sku *pb.SkuInput) *pb.ProductInput {
	return &pb.ProductInput{Title: "山藥", CategoryId: uuid.UUID{2}.String(), Skus: []*pb.SkuInput{sku}}
}

func TestToInputCarriesMoneyAsMinorUnitsAndCurrency(t *testing.T) {
	t.Parallel()
	in, err := toInput(inputWithSku(&pb.SkuInput{Price: twd(100), CompareAtPrice: twd(150)}))
	if err != nil {
		t.Fatal(err)
	}
	s := in.Skus[0]
	if s.Price != 100 || s.Currency != "TWD" || s.CompareAtPrice == nil || *s.CompareAtPrice != 150 {
		t.Fatalf("sku = %+v", s)
	}
}

func TestToInputRejectsBadMoneyWithTheFieldPath(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		sku   *pb.SkuInput
		field string
	}{
		{"missing price", &pb.SkuInput{}, "product.skus[0].price"},
		{"currency outside the table", &pb.SkuInput{Price: &moneypb.Money{CurrencyCode: "USD", Units: 5}}, "product.skus[0].price"},
		{"empty currency", &pb.SkuInput{Price: &moneypb.Money{Units: 5}}, "product.skus[0].price"},
		{"nanos beyond the currency decimals", &pb.SkuInput{Price: &moneypb.Money{CurrencyCode: "TWD", Units: 5, Nanos: 500_000_000}}, "product.skus[0].price"},
		{"signs differ", &pb.SkuInput{Price: &moneypb.Money{CurrencyCode: "TWD", Units: 5, Nanos: -1}}, "product.skus[0].price"},
		{"bad compare at", &pb.SkuInput{Price: twd(5), CompareAtPrice: &moneypb.Money{CurrencyCode: "TWD", Units: 9, Nanos: 1}}, "product.skus[0].compare_at_price"},
		{"compare at currency differs", &pb.SkuInput{Price: twd(5), CompareAtPrice: &moneypb.Money{CurrencyCode: "USD", Units: 9}}, "product.skus[0].compare_at_price"},
	}
	for _, c := range cases {
		_, err := toInput(inputWithSku(c.sku))
		if err == nil {
			t.Errorf("%s: 沒有被拒絕", c.name)
			continue
		}
		if got := fieldsOf(t, err); !slices.Equal(got, []string{c.field}) {
			t.Errorf("%s: fields = %v，預期 [%s]", c.name, got, c.field)
		}
	}
}

func TestFilterRejectsMismatchedOrUnknownPriceCurrency(t *testing.T) {
	t.Parallel()
	f, _, err := filterAt("filter", &pb.ProductFilter{PriceMin: twd(10), PriceMax: twd(20)})
	if err != nil || f.PriceCurrency != "TWD" || *f.PriceMin != 10 || *f.PriceMax != 20 {
		t.Fatalf("filter = %+v, %v", f, err)
	}
	if f, _, err = filterAt("filter", &pb.ProductFilter{}); err != nil || f.PriceCurrency != "" || f.PriceMin != nil {
		t.Fatalf("empty filter = %+v, %v", f, err)
	}
	if _, _, err = filterAt("filter", &pb.ProductFilter{PriceMin: twd(10), PriceMax: &moneypb.Money{CurrencyCode: "USD", Units: 20}}); err == nil {
		t.Fatal("兩端幣別不同要被拒絕")
	}
	if _, _, err = filterAt("filter", &pb.ProductFilter{PriceMin: &moneypb.Money{CurrencyCode: "USD", Units: 1}}); err == nil {
		t.Fatal("表外幣別要被拒絕")
	}
}
