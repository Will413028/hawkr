package catalog

import (
	"reflect"
	"slices"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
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

func TestPortsOfSetsOnlyThePortsOfTheGivenModules(t *testing.T) {
	t.Parallel()
	sellerPorts := []string{
		"AssessRepost", "HasActiveMeasure", "HasOpenMatchReview", "LockStoreNotRetired", "MeasureLinkedAccountIDs", "RecordMissingEvidence",
		"ShippingFeeConfigured", "ShippingProfileInStore", "StoreAccount", "StoreCurrency",
	}
	cases := map[string]struct {
		deps Deps
		want []string
	}{
		"none":         {Deps{}, nil},
		"Jobs":         {Deps{Jobs: &jobs.Client{}}, []string{"Jobs"}},
		"Media":        {Deps{Media: &media.Module{}}, []string{"Fingerprints", "Media"}},
		"ContentMatch": {Deps{ContentMatch: &contentmatch.Module{}}, []string{"ContentMatch", "MatchCandidates"}},
		"Buyer":        {Deps{Buyer: &buyer.Module{}}, []string{"Restock"}},
		"Seller":       {Deps{Seller: &seller.Module{}}, sellerPorts},
	}
	for name, c := range cases {
		want := append([]string{"StoreAccounts"}, c.want...)
		slices.Sort(want)
		if got := setPorts(portsOf(c.deps)); !slices.Equal(got, want) {
			t.Errorf("%s：有值的 port = %v，預期 %v", name, got, want)
		}
	}
}
