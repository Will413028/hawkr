package postaladdr

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"golang.org/x/text/language"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func violationFields(t *testing.T, err error) []string {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindInvalidInput {
		t.Fatalf("want invalid input, got %v", err)
	}
	var fields []string
	for _, v := range ae.FieldViolations() {
		fields = append(fields, v.Field)
	}
	return fields
}

func twAddress() Address {
	return Address{RegionCode: "TW", PostalCode: "999", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"  重慶南路一段 122 號  "}}
}

func TestEnabledRegionsAreCountries(t *testing.T) {
	regions := EnabledRegions()
	if len(regions) == 0 {
		t.Fatal("no enabled regions")
	}
	for _, r := range regions {
		reg, err := language.ParseRegion(r)
		if err != nil || !reg.IsCountry() || reg.String() != r {
			t.Fatalf("%q is not an ISO country: %v", r, err)
		}
	}
	regions[0] = "XX"
	if EnabledRegions()[0] == "XX" {
		t.Fatal("EnabledRegions returned the backing slice")
	}
}

func TestPolicyRegions(t *testing.T) {
	for _, r := range ForShipping().regions {
		if !slices.Contains(EnabledRegions(), r) {
			t.Fatalf("shipping region %q not enabled", r)
		}
	}
	for _, r := range EnabledRegions() {
		if !slices.Contains(ForShipping().regions, r) {
			t.Fatalf("shipping policy misses %q", r)
		}
	}
	for _, r := range ForSeller().regions {
		if !slices.Contains(EnabledRegions(), r) {
			t.Fatalf("seller region %q not enabled", r)
		}
	}
	if !slices.Equal(ForSeller().regions, []string{"TW"}) {
		t.Fatalf("seller regions=%v", ForSeller().regions)
	}
}

func TestSellerRejectsNonTW(t *testing.T) {
	a := Address{RegionCode: "US", Lines: []string{"1 Main St"}}
	_, err := Normalize(a, ForSeller(), "address")
	if got := violationFields(t, err); !slices.Equal(got, []string{"address.region_code"}) {
		t.Fatalf("fields=%v", got)
	}
}

func TestRegionCodeRules(t *testing.T) {
	for _, rc := range []string{"", "tw", " TW", "TWN", "ZZ"} {
		a := twAddress()
		a.RegionCode = rc
		_, err := Normalize(a, ForShipping(), "address")
		if got := violationFields(t, err); !slices.Contains(got, "address.region_code") {
			t.Fatalf("%q fields=%v", rc, got)
		}
	}
}

func TestTWDerivesPostalCodeAndTrims(t *testing.T) {
	got, err := Normalize(twAddress(), ForShipping(), "address")
	if err != nil {
		t.Fatal(err)
	}
	want := Address{RegionCode: "TW", PostalCode: "100", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"重慶南路一段 122 號"}}
	if got.RegionCode != want.RegionCode || got.PostalCode != want.PostalCode || got.AdministrativeArea != want.AdministrativeArea || got.Locality != want.Locality || !slices.Equal(got.Lines, want.Lines) {
		t.Fatalf("got %+v", got)
	}
}

func TestTWPostalCodeRequestValueIsIgnored(t *testing.T) {
	for _, pc := range []string{"", "999", "abc"} {
		a := twAddress()
		a.PostalCode = pc
		got, err := Normalize(a, ForShipping(), "address")
		if err != nil || got.PostalCode != "100" {
			t.Fatalf("pc=%q got %+v err=%v", pc, got, err)
		}
	}
}

func TestTWCountyTownMismatchRejected(t *testing.T) {
	a := twAddress()
	a.AdministrativeArea = "65000"
	_, err := Normalize(a, ForShipping(), "address")
	if got := violationFields(t, err); !slices.Equal(got, []string{"address.locality"}) {
		t.Fatalf("fields=%v", got)
	}
}

func TestTWUnknownCodesRejected(t *testing.T) {
	a := twAddress()
	a.AdministrativeArea = "99999"
	a.Locality = "99999999"
	_, err := Normalize(a, ForShipping(), "address")
	if got := violationFields(t, err); !slices.Equal(got, []string{"address.administrative_area", "address.locality"}) {
		t.Fatalf("fields=%v", got)
	}
	a = twAddress()
	a.AdministrativeArea = ""
	a.Locality = ""
	_, err = Normalize(a, ForShipping(), "address")
	if got := violationFields(t, err); !slices.Equal(got, []string{"address.administrative_area", "address.locality"}) {
		t.Fatalf("fields=%v", got)
	}
}

