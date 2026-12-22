package slots

import (
	"strconv"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
)

type Recorded struct {
	Key   model.SlotKey
	Value string
}

var order = []model.SlotKey{
	Item, ItemResolution, Quantity, Unit, Packaging,
	BudgetPerUnit, DeliveryAddress, DeliveryDate, ExactMatchRequired,
}

func RecordedThisTurn(patch Patch, current, next Set) []Recorded {
	out := []Recorded{}
	for _, k := range order {
		if v, ok := changed(k, patch, current, next); ok {
			out = append(out, Recorded{Key: k, Value: v})
		}
	}
	return out
}

func changed(key model.SlotKey, p Patch, cur, next Set) (string, bool) {
	switch key {
	case Item:
		if p.Item == nil || equalPtr(cur.Item, next.Item) {
			return "", false
		}
		return deref(next.Item), true
	case ItemResolution:
		if p.Resolution == nil || equalPtr(cur.Resolution, next.Resolution) || next.Resolution == nil {
			return "", false
		}
		return next.Resolution.DisplayValue(), true
	case Packaging:
		if p.Packaging == nil || equalPtr(cur.Packaging, next.Packaging) {
			return "", false
		}
		return deref(next.Packaging), true
	case DeliveryAddress:
		if p.Destination == nil || next.Destination == nil || equalPtr(cur.Destination, next.Destination) {
			return "", false
		}
		return next.Destination.Display(), true
	case DeliveryDate:
		if p.DeliveryDate == nil || equalPtr(cur.DeliveryDate, next.DeliveryDate) || next.DeliveryDate == nil {
			return "", false
		}
		return next.DeliveryDate.Format(DateLayout), true
	case Unit:
		if p.Unit == nil || equalPtr(cur.Unit, next.Unit) {
			return "", false
		}
		return deref(next.Unit), true
	case Quantity:
		if p.Quantity == nil || equalPtr(cur.Quantity, next.Quantity) || next.Quantity == nil {
			return "", false
		}
		return strconv.FormatInt(int64(*next.Quantity), 10), true
	case BudgetPerUnit:
		if p.BudgetPerUnit == nil || equalPtr(cur.BudgetPerUnit, next.BudgetPerUnit) || next.BudgetPerUnit == nil {
			return "", false
		}
		return strconv.FormatInt(*next.BudgetPerUnit, 10), true
	case ExactMatchRequired:
		if p.ExactMatchRequired == nil || equalPtr(cur.ExactMatchRequired, next.ExactMatchRequired) || next.ExactMatchRequired == nil {
			return "", false
		}
		return strconv.FormatBool(*next.ExactMatchRequired), true
	}
	return "", false
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
