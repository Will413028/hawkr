package slots

import (
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/twaddr"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
)

const (
	Item               model.SlotKey = "ITEM"
	ItemResolution     model.SlotKey = "ITEM_RESOLUTION"
	Quantity           model.SlotKey = "QUANTITY"
	Unit               model.SlotKey = "UNIT"
	Packaging          model.SlotKey = "PACKAGING"
	BudgetPerUnit      model.SlotKey = "BUDGET_PER_UNIT"
	DeliveryAddress    model.SlotKey = "DELIVERY_ADDRESS"
	DeliveryDate       model.SlotKey = "DELIVERY_DATE"
	ExactMatchRequired model.SlotKey = "EXACT_MATCH_REQUIRED"

	ItemDisambiguation model.SlotKey = "ITEM_DISAMBIGUATION"
)

const (
	MaxTextLen = 200

	MaxQuantity      = 1_000_000
	MaxBudgetPerUnit = 10_000_000

	MaxLeadDays = 365

	DateLayout = "2006-01-02"
)

var AllowedUnits = []string{"KG", "CATTY", "GRAM"}

var requiredSlots = []model.SlotKey{Item, DeliveryAddress, Unit}

type ItemResolutionKind string

const (
	CategoryConfirmed ItemResolutionKind = "CATEGORY_CONFIRMED"

	BuyerDescribed ItemResolutionKind = "BUYER_DESCRIBED"
)

type Resolution struct {
	Kind ItemResolutionKind

	CategoryID uuid.UUID
	Label      string
}

type Destination struct {
	RegionCode, AdministrativeArea, Locality string
	ShipToID                                 uuid.UUID
}

func (d Destination) Display() string {
	county, countyOK := twaddr.CountyByCode(d.AdministrativeArea)
	town, townOK := twaddr.TownByCode(d.Locality)
	if d.RegionCode == postaladdr.SellerRegion && countyOK && townOK {
		return county.Name + town.Name
	}
	return d.AdministrativeArea + d.Locality
}

type Set struct {
	Item               *string
	Resolution         *Resolution
	Quantity           *int32
	Unit               *string
	Packaging          *string
	BudgetPerUnit      *int64
	BudgetCurrency     *string
	Destination        *Destination
	DeliveryDate       *time.Time
	ExactMatchRequired *bool
}

type Patch struct {
	Item               *string
	Resolution         *Resolution
	Quantity           *int64
	Unit               *string
	Packaging          *string
	BudgetPerUnit      *int64
	Destination        *Destination
	DeliveryDate       *string
	ExactMatchRequired *bool
}

type Reason string

const (
	ReasonEmpty                 Reason = "EMPTY"
	ReasonTruncated             Reason = "TRUNCATED"
	ReasonQuantityRange         Reason = "QUANTITY_RANGE"
	ReasonBudgetRange           Reason = "BUDGET_RANGE"
	ReasonUnitNotAllowed        Reason = "UNIT_NOT_ALLOWED"
	ReasonDateFormat            Reason = "DATE_FORMAT"
	ReasonDateMissingYear       Reason = "DATE_MISSING_YEAR"
	ReasonDatePast              Reason = "DATE_PAST"
	ReasonDateTooFar            Reason = "DATE_TOO_FAR"
	ReasonResolutionNoItem      Reason = "RESOLUTION_NO_ITEM"
	ReasonResolutionNoLabel     Reason = "RESOLUTION_NO_LABEL"
	ReasonResolutionUnknownKind Reason = "RESOLUTION_UNKNOWN_KIND"
)

type Rejection struct {
	Key    model.SlotKey
	Reason Reason
}

