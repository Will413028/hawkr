package catalog

import (
	"log/slog"
	"reflect"
	"slices"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func setPorts(p ports) []string {
	var set []string
	v := reflect.ValueOf(p)
	for i := range v.NumField() {
		f := v.Field(i)
		if (f.Kind() == reflect.Interface || f.Kind() == reflect.Func) && !f.IsNil() {
			set = append(set, v.Type().Field(i).Name)
		}
	}
	slices.Sort(set)
	return set
}

func TestPortsOfSetsEveryPortOfACompleteAssembly(t *testing.T) {
	t.Parallel()
	want := []string{
		"BuyerAccounts", "BuyerNotClosed", "ContentMatch", "Fingerprints", "Jobs",
		"MeasureLinkedAccountIDs", "Media", "RequireStoreNotRetired", "ShippingFeeConfigured",
		"ShippingProfileInStore", "StoreAccount", "StoreAccounts", "StoreCurrency", "StoreIDsByAccount",
	}
	got := setPorts(portsOf(Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, Jobs: &jobs.Client{}, Media: &media.Module{}, ContentMatch: &contentmatch.Module{}, Buyer: &buyer.Module{}, Seller: &seller.Module{}, Shipping: &shipping.Module{}}))
	if !slices.Equal(got, want) {
		t.Errorf("有值的 port = %v，預期 %v", got, want)
	}
}
