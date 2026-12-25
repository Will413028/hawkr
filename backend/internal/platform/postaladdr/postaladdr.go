package postaladdr

import (
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/twaddr"
)

const SellerRegion = "TW"

const (
	regionTW      = SellerRegion
	maxLines      = 2
	maxLineRunes  = 255
	maxPostalCode = 16
	maxAreaRunes  = 100
)

var enabledRegions = []string{regionTW}

var (
	ErrZeroPolicy = errors.New("postaladdr: zero Policy")
	ErrNoField    = errors.New("postaladdr: empty field name")
)

type Address struct {
	RegionCode         string
	PostalCode         string
	AdministrativeArea string
	Locality           string
	Lines              []string
}

func EnabledRegions() []string { return slices.Clone(enabledRegions) }

type Policy struct {
	valid    bool
	minLines int
	regions  []string
}

func ForShipping() Policy {
	return Policy{valid: true, minLines: 1, regions: EnabledRegions()}
}

func ForArea() Policy {
	return Policy{valid: true, minLines: 0, regions: EnabledRegions()}
}

func ForSeller() Policy {
	return Policy{valid: true, minLines: 0, regions: []string{SellerRegion}}
}

func Normalize(a Address, p Policy, field string) (Address, error) {
	if !p.valid {
		return Address{}, ErrZeroPolicy
	}
	if field == "" {
		return Address{}, ErrNoField
	}
	var v []apperr.FieldViolation

	out := Address{RegionCode: a.RegionCode}
	switch {
	case a.RegionCode == "":
		v = append(v, apperr.DeveloperViolation("region_code", "region_code is required"))
	case !slices.Contains(p.regions, a.RegionCode):
		v = append(v, apperr.DeveloperViolation("region_code", "region_code is not an enabled region"))
	default:
		out, v = normalizeRegion(a, v)
	}

	lines, lv := normalizeLines(a.Lines, p.minLines)
	v = append(v, lv...)
	out.Lines = lines

	if len(v) > 0 {
		for i := range v {
			v[i].Field = field + "." + v[i].Field
		}
		return Address{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "invalid postal address").WithViolations(v...)
	}
	return out, nil
}

func normalizeRegion(a Address, v []apperr.FieldViolation) (Address, []apperr.FieldViolation) {
	if a.RegionCode == regionTW {
		return normalizeTW(a, v)
	}
	return normalizeFreeText(a, v)
}

func normalizeTW(a Address, v []apperr.FieldViolation) (Address, []apperr.FieldViolation) {
	out := Address{RegionCode: a.RegionCode}
	county, countyOK := twaddr.CountyByCode(a.AdministrativeArea)
	if countyOK {
		out.AdministrativeArea = county.Code
	} else {
		v = append(v, apperr.DeveloperViolation("administrative_area", "administrative_area must be a twaddr county code"))
	}
	town, townOK := twaddr.TownByCode(a.Locality)
	switch {
	case !townOK:
		v = append(v, apperr.DeveloperViolation("locality", "locality must be a twaddr town code"))
	case countyOK && town.CountyCode != county.Code:
		v = append(v, apperr.DeveloperViolation("locality", "locality does not belong to administrative_area"))
	case countyOK:
		out.Locality = town.Code
		out.PostalCode = town.PostalCode
	}
	return out, v
}

func normalizeFreeText(a Address, v []apperr.FieldViolation) (Address, []apperr.FieldViolation) {
	out := Address{RegionCode: a.RegionCode}
	var ok bool
	var msg string
	if out.PostalCode, ok, msg = trimmedWithin(a.PostalCode, maxPostalCode); !ok {
		v = append(v, apperr.DeveloperViolation("postal_code", "postal_code "+msg))
	}
	if out.AdministrativeArea, ok, msg = trimmedWithin(a.AdministrativeArea, maxAreaRunes); !ok {
		v = append(v, apperr.DeveloperViolation("administrative_area", "administrative_area "+msg))
	}
	if out.Locality, ok, msg = trimmedWithin(a.Locality, maxAreaRunes); !ok {
		v = append(v, apperr.DeveloperViolation("locality", "locality "+msg))
	}
	return out, v
}

func trimmedWithin(s string, limit int) (string, bool, string) {
	t := strings.TrimSpace(s)
	if utf8.RuneCountInString(t) > limit {
		return "", false, "is too long"
	}
	return t, true, ""
}

func normalizeLines(lines []string, minLines int) ([]string, []apperr.FieldViolation) {
	var v []apperr.FieldViolation
	if len(lines) < minLines || len(lines) > maxLines {
		v = append(v, apperr.DeveloperViolation("address_lines", "address_lines has an invalid number of lines"))
		return nil, v
	}
	var out []string
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if n := utf8.RuneCountInString(t); n < 1 || n > maxLineRunes {
			v = append(v, apperr.DeveloperViolation(apperr.IndexedField("address_lines", i), "address line must be 1 to 255 characters"))
			continue
		}
		out = append(out, t)
	}
	return out, v
}
