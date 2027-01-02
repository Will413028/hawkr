package shipprofile

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Will413028/hawkr/backend/internal/modules/shipping/internal/model"
	shippingtext "github.com/Will413028/hawkr/backend/internal/modules/shipping/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping/internal/zone"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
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
		c.add("Name", shippingtext.ShippingFeeProfileNameInvalid(l))
	}
	if in.HandlingDays < model.MinHandlingDays || in.HandlingDays > model.MaxHandlingDays {
		c.add("HandlingDays", shippingtext.ShippingFeeHandlingDaysRange(l))
	}
	if len(in.Zones) < 1 || len(in.Zones) > model.MaxZonesPerProfile {
		c.add("Zones", shippingtext.ShippingFeeZonesRequired(l))
	}
	restOfWorld := 0
	for i, z := range in.Zones {
		validateZone(l, c, i, z, currency)
		if z.IsRestOfWorld {
			restOfWorld++
			if restOfWorld > 1 {
				c.add(fmt.Sprintf("Zones[%d].IsRestOfWorld", i), shippingtext.ShippingFeeRestOfWorldInvalid(l))
			}
		}
	}
	for i := range in.Zones {
		for j := i + 1; j < len(in.Zones); j++ {
			if zonesOverlap(in.Zones[i], in.Zones[j]) {
				c.add(fmt.Sprintf("Zones[%d].Members", j), shippingtext.ShippingFeeMembersOverlap(l))
			}
		}
		if membersSelfOverlap(in.Zones[i].Members) {
			c.add(fmt.Sprintf("Zones[%d].Members", i), shippingtext.ShippingFeeMembersOverlap(l))
		}
	}
	return c.err()
}

func validateZone(l uitext.Locale, c *collector, i int, z zone.Zone, currency string) {
	at := func(field string) string { return fmt.Sprintf("Zones[%d].%s", i, field) }
	if !validName(z.Name) {
		c.add(at("Name"), shippingtext.ShippingFeeZoneNameInvalid(l))
	}
	switch {
	case z.IsRestOfWorld && len(z.Members) > 0:
		c.add(at("Members"), shippingtext.ShippingFeeRestOfWorldInvalid(l))
	case !z.IsRestOfWorld && (len(z.Members) < 1 || len(z.Members) > model.MaxMembersPerZone):
		c.add(at("Members"), shippingtext.ShippingFeeZoneMembersRequired(l))
	}
	for j, m := range z.Members {
		if !validRegion(m.RegionCode) || (m.Locality != "" && m.AdministrativeArea == "") {
			c.add(fmt.Sprintf("Zones[%d].Members[%d]", i, j), shippingtext.ShippingFeeMemberInvalid(l))
		}
	}
	if len(z.Rates) < 1 || len(z.Rates) > model.MaxRatesPerZone {
		c.add(at("Rates"), shippingtext.ShippingFeeRatesRequired(l))
	}
	seen := map[ids.ShippingOptionID]bool{}
	for j, r := range z.Rates {
		if seen[r.OptionID] {
			c.add(fmt.Sprintf("Zones[%d].Rates[%d].OptionID", i, j), shippingtext.ShippingFeeRatesRequired(l))
		}
		seen[r.OptionID] = true
		validateRate(l, c, i, j, r, currency)
	}
}

func validateRate(l uitext.Locale, c *collector, i, j int, r zone.Rate, currency string) {
	at := func(field string) string { return fmt.Sprintf("Zones[%d].Rates[%d].%s", i, j, field) }
	if r.OptionID.IsZero() {
		c.add(at("OptionID"), shippingtext.ShippingFeeOptionUnknown(l))
	}
	if r.TransitDaysMin < model.MinTransitDays || r.TransitDaysMax > model.MaxTransitDays || r.TransitDaysMax < r.TransitDaysMin {
		c.add(at("TransitDays"), shippingtext.ShippingFeeTransitDaysRange(l))
	}
	if r.Kind != zone.RateFlat && r.Kind != zone.RatePerItem {
		c.add(at("Kind"), shippingtext.ShippingFeeRateKindInvalid(l))
	}
	if r.Currency != currency {
		c.add(at("Currency"), shippingtext.ShippingFeeCurrencyMismatch(l))
	}
	if !validAmount(r.Amount) {
		c.add(at("Amount"), shippingtext.ShippingFeeAmountRange(l))
	}
	if !validAmount(r.AdditionalItemAmount) {
		c.add(at("AdditionalItemAmount"), shippingtext.ShippingFeeAmountRange(l))
	} else if r.Kind == zone.RateFlat && r.AdditionalItemAmount != 0 {
		c.add(at("AdditionalItemAmount"), shippingtext.ShippingFeeAdditionalItemAmountInvalid(l))
	}
	if t := r.FreeShippingThreshold; t != nil {
		switch {
		case *t <= 0:
			c.add(at("FreeShippingThreshold"), shippingtext.ShippingFeeThresholdNotPositive(l))
		case *t > model.MaxShippingAmount:
			c.add(at("FreeShippingThreshold"), shippingtext.ShippingFeeAmountRange(l))
		case r.Amount == 0:
			c.add(at("FreeShippingThreshold"), shippingtext.ShippingFeeThresholdRequiresPositiveFlatFee(l))
		}
	}
}

func zonesOverlap(a, b zone.Zone) bool {
	for _, x := range a.Members {
		for _, y := range b.Members {
			if zone.Overlap(x, y) {
				return true
			}
		}
	}
	return false
}

func membersSelfOverlap(ms []zone.Member) bool {
	for i := range ms {
		for j := i + 1; j < len(ms); j++ {
			if zone.Overlap(ms[i], ms[j]) {
				return true
			}
		}
	}
	return false
}
