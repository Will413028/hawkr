package reply

import (
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/planner"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/slots"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func SlotLabel(l uitext.Locale, key model.SlotKey) string {
	switch key {
	case slots.Item:
		return text.SlotItem(l).String()
	case slots.ItemResolution:
		return text.SlotItemResolution(l).String()
	case slots.Quantity:
		return text.SlotQuantity(l).String()
	case slots.Unit:
		return text.SlotUnit(l).String()
	case slots.Spec:
		return text.SlotSpec(l).String()
	case slots.BudgetPerUnit:
		return text.SlotBudgetPerUnit(l).String()
	case slots.DeliveryAddress:
		return text.SlotDeliveryAddress(l).String()
	case slots.DeliveryDate:
		return text.SlotDeliveryDate(l).String()
	}
	return string(key)
}

func RecordedValue(l uitext.Locale, r slots.Recorded) string {
	switch r.Key {
	case slots.Unit:
		return unitLabel(l, r.Value)
	}
	return r.Value
}

func unitLabel(l uitext.Locale, code string) string {
	if label, ok := uitext.For(l).CommonUnit(code); ok {
		return label.String()
	}
	return code
}

func allowedUnits(l uitext.Locale) string {
	labels := make([]string, 0, len(slots.AllowedUnits))
	for _, u := range slots.AllowedUnits {
		labels = append(labels, unitLabel(l, u))
	}
	return join(l, labels)
}

func RejectionReason(l uitext.Locale, r slots.Rejection) string {
	switch r.Reason {
	case slots.ReasonEmpty:
		return text.RejectEmpty(l).String()
	case slots.ReasonTruncated:
		return text.RejectTruncated(l, text.RejectTruncatedArgs{Max: slots.MaxLen(r.Key)}).String()
	case slots.ReasonQuantityRange:
		return text.RejectQuantityRange(l, text.RejectQuantityRangeArgs{Max: slots.MaxQuantity}).String()
	case slots.ReasonBudgetRange:
		return text.RejectBudgetRange(l, text.RejectBudgetRangeArgs{Max: slots.MaxBudgetPerUnit}).String()
	case slots.ReasonQuantityNotInteger:
		return text.RejectQuantityNotInteger(l).String()
	case slots.ReasonUnitNotAllowed:
		return text.RejectUnitNotAllowed(l, text.RejectUnitNotAllowedArgs{Allowed: allowedUnits(l)}).String()
	case slots.ReasonDateFormat:
		return text.RejectDateFormat(l).String()
	case slots.ReasonDateMissingYear:
		return text.RejectDateMissingYear(l).String()
	case slots.ReasonDatePast:
		return text.RejectDatePast(l).String()
	case slots.ReasonDateTooFar:
		return text.RejectDateTooFar(l, text.RejectDateTooFarArgs{Max: slots.MaxLeadDays}).String()
	case slots.ReasonResolutionNoItem:
		return text.RejectResolutionNoItem(l).String()
	case slots.ReasonResolutionNoLabel:
		return text.RejectResolutionNoLabel(l).String()
	case slots.ReasonResolutionUnknownKind:
		return text.RejectResolutionUnknownKind(l).String()
	}
	return string(r.Reason)
}

type RenderedOption struct {
	ID    string
	Label string
}

type RenderedQuestion struct {
	Slot          model.SlotKey
	Prompt        string
	Options       []RenderedOption
	UnitOptions   []RenderedOption
	AllowFreeText bool
	CanSkip       bool
}

func Question(l uitext.Locale, q *planner.Question) *RenderedQuestion {
	if q == nil {
		return nil
	}
	return &RenderedQuestion{
		Slot: q.Slot, Prompt: Prompt(l, q.Prompt),
		Options: options(l, q.Options), UnitOptions: options(l, q.UnitOptions),
		AllowFreeText: q.AllowFreeText, CanSkip: q.CanSkip,
	}
}

func Prompt(l uitext.Locale, p planner.Prompt) string {
	switch p {
	case planner.PromptItem:
		return text.PromptItem(l).String()
	case planner.PromptDeliveryAddress:
		return text.PromptDeliveryAddress(l).String()
	case planner.PromptQuantity:
		return text.PromptQuantity(l).String()
	case planner.PromptUnit:
		return text.PromptUnit(l).String()
	case planner.PromptSpec:
		return text.PromptSpec(l).String()
	case planner.PromptBudgetPerUnit:
		return text.PromptBudgetPerUnit(l).String()
	case planner.PromptDeliveryDate:
		return text.PromptDeliveryDate(l).String()
	case planner.PromptItemChoices:
		return text.PromptItemChoices(l).String()
	case planner.PromptItemDescribe:
		return text.PromptItemDescribe(l).String()
	case planner.PromptItemGroupChoices:
		return text.PromptItemGroupChoices(l).String()
	}
	return string(p)
}

func options(l uitext.Locale, in []planner.Option) []RenderedOption {
	out := make([]RenderedOption, 0, len(in))
	for _, o := range in {
		out = append(out, RenderedOption{ID: o.ID, Label: optionLabel(l, o)})
	}
	return out
}

func optionLabel(l uitext.Locale, o planner.Option) string {
	switch o.Kind {
	case planner.OptionUnit:
		return unitLabel(l, o.Value)
	case planner.OptionOther:
		return text.OptionOther(l).String()
	case planner.OptionDescribe:
		return text.OptionDescribe(l).String()
	case planner.OptionValue:
		return o.Value
	}
	return o.Value
}

func CandidateFacts(l uitext.Locale, s slots.Set) ([]model.MatchedFact, []model.UnverifiableFact) {
	matched := []model.MatchedFact{}
	if s.Item != nil && trimtext.Trim(*s.Item) != "" {
		matched = append(matched, model.MatchedFact{SlotKey: slots.Item, Label: SlotLabel(l, slots.Item)})
	}
	unverifiable := []model.UnverifiableFact{}
	add := func(key model.SlotKey, description string) {
		unverifiable = append(unverifiable, model.UnverifiableFact{SlotKey: key, Description: description})
	}
	if s.BudgetPerUnit != nil {
		if s.Unit != nil {
			add(slots.BudgetPerUnit, text.ConfirmBudgetUnit(l, text.ConfirmBudgetUnitArgs{Budget: int(*s.BudgetPerUnit), Unit: unitLabel(l, *s.Unit)}).String())
		} else {
			add(slots.BudgetPerUnit, text.ConfirmBudget(l, text.ConfirmBudgetArgs{Budget: int(*s.BudgetPerUnit)}).String())
		}
	}
	if s.Quantity != nil {
		if s.Unit != nil {
			add(slots.Quantity, text.ConfirmQuantityUnit(l, text.ConfirmQuantityUnitArgs{Quantity: int(*s.Quantity), Unit: unitLabel(l, *s.Unit)}).String())
		} else {
			add(slots.Quantity, text.ConfirmQuantity(l, text.ConfirmQuantityArgs{Quantity: int(*s.Quantity)}).String())
		}
	}
	if s.Destination != nil {
		add(slots.DeliveryAddress, text.ConfirmDeliveryArea(l, text.ConfirmDeliveryAreaArgs{Area: s.Destination.Display()}).String())
	}
	if s.DeliveryDate != nil {
		add(slots.DeliveryDate, text.ConfirmDeliveryDate(l, text.ConfirmDeliveryDateArgs{Date: s.DeliveryDate.Format(time.DateOnly)}).String())
	}
	return matched, unverifiable
}
