package planner

import (
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/slots"
)

type Prompt string

const (
	PromptItem          Prompt = "ITEM"
	PromptDeliveryCity  Prompt = "DELIVERY_CITY"
	PromptQuantity      Prompt = "QUANTITY"
	PromptUnit          Prompt = "UNIT"
	PromptPackaging     Prompt = "PACKAGING"
	PromptBudgetPerUnit Prompt = "BUDGET_PER_UNIT"
	PromptDeliveryDate  Prompt = "DELIVERY_DATE"

	PromptItemChoices  Prompt = "ITEM_CHOICES"
	PromptItemDescribe Prompt = "ITEM_DESCRIBE"

	PromptItemGroupChoices Prompt = "ITEM_GROUP_CHOICES"
)

type OptionKind string

const (
	OptionValue OptionKind = "VALUE"

	OptionUnit OptionKind = "UNIT"

	OptionOther    OptionKind = "OTHER"
	OptionDescribe OptionKind = "DESCRIBE"
)

const ItemOtherOptionID = "item-other"

type Option struct {
	ID    string
	Value string
	Kind  OptionKind
}

type Question struct {
	Slot          model.SlotKey
	Prompt        Prompt
	Options       []Option
	UnitOptions   []Option
	AllowFreeText bool
	CanSkip       bool
}

const MaxConsecutiveOptionalQuestions = 3

var optionalSlotOrder = []model.SlotKey{
	slots.Quantity, slots.DeliveryDate, slots.Packaging, slots.BudgetPerUnit,
}

var quoteRequiredOptional = map[model.SlotKey]bool{
	slots.Quantity:     true,
	slots.DeliveryDate: true,
}

var prompts = map[model.SlotKey]Prompt{
	slots.Item:          PromptItem,
	slots.DeliveryCity:  PromptDeliveryCity,
	slots.Quantity:      PromptQuantity,
	slots.Unit:          PromptUnit,
	slots.Packaging:     PromptPackaging,
	slots.BudgetPerUnit: PromptBudgetPerUnit,
	slots.DeliveryDate:  PromptDeliveryDate,
}

var (
	cityOptions = []Option{
		{ID: "city-taipei", Value: "臺北市", Kind: OptionValue},
		{ID: "city-newtaipei", Value: "新北市", Kind: OptionValue},
		{ID: "city-taoyuan", Value: "桃園市", Kind: OptionValue},
		{ID: "city-taichung", Value: "臺中市", Kind: OptionValue},
		{ID: "city-tainan", Value: "臺南市", Kind: OptionValue},
		{ID: "city-kaohsiung", Value: "高雄市", Kind: OptionValue},
	}
	unitOptions = []Option{
		{ID: "unit-kg", Value: "KG", Kind: OptionUnit},
		{ID: "unit-catty", Value: "CATTY", Kind: OptionUnit},
		{ID: "unit-gram", Value: "GRAM", Kind: OptionUnit},
	}
)

func PickNext(s slots.Set, missing []model.SlotKey, skipped map[model.SlotKey]bool, streak int) (q *Question, capExhausted bool) {
	if len(missing) > 0 {
		return BuildFor(missing[0], s), false
	}
	key, ok := nextEligibleOptional(s, skipped)
	if !ok {
		return nil, false
	}
	if streak >= MaxConsecutiveOptionalQuestions {
		return nil, true
	}
	return BuildFor(key, s), false
}

func nextEligibleOptional(s slots.Set, skipped map[model.SlotKey]bool) (model.SlotKey, bool) {
	for _, k := range optionalSlotOrder {
		if skipped[k] || filled(s, k) {
			continue
		}
		if k == slots.BudgetPerUnit && s.Unit == nil {
			continue
		}
		return k, true
	}
	return "", false
}

func NextOptionalStreak(ready bool, q *Question, capExhausted bool, prev int) int {
	switch {
	case !ready:
		return 0
	case q != nil && q.Slot == slots.ItemDisambiguation:
		return prev
	case q != nil && !slots.IsRequired(q.Slot):
		return prev + 1
	case q == nil && capExhausted:
		return prev
	}
	return 0
}

func BuildFor(key model.SlotKey, s slots.Set) *Question {
	if key == slots.Quantity || key == slots.Unit {
		return buildQuantity(s)
	}
	var opts []Option
	if key == slots.DeliveryCity {
		opts = cityOptions
	}
	return &Question{
		Slot: key, Prompt: prompts[key], Options: copyOptions(opts), AllowFreeText: true,
		CanSkip: !slots.IsRequired(key) && !quoteRequiredOptional[key],
	}
}

func buildQuantity(s slots.Set) *Question {
	needsAmount := s.Quantity == nil
	needsUnit := s.Unit == nil

	p := PromptQuantity
	if !needsAmount && needsUnit {
		p = PromptUnit
	}
	var unitOpts []Option
	if needsUnit {
		unitOpts = copyOptions(unitOptions)
	}
	return &Question{
		Slot: slots.Quantity, Prompt: p, Options: []Option{},
		UnitOptions: unitOpts, AllowFreeText: needsAmount || !needsUnit,
	}
}

func filled(s slots.Set, key model.SlotKey) bool {
	switch key {
	case slots.Quantity:
		return s.Quantity != nil && s.Unit != nil
	case slots.Unit:
		return s.Unit != nil
	case slots.Packaging:
		return s.Packaging != nil
	case slots.BudgetPerUnit:
		return s.BudgetPerUnit != nil
	case slots.DeliveryDate:
		return s.DeliveryDate != nil
	}
	return false
}

const MaxItemOptions = 5

type ItemCandidate struct {
	CategoryID uuid.UUID
	Label      string
	Path       string
}

func ItemOptionID(c ItemCandidate) string { return "category-" + c.CategoryID.String() }

func BuildItemDisambiguation(cands []ItemCandidate) *Question {
	cands = cands[:min(len(cands), MaxItemOptions)]
	opts := make([]Option, 0, len(cands)+1)
	for _, c := range cands {
		value := c.Path
		if value == "" {
			value = c.Label
		}
		opts = append(opts, Option{ID: ItemOptionID(c), Value: value, Kind: OptionValue})
	}
	if len(cands) == 0 {
		opts = append(opts, Option{ID: ItemOtherOptionID, Value: "OTHER", Kind: OptionDescribe})
		return &Question{Slot: slots.ItemDisambiguation, Prompt: PromptItemDescribe, Options: opts, AllowFreeText: true}
	}
	opts = append(opts, Option{ID: ItemOtherOptionID, Value: "OTHER", Kind: OptionOther})
	return &Question{Slot: slots.ItemDisambiguation, Prompt: PromptItemChoices, Options: opts, AllowFreeText: true}
}

func copyOptions(in []Option) []Option {
	out := make([]Option, len(in))
	copy(out, in)
	return out
}

func BuildGroupDisambiguation(groups []ItemCandidate) *Question {
	groups = groups[:min(len(groups), MaxItemOptions)]
	opts := make([]Option, 0, len(groups)+1)
	for _, g := range groups {
		opts = append(opts, Option{ID: ItemOptionID(g), Value: g.Label, Kind: OptionValue})
	}
	opts = append(opts, Option{ID: ItemOtherOptionID, Value: "OTHER", Kind: OptionOther})
	return &Question{Slot: slots.ItemDisambiguation, Prompt: PromptItemGroupChoices, Options: opts, AllowFreeText: true}
}

func BuildItemDescribe() *Question {
	return &Question{Slot: slots.ItemDisambiguation, Prompt: PromptItemDescribe, AllowFreeText: true}
}
