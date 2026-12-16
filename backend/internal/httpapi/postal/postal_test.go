package postal_test

import (
	"reflect"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/httpapi/postal"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
)

func TestRoundTripKeepsEveryField(t *testing.T) {
	in := postaladdr.Address{RegionCode: "TW", PostalCode: "100", AdministrativeArea: "63000", Locality: "63000010", Lines: []string{"a", "b"}}
	if got := postal.FromProto(postal.ToProto(in)); !reflect.DeepEqual(got, in) {
		t.Fatalf("round trip = %+v, want %+v", got, in)
	}
}

func TestFromNilIsZero(t *testing.T) {
	if got := postal.FromProto(nil); !reflect.DeepEqual(got, postaladdr.Address{}) {
		t.Fatalf("nil = %+v", got)
	}
}

func TestPathsMapEveryAddressFieldIncludingTheField(t *testing.T) {
	paths := postal.Paths("address", "store.address")
	want := map[string]string{
		"address":                     "store.address",
		"address.region_code":         "store.address.region_code",
		"address.postal_code":         "store.address.postal_code",
		"address.administrative_area": "store.address.administrative_area",
		"address.locality":            "store.address.locality",
		"address.address_lines[]":     "store.address.address_lines[]",
	}
	if !reflect.DeepEqual(map[string]string(paths), want) {
		t.Fatalf("paths = %v", paths)
	}
}
