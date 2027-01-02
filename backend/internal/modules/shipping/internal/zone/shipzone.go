package zone

import (
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
)

type RateKind string

const (
	RateFlat    RateKind = "FLAT"
	RatePerItem RateKind = "PER_ITEM"
)

type Member struct {
	RegionCode         string
	AdministrativeArea string
	Locality           string
}

type Rate struct {
	OptionID              ids.ShippingOptionID
	Kind                  RateKind
	Currency              string
	Amount                int64
	AdditionalItemAmount  int64
	FreeShippingThreshold *int64
	TransitDaysMin        int32
	TransitDaysMax        int32
}

type Zone struct {
	ID            uuid.UUID
	Name          string
	IsRestOfWorld bool
	Members       []Member
	Rates         []Rate
}

type Profile struct {
	ID           ids.ShippingProfileID
	StoreID      ids.StoreID
	Name         string
	IsDefault    bool
	HandlingDays int32
	Version      int64
	Zones        []Zone
}

func (m Member) Matches(a postaladdr.Address) bool {
	if m.RegionCode != a.RegionCode {
		return false
	}
	if m.AdministrativeArea != "" && m.AdministrativeArea != a.AdministrativeArea {
		return false
	}
	if m.Locality != "" && m.Locality != a.Locality {
		return false
	}
	return true
}

func Overlap(a, b Member) bool {
	if a.RegionCode != b.RegionCode {
		return false
	}
	if a.AdministrativeArea != "" && b.AdministrativeArea != "" && a.AdministrativeArea != b.AdministrativeArea {
		return false
	}
	if a.Locality != "" && b.Locality != "" && a.Locality != b.Locality {
		return false
	}
	return true
}

func Resolve(p Profile, dest postaladdr.Address) (Zone, error) {
	var rest *Zone
	for i := range p.Zones {
		z := &p.Zones[i]
		if z.IsRestOfWorld {
			rest = z
			continue
		}
		for _, m := range z.Members {
			if m.Matches(dest) {
				return *z, nil
			}
		}
	}
	if rest != nil {
		return *rest, nil
	}
	return Zone{}, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "destination is not served by the shipping profile").WithReason(apperr.ReasonDestinationNotServed)
}