func (s Set) Apply(p Patch, now time.Time) (Set, []Rejection) {
	out := s
	var rejected []Rejection
	reject := func(k model.SlotKey, r Reason) { rejected = append(rejected, Rejection{Key: k, Reason: r}) }

	applyText := func(key model.SlotKey, in *string, dst **string) {
		if in == nil {
			return
		}
		if v, ok := boundedText(*in, reject, key); ok {
			*dst = &v
		}
	}
	itemRejected := false
	if p.Item != nil {
		if v, ok := boundedText(*p.Item, reject, Item); ok {
			out.Item = &v
		} else {
			itemRejected = true
		}
	}
	applyText(Packaging, p.Packaging, &out.Packaging)

	if !equalPtr(s.Item, out.Item) {
		out.Resolution = nil
	}

	if p.Resolution != nil {
		if out.Item == nil || itemRejected {
			reject(ItemResolution, ReasonResolutionNoItem)
		} else if r, ok := validResolution(*p.Resolution, reject); ok {
			out.Resolution = &r
		}
	}

	if p.Quantity != nil {
		if *p.Quantity < 1 || *p.Quantity > MaxQuantity {
			reject(Quantity, ReasonQuantityRange)
		} else {
			v := int32(*p.Quantity)
			out.Quantity = &v
		}
	}

	if p.BudgetPerUnit != nil {
		if *p.BudgetPerUnit < 1 || *p.BudgetPerUnit > MaxBudgetPerUnit {
			reject(BudgetPerUnit, ReasonBudgetRange)
		} else {
			v := *p.BudgetPerUnit
			out.BudgetPerUnit = &v
			currency := model.BuyerCurrency()
			out.BudgetCurrency = &currency
		}
	}

	if p.Unit != nil {
		v := strings.ToUpper(trimtext.Trim(*p.Unit))
		if !contains(AllowedUnits, v) {
			reject(Unit, ReasonUnitNotAllowed)
		} else {
			out.Unit = &v
		}
	}

	if p.Destination != nil {
		v := *p.Destination
		out.Destination = &v
	}

	if p.DeliveryDate != nil {
		raw := trimtext.Trim(*p.DeliveryDate)
		if canonical, ok := normalizeDeliveryDate(raw); ok {
			raw = canonical
		}
		d, err := time.ParseInLocation(DateLayout, raw, time.UTC)
		today := twtime.Day(now)
		switch {
		case err != nil:
			reject(DeliveryDate, dateFormatReason(raw))
		case d.Before(today):
			reject(DeliveryDate, ReasonDatePast)
		case d.After(today.AddDate(0, 0, MaxLeadDays)):
			reject(DeliveryDate, ReasonDateTooFar)
		default:
			out.DeliveryDate = &d
		}
	}

	if p.ExactMatchRequired != nil {
		v := *p.ExactMatchRequired
		out.ExactMatchRequired = &v
	}
	return out, rejected
}

func boundedText(raw string, reject func(model.SlotKey, Reason), key model.SlotKey) (string, bool) {
	v := trimtext.Trim(raw)
	if v == "" {
		reject(key, ReasonEmpty)
		return "", false
	}
	if utf8.RuneCountInString(v) > MaxTextLen {
		v = trimtext.Trim(string([]rune(v)[:MaxTextLen]))
		reject(key, ReasonTruncated)
	}
	return v, true
}

func validResolution(r Resolution, reject func(model.SlotKey, Reason)) (Resolution, bool) {
	if r.Kind != CategoryConfirmed && r.Kind != BuyerDescribed || (r.Kind == CategoryConfirmed) != (r.CategoryID != uuid.Nil()) {
		reject(ItemResolution, ReasonResolutionUnknownKind)
		return Resolution{}, false
	}
	label, ok := boundedText(r.Label, func(k model.SlotKey, why Reason) {
		if why == ReasonEmpty {
			why = ReasonResolutionNoLabel
		}
		reject(k, why)
	}, ItemResolution)
	if !ok {
		return Resolution{}, false
	}
	return Resolution{Kind: r.Kind, CategoryID: r.CategoryID, Label: label}, true
}

func (s Set) ExactMatch() bool { return s.ExactMatchRequired == nil || *s.ExactMatchRequired }

func (s Set) MissingRequired() []model.SlotKey {
	filled := map[model.SlotKey]bool{
		Item:            s.Item != nil,
		DeliveryAddress: s.Destination != nil,
		Unit:            s.Unit != nil,
	}
	out := []model.SlotKey{}
	for _, k := range requiredSlots {
		if !filled[k] {
			out = append(out, k)
		}
	}
	return out
}

func (s Set) Ready() bool { return len(s.MissingRequired()) == 0 && s.Resolution != nil }

func IsRequired(key model.SlotKey) bool {
	for _, k := range requiredSlots {
		if k == key {
			return true
		}
	}
	return false
}

func (r Resolution) DisplayValue() string { return r.Label }

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func equalPtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
