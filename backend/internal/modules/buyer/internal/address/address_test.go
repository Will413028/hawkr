package address

import (
	"errors"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func TestRecipientName(t *testing.T) {
	for _, tt := range []struct {
		name string
		ok   bool
	}{{"王", true}, {"A", true}, {"  ", false}, {"", false}, {strings.Repeat("王", 100), true}, {strings.Repeat("王", 101), false}, {strings.Repeat("a", 100), true}, {strings.Repeat("a", 101), false}, {"John Smith", true}} {
		input := model.AddressInput{
			ReceiverName:  tt.name,
			ReceiverPhone: "+886912345678",
			Postal:        postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"測試路"}},
		}
		err := Validate(uitext.ZhTW, &input)
		if (err == nil) != tt.ok {
			t.Errorf("%q: %v", tt.name, err)
		}
		if err == nil && input.ReceiverPhone != "0912345678" {
			t.Fatal(input.ReceiverPhone)
		}
	}
}

func shipping(a postaladdr.Address) model.AddressInput {
	return model.AddressInput{ReceiverName: "王小明", ReceiverPhone: "0912345678", Postal: a}
}

func twAddress(administrativeArea, locality string, lines ...string) postaladdr.Address {
	return postaladdr.Address{RegionCode: "TW", AdministrativeArea: administrativeArea, Locality: locality, Lines: lines}
}

func TestLocalityValidation(t *testing.T) {
	for _, tt := range []struct {
		area, locality string
		ok             bool
	}{
		{"63000", "63000050", true},
		{"65000", "65000010", true},
		{"63000", "", false},
		{"", "63000050", false},
		{"63000", "invalid", false},
		{"63000", "00000000", false},
		{"63000", "1234567", false},
		{"63000", "123456789", false},
		{"65000", "63000050", false},
	} {
		input := shipping(twAddress(tt.area, tt.locality, "測試路 1 號"))
		err := Validate(uitext.ZhTW, &input)
		if (err == nil) != tt.ok {
			t.Errorf("area %q locality %q: got err %v, want ok %v", tt.area, tt.locality, err, tt.ok)
		}
	}
}

func TestAddressLinesBounds(t *testing.T) {
	for _, tt := range []struct {
		name  string
		lines []string
		ok    bool
	}{
		{"one short line", []string{"a"}, true},
		{"one char", []string{"中"}, true},
		{"two lines", []string{"松仁路 100 號", "12 樓"}, true},
		{"longest line", []string{strings.Repeat("字", 255)}, true},
		{"line too long", []string{strings.Repeat("字", 256)}, false},
		{"no lines", nil, false},
		{"blank line", []string{"   "}, false},
		{"three lines", []string{"a", "b", "c"}, false},
		{"blank second line", []string{"a", " "}, false},
	} {
		input := shipping(twAddress("63000", "63000050", tt.lines...))
		err := Validate(uitext.ZhTW, &input)
		if (err == nil) != tt.ok {
			t.Errorf("%s: got err %v, want ok %v", tt.name, err, tt.ok)
		}
	}
}

func TestValidateReplacesTheRequestedPostalCodeWithTheDerivedOne(t *testing.T) {
	a := twAddress("63000", "63000050", "測試路 1 號")
	a.PostalCode = "999"
	input := shipping(a)
	if err := Validate(uitext.ZhTW, &input); err != nil {
		t.Fatal(err)
	}
	if input.Postal.PostalCode == "999" || len(input.Postal.PostalCode) != 3 {
		t.Fatalf("postal code = %q", input.Postal.PostalCode)
	}
}

func TestValidateRejectsRegionsThatAreNotEnabled(t *testing.T) {
	for _, region := range []string{"", "JP", "tw", "XX"} {
		a := twAddress("63000", "63000050", "測試路 1 號")
		a.RegionCode = region
		input := shipping(a)
		if err := Validate(uitext.ZhTW, &input); err == nil {
			t.Errorf("region %q accepted", region)
		}
	}
}

func TestValidateReportsViolationsOnTheOwningField(t *testing.T) {
	input := shipping(twAddress("63000", "", "測試路 1 號"))
	err := Validate(uitext.ZhTW, &input)
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("err = %v", err)
	}
	fields := map[string]bool{}
	for _, v := range ae.FieldViolations() {
		fields[v.Field] = true
	}
	if !fields["address.postal_address.locality"] {
		t.Fatalf("violations = %v", fields)
	}
}