func TestLineCounts(t *testing.T) {
	a := twAddress()
	a.Lines = nil
	if got, err := Normalize(a, ForSeller(), "address"); err != nil || len(got.Lines) != 0 || got.PostalCode != "100" {
		t.Fatalf("seller zero lines: %+v %v", got, err)
	}
	_, err := Normalize(a, ForShipping(), "address")
	if got := violationFields(t, err); !slices.Equal(got, []string{"address.address_lines"}) {
		t.Fatalf("fields=%v", got)
	}
	a.Lines = []string{"a", "b"}
	if got, err := Normalize(a, ForShipping(), "address"); err != nil || len(got.Lines) != 2 {
		t.Fatalf("two lines: %+v %v", got, err)
	}
	a.Lines = []string{"a", "b", "c"}
	for _, p := range []Policy{ForShipping(), ForSeller()} {
		_, err = Normalize(a, p, "address")
		if got := violationFields(t, err); !slices.Equal(got, []string{"address.address_lines"}) {
			t.Fatalf("fields=%v", got)
		}
	}
}

func TestLineLengths(t *testing.T) {
	a := twAddress()
	a.Lines = []string{strings.Repeat("字", 255), "   "}
	_, err := Normalize(a, ForShipping(), "address")
	if got := violationFields(t, err); !slices.Equal(got, []string{"address.address_lines[1]"}) {
		t.Fatalf("fields=%v", got)
	}
	a.Lines = []string{strings.Repeat("字", 256)}
	_, err = Normalize(a, ForShipping(), "address")
	if got := violationFields(t, err); !slices.Equal(got, []string{"address.address_lines[0]"}) {
		t.Fatalf("fields=%v", got)
	}
	a.Lines = []string{"  " + strings.Repeat("字", 255) + "  "}
	if _, err = Normalize(a, ForShipping(), "address"); err != nil {
		t.Fatalf("trimmed 255 runes should pass: %v", err)
	}
}

func TestAllViolationsReportedTogether(t *testing.T) {
	a := Address{RegionCode: "TW", AdministrativeArea: "x", Locality: "y", Lines: []string{"", "ok", "z"}}
	_, err := Normalize(a, ForShipping(), "address")
	want := []string{"address.administrative_area", "address.locality", "address.address_lines"}
	if got := violationFields(t, err); !slices.Equal(got, want) {
		t.Fatalf("fields=%v", got)
	}
}

func TestZeroPolicyIsProgrammingError(t *testing.T) {
	_, err := Normalize(twAddress(), Policy{}, "address")
	if !errors.Is(err, ErrZeroPolicy) {
		t.Fatalf("err=%v", err)
	}
	var ae *apperr.Error
	if errors.As(err, &ae) {
		t.Fatal("zero policy must not look like invalid input")
	}
}

func TestNonTWRules(t *testing.T) {
	p := Policy{valid: true, minLines: 1, regions: []string{"TW", "US"}}
	a := Address{RegionCode: "US", PostalCode: " 94105 ", AdministrativeArea: " CA ", Locality: " San Francisco ", Lines: []string{"1 Main St"}}
	got, err := Normalize(a, p, "address")
	if err != nil {
		t.Fatal(err)
	}
	if got.PostalCode != "94105" || got.AdministrativeArea != "CA" || got.Locality != "San Francisco" {
		t.Fatalf("got %+v", got)
	}
	empty := Address{RegionCode: "US", Lines: []string{"1 Main St"}}
	if _, err := Normalize(empty, p, "address"); err != nil {
		t.Fatalf("optional fields empty: %v", err)
	}
	long := Address{RegionCode: "US", PostalCode: strings.Repeat("1", 17), AdministrativeArea: strings.Repeat("字", 101), Locality: strings.Repeat("a", 101), Lines: []string{"x"}}
	_, err = Normalize(long, p, "address")
	if got := violationFields(t, err); !slices.Equal(got, []string{"address.postal_code", "address.administrative_area", "address.locality"}) {
		t.Fatalf("fields=%v", got)
	}
	edge := Address{RegionCode: "US", PostalCode: strings.Repeat("1", 16), AdministrativeArea: strings.Repeat("字", 100), Locality: strings.Repeat("a", 100), Lines: []string{"x"}}
	if _, err = Normalize(edge, p, "address"); err != nil {
		t.Fatalf("limits are inclusive: %v", err)
	}
}

func TestFieldPrefixComesFromCaller(t *testing.T) {
	a := twAddress()
	a.Locality = "x"
	a.Lines = []string{"ok", ""}
	_, err := Normalize(a, ForShipping(), "shipping_address")
	want := []string{"shipping_address.locality", "shipping_address.address_lines[1]"}
	if got := violationFields(t, err); !slices.Equal(got, want) {
		t.Fatalf("fields=%v", got)
	}
}

func TestEmptyFieldIsProgrammingError(t *testing.T) {
	_, err := Normalize(twAddress(), ForShipping(), "")
	if !errors.Is(err, ErrNoField) {
		t.Fatalf("err=%v", err)
	}
	var ae *apperr.Error
	if errors.As(err, &ae) {
		t.Fatal("empty field must not look like invalid input")
	}
}
