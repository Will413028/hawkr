package model

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/gcis"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
)

func TestAddressColumnsRoundTrip(t *testing.T) {
	for name, lines := range map[string][]string{"no lines": nil, "one line": {"a"}, "two lines": {"a", "b"}} {
		in := &postaladdr.Address{RegionCode: "TW", PostalCode: "100", AdministrativeArea: "63000", Locality: "63000050", Lines: lines}
		if got := ColumnsOf(in).Address(); !SameAddress(got, in) {
			t.Errorf("%s: got %+v want %+v", name, got, in)
		}
	}
	if got := ColumnsOf(nil).Address(); got != nil {
		t.Errorf("nil round trip = %+v", got)
	}
}

func TestSameAddressComparesEveryField(t *testing.T) {
	base := func() *postaladdr.Address {
		return &postaladdr.Address{RegionCode: "TW", PostalCode: "100", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"a"}}
	}
	if !SameAddress(base(), base()) || !SameAddress(nil, nil) || SameAddress(base(), nil) || SameAddress(nil, base()) {
		t.Fatal("nil handling")
	}
	for name, edit := range map[string]func(*postaladdr.Address){
		"region":   func(a *postaladdr.Address) { a.RegionCode = "JP" },
		"postal":   func(a *postaladdr.Address) { a.PostalCode = "101" },
		"area":     func(a *postaladdr.Address) { a.AdministrativeArea = "63001" },
		"locality": func(a *postaladdr.Address) { a.Locality = "63000040" },
		"lines":    func(a *postaladdr.Address) { a.Lines = []string{"b"} },
		"count":    func(a *postaladdr.Address) { a.Lines = []string{"a", "b"} },
	} {
		other := base()
		edit(other)
		if SameAddress(base(), other) {
			t.Errorf("%s change not detected", name)
		}
	}
}

func TestNormalizeAddressAppliesTheSellerPolicy(t *testing.T) {
	if got, err := NormalizeAddress(nil, "address"); got != nil || err != nil {
		t.Fatalf("nil: %+v %v", got, err)
	}
	if got, err := NormalizeAddress(&postaladdr.Address{}, "address"); got != nil || err != nil {
		t.Fatalf("empty: %+v %v", got, err)
	}
	for name, a := range map[string]postaladdr.Address{
		"region only":       {RegionCode: "TW"},
		"region and postal": {RegionCode: "TW", PostalCode: "100"},
		"blank lines":       {RegionCode: "TW", Lines: []string{"", " \t"}},
	} {
		if got, err := NormalizeAddress(&a, "address"); got != nil || err != nil {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
	got, err := NormalizeAddress(&postaladdr.Address{RegionCode: "TW", PostalCode: "999", AdministrativeArea: "63000", Locality: "63000050"}, "address")
	if err != nil || got == nil || got.PostalCode != "100" || len(got.Lines) != 0 {
		t.Fatalf("town only: %+v %v", got, err)
	}
	for name, a := range map[string]postaladdr.Address{
		"other region":   {RegionCode: "JP", AdministrativeArea: "Tokyo", Locality: "Chiyoda", Lines: []string{"1-1"}},
		"lines only":     {Lines: []string{"路"}},
		"county differs": {RegionCode: "TW", AdministrativeArea: "65000", Locality: "63000050"},
	} {
		if _, err := NormalizeAddress(&a, "address"); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestNewRegistrationNormalizesTheSplitAddress(t *testing.T) {
	long := ""
	for range 300 {
		long += "字"
	}
	r := NewRegistration(gcis.Registration{Address: "臺北市中正區" + long})
	if r.Postal == nil || r.Postal.PostalCode != "100" || r.Postal.Locality != "63000050" || len(r.Postal.Lines) != 0 {
		t.Fatalf("too long detail keeps the town only: %+v", r.Postal)
	}
	r = NewRegistration(gcis.Registration{Address: "臺北市中正區"})
	if r.Postal == nil || r.Postal.PostalCode != "100" || len(r.Postal.Lines) != 0 {
		t.Fatalf("town only: %+v", r.Postal)
	}
}
