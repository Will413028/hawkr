package shipprofile

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	sellertext "github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/shipzone"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type collector struct {
	violations []apperr.FieldViolation
	summary    uitext.Message
}

func (c *collector) add(field string, message uitext.Message) {
	c.violations = append(c.violations, apperr.UserViolation(field, message))
	if c.summary.String() == "" {
		c.summary = message
	}
}

func (c *collector) err() error {
	if len(c.violations) == 0 {
		return nil
	}
	return apperr.ForUser(apperr.KindInvalidInput, c.summary).WithViolations(c.violations...)
}

func validName(name string) bool {
	n := utf8.RuneCountInString(name)
	return n >= 1 && n <= model.MaxShippingNameRunes && name == strings.TrimSpace(name)
}

func validRegion(code string) bool {
	return len(code) == 2 && code[0] >= 'A' && code[0] <= 'Z' && code[1] >= 'A' && code[1] <= 'Z'
}

func validAmount(v int64) bool { return v >= 0 && v <= model.MaxShippingAmount }

func Validate(ctx context.Context, currency string, in model.ShippingProfileInput) error {
	l := uitext.LocaleFrom(ctx)
	c := &collector{}
	if !validName(in.Name) {
		c.add("Name", sellertext.ShippingFeeProfileNameInvalid(l))
	}
	if in.HandlingDays < model.MinHandlingDays || in.HandlingDays > model.MaxHandlingDays {
		c.add("HandlingDays", sellertext.ShippingFeeHandlingDaysRange(l))
	}
	if len(in.Zones) < 1 || len(in.Zones) > model.MaxZonesPerProfile {
		c.add("Zones", sellertext.ShippingFeeZonesRequired(l))
	}
	restOfWorld := 0
	for i, z := range in.Zones {
		validateZone(l, c, i, z, currency)
		if z.IsRestOfWorld {
			restOfWorld++
			if restOfWorld > 1 {
				c.add(fmt.Sprintf("Zones[%d].IsRestOfWorld", i), sellertext.ShippingFeeRestOfWorldInvalid(l))
			}
		}
	}
	for i := range in.Zones {
		for j := i + 1; j < len(in.Zones); j++ {
			if zonesOverlap(in.Zones[i], in.Zones[j]) {
				c.add(fmt.Sprintf("Zones[%d].Members", j), sellertext.ShippingFeeMembersOverlap(l))
			}
		}
		if membersSelfOverlap(in.Zones[i].Members) {
			c.add(fmt.Sprintf("Zones[%d].Members", i), sellertext.ShippingFeeMembersOverlap(l))
		}
	}
	return c.err()
}

func validateZone(l uitext.Locale, c *collector, i int, z shipzone.Zone, currency string) {
	at := func(field string) string { return fmt.Sprintf("Zones[%d].%s", i, field) }
	if !validName(z.Name) {
		c.add(at("Name"), sellertext.ShippingFeeZoneNameInvalid(l))
	}
	switch {
	case z.IsRestOfWorld && len(z.Members) > 0:
		c.add(at("Members"), sellertext.ShippingFeeRestOfWorldInvalid(l))
	case !z.IsRestOfWorld && (len(z.Members) < 1 || len(z.Members) > model.MaxMembersPerZone):
		c.add(at("Members"), sellertext.ShippingFeeZoneMembersRequired(l))
	}
	for j, m := range z.Members {
		if !validRegion(m.RegionCode) || (m.Locality != "" && m.AdministrativeArea == "") {
			c.add(fmt.Sprintf("Zones[%d].Members[%d]", i, j), sellertext.ShippingFeeMemberInvalid(l))
		}
	}
	if len(z.Rates) < 1 || len(z.Rates) > model.MaxRatesPerZone {
		c.add(at("Rates"), sellertext.ShippingFeeRatesRequired(l))
	}
	seen := map[int64]bool{}
	for j, r := range z.Rates {
		if seen[r.OptionID] {
			c.add(fmt.Sprintf("Zones[%d].Rates[%d].OptionID", i, j), sellertext.ShippingFeeRatesRequired(l))
		}
		seen[r.OptionID] = true
		validateRate(l, c, i, j, r, currency)
	}
}

func validateRate(l uitext.Locale, c *collector, i, j int, r shipzone.Rate, currency string) {
	at := func(field string) string { return fmt.Sprintf("Zones[%d].Rates[%d].%s", i, j, field) }
	if r.OptionID <= 0 {
		c.add(at("OptionID"), sellertext.ShippingFeeOptionUnknown(l))
	}
	if r.TransitDaysMin < model.MinTransitDays || r.TransitDaysMax > model.MaxTransitDays || r.TransitDaysMax < r.TransitDaysMin {
		c.add(at("TransitDays"), sellertext.ShippingFeeTransitDaysRange(l))
	}
	if r.Kind != shipzone.RateFlat && r.Kind != shipzone.RatePerItem {
		c.add(at("Kind"), sellertext.ShippingFeeRateKindInvalid(l))
	}
	if r.Currency != currency {
		c.add(at("Currency"), sellertext.ShippingFeeCurrencyMismatch(l))
	}
	if !validAmount(r.Amount) {
		c.add(at("Amount"), sellertext.ShippingFeeAmountRange(l))
	}
	if !validAmount(r.AdditionalItemAmount) {
		c.add(at("AdditionalItemAmount"), sellertext.ShippingFeeAmountRange(l))
	} else if r.Kind == shipzone.RateFlat && r.AdditionalItemAmount != 0 {
		c.add(at("AdditionalItemAmount"), sellertext.ShippingFeeAdditionalItemAmountInvalid(l))
	}
	if t := r.FreeShippingThreshold; t != nil {
		switch {
		case *t <= 0:
			c.add(at("FreeShippingThreshold"), sellertext.ShippingFeeThresholdNotPositive(l))
		case *t > model.MaxShippingAmount:
			c.add(at("FreeShippingThreshold"), sellertext.ShippingFeeAmountRange(l))
		case r.Amount == 0:
			c.add(at("FreeShippingThreshold"), sellertext.ShippingFeeThresholdRequiresPositiveFlatFee(l))
		}
	}
}

func zonesOverlap(a, b shipzone.Zone) bool {
	for _, x := range a.Members {
		for _, y := range b.Members {
			if shipzone.Overlap(x, y) {
				return true
			}
		}
	}
	return false
}

func membersSelfOverlap(ms []shipzone.Member) bool {
	for i := range ms {
		for j := i + 1; j < len(ms); j++ {
			if shipzone.Overlap(ms[i], ms[j]) {
				return true
			}
		}
	}
	return false
}
