package slots

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/twaddr"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
)

const (
	Item            model.SlotKey = "ITEM"
	ItemResolution  model.SlotKey = "ITEM_RESOLUTION"
	Quantity        model.SlotKey = "QUANTITY"
	Unit            model.SlotKey = "UNIT"
	Spec            model.SlotKey = "SPEC"
	BudgetPerUnit   model.SlotKey = "BUDGET_PER_UNIT"
	DeliveryAddress model.SlotKey = "DELIVERY_ADDRESS"
	DeliveryDate    model.SlotKey = "DELIVERY_DATE"

	ItemDisambiguation model.SlotKey = "ITEM_DISAMBIGUATION"
)

const (
	MaxTextLen = 200
	MaxSpecLen = 500

	MaxReferenceImages = 3

	MaxQuantity      = model.MaxQuantity
	MaxBudgetPerUnit = 10_000_000

	MaxLeadDays = 365

	DateLayout = "2006-01-02"
)

const DefaultUnit = "PIECE"

var AllowedUnits = []string{DefaultUnit, "SET", "BOX", "PACK", "PAIR", "KILOGRAM", "METER"}

var requiredSlots = []model.SlotKey{Item, DeliveryAddress, Quantity, Unit}

type ItemResolutionKind string

const (
	CategoryConfirmed ItemResolutionKind = "CATEGORY_CONFIRMED"

	BuyerDescribed ItemResolutionKind = "BUYER_DESCRIBED"
)

type Resolution struct {
	Kind ItemResolutionKind

	CategoryID ids.CategoryID
	Label      string
}

type Destination struct {
	RegionCode, AdministrativeArea, Locality string
}

func (d Destination) Display() string {
	county, countyOK := twaddr.CountyByCode(d.AdministrativeArea)
	town, townOK := twaddr.TownByCode(d.Locality)
	if d.RegionCode == postaladdr.SellerRegion && countyOK && townOK {
		return county.Name + town.Name
	}
	return d.AdministrativeArea + d.Locality
}

func MaxLen(key model.SlotKey) int {
	if key == Spec {
		return MaxSpecLen
	}
	return MaxTextLen
}

type Set struct {
	Item           *string
	Resolution     *Resolution
	Quantity       *int32
	Unit           *string
	Spec           *string
	Images         []ids.ReferenceImageID
	BudgetPerUnit  *int64
	BudgetCurrency *string
	Destination    *Destination
	DeliveryDate   *time.Time
	UnitMentioned  bool
}

func (s Set) ItemChanged(next Set) bool { return s.Item != nil && !equalPtr(s.Item, next.Item) }

type Patch struct {
	Item               *string
	Resolution         *Resolution
	Quantity           *int64
	FractionalQuantity bool
	Unit               *string
	Spec               *string
	Images             *[]ids.ReferenceImageID
	BudgetPerUnit      *int64
	Destination        *Destination
	DeliveryDate       *string
}

type Reason string

const (
	ReasonEmpty                 Reason = "EMPTY"
	ReasonTruncated             Reason = "TRUNCATED"
	ReasonQuantityRange         Reason = "QUANTITY_RANGE"
	ReasonQuantityNotInteger    Reason = "QUANTITY_NOT_INTEGER"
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

	itemRejected := false
	if p.Item != nil {
		if v, ok := boundedText(*p.Item, MaxTextLen, reject, Item); ok {
			out.Item = &v
		} else {
			itemRejected = true
		}
	}
	if s.ItemChanged(out) {
		out.Spec, out.Images = nil, nil
	}
	if p.Spec != nil {
		if v, ok := boundedText(*p.Spec, MaxSpecLen, reject, Spec); ok {
			out.Spec = &v
		}
	}

	if p.Images != nil {
		out.Images = nil
		if len(*p.Images) > 0 {
			out.Images = append(out.Images, *p.Images...)
		}
	}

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

	if p.FractionalQuantity {
		reject(Quantity, ReasonQuantityNotInteger)
	} else if p.Quantity != nil {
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
			out.Unit = nil
		} else {
			out.Unit = &v
		}
	} else if !s.UnitMentioned && s.Quantity == nil && s.Unit == nil && out.Quantity != nil {
		v := DefaultUnit
		out.Unit = &v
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
	return out, rejected
}

func boundedText(raw string, maxLen int, reject func(model.SlotKey, Reason), key model.SlotKey) (string, bool) {
	v := trimtext.Trim(raw)
	if v == "" {
		reject(key, ReasonEmpty)
		return "", false
	}
	if utf8.RuneCountInString(v) > maxLen {
		v = trimtext.Trim(string([]rune(v)[:maxLen]))
		reject(key, ReasonTruncated)
	}
	return v, true
}

func validResolution(r Resolution, reject func(model.SlotKey, Reason)) (Resolution, bool) {
	if r.Kind != CategoryConfirmed && r.Kind != BuyerDescribed || (r.Kind == CategoryConfirmed) != (!r.CategoryID.IsZero()) {
		reject(ItemResolution, ReasonResolutionUnknownKind)
		return Resolution{}, false
	}
	label, ok := boundedText(r.Label, MaxTextLen, func(k model.SlotKey, why Reason) {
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

func (s Set) MissingRequired() []model.SlotKey {
	filled := map[model.SlotKey]bool{
		Item:            s.Item != nil,
		DeliveryAddress: s.Destination != nil,
		Quantity:        s.Quantity != nil,
		Unit:            s.Unit != nil || s.Quantity == nil,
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
