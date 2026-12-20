package identity

import (
	"slices"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/money"
)

func TestAdminSessionCarriesThePlatformAcceptedCurrencies(t *testing.T) {
	res := adminSession(identity.Admin{ID: 7, Email: "ops@example.test"})
	if res.GetAdmin().GetId() != "7" || res.GetAdmin().GetEmail() != "ops@example.test" {
		t.Fatalf("admin = %v", res.GetAdmin())
	}
	got, want := res.GetAvailableCurrencyCodes(), money.Codes()
	if len(got) == 0 || !slices.Equal(got, want) {
		t.Fatalf("available_currency_codes = %v，預期平台幣別表 %v", got, want)
	}
}
