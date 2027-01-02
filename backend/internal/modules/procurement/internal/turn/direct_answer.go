package turn

import (
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/planner"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/slots"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type AnswerSlotInput struct {
	BuyerID            ids.BuyerID
	RequestID          ids.ProcurementRequestID
	Slot               model.SlotKey
	OptionID           string
	FreeText           string
	UnitOptionID       string
	Skip               bool
	DeliveryArea       *model.DeliveryArea
	ExpectedRevisionID ids.RequestRevisionID
	ClientRequestID    uuid.UUID
	Locale             uitext.Locale
	ReferenceImages    *[]ReferenceImageInput
	UploaderID         ids.AccountID
}

type ReferenceImageInput struct {
	ID          ids.ReferenceImageID
	StagedToken string
}

const (
	fieldSlotKey      = "SlotKey"
	fieldUnitOptionID = "UnitOptionID"
	fieldSkip         = "Skip"
	fieldDeliveryArea = "DeliveryArea"

	fieldReferenceImages = "reference_images"
	fieldImageList       = "reference_images.images"
)

var answerable = []model.SlotKey{
	slots.Item, slots.Quantity, slots.Spec, slots.BudgetPerUnit, slots.DeliveryAddress, slots.DeliveryDate,
}

type answerPlan struct {
	slot               model.SlotKey
	skip               bool
	text, option, unit string
	number             *int64
	fractional         bool
	message            string
	destination        *slots.Destination
	imageIDs           *[]ids.ReferenceImageID
}

func planAnswer(in AnswerSlotInput) (answerPlan, error) {
	if !slices.Contains(answerable, in.Slot) {
		return answerPlan{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "this slot cannot be answered").On(fieldSlotKey)
	}
	if err := checkReferenceImages(in); err != nil {
		return answerPlan{}, err
	}
	if in.Slot == slots.DeliveryAddress {
		return planAreaAnswer(in)
	}
	if in.DeliveryArea != nil {
		return answerPlan{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "only the delivery address accepts delivery_area").On(fieldDeliveryArea)
	}
	text := trimtext.Trim(in.FreeText)
	if utf8.RuneCountInString(text) > MaxFreeTextRunes {
		return answerPlan{}, apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorAnswerTooLong(in.Locale, proctext.ErrorAnswerTooLongArgs{Max: MaxFreeTextRunes})).On(fieldFreeText)
	}
	p := answerPlan{slot: in.Slot, skip: in.Skip, text: text}
	card := planner.BuildFor(in.Slot, slots.Set{})
	var err error
	if in.Slot == slots.Quantity {
		err = p.planQuantity(in, card)
	} else {
		err = p.planSingle(in, card)
	}
	if err != nil {
		return answerPlan{}, err
	}
	if in.Slot == slots.Quantity || in.Slot == slots.BudgetPerUnit {
		switch whole, fraction, decimal := strings.Cut(text, "."); {
		case in.Slot == slots.Quantity && decimal && isDigits(whole) && isDigits(fraction) && strings.Trim(fraction, "0") != "":
			p.fractional = true
		case text != "":
			if in.Slot == slots.Quantity && decimal && isDigits(fraction) {
				text = whole
			}
			n, err := strconv.ParseInt(text, 10, 64)
			if err != nil {
				return answerPlan{}, apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorAnswerIntegerRequired(in.Locale)).On(fieldFreeText)
			}
			p.number = &n
		}
	}
	p.message = p.messageText()
	return p, nil
}

func isDigits(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

func imageField(i int) string { return apperr.IndexedField(fieldImageList, i) }

func checkReferenceImages(in AnswerSlotInput) error {
	if in.ReferenceImages == nil {
		return nil
	}
	if in.Slot != slots.Spec {
		return apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorReferenceImagesSpecOnly(in.Locale)).On(fieldReferenceImages)
	}
	images := *in.ReferenceImages
	if len(images) > slots.MaxReferenceImages {
		return apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorReferenceImagesTooMany(in.Locale, proctext.ErrorReferenceImagesTooManyArgs{Max: slots.MaxReferenceImages})).On(fieldImageList)
	}
	seen := make(map[ReferenceImageInput]bool, len(images))
	for i, image := range images {
		if (image.ID.IsZero()) == (image.StagedToken == "") {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "each reference image needs exactly one of reference_image_id and staged_token").On(imageField(i))
		}
		if seen[image] {
			return apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorReferenceImagesDuplicate(in.Locale)).On(imageField(i))
		}
		seen[image] = true
	}
	return nil
}

func planAreaAnswer(in AnswerSlotInput) (answerPlan, error) {
	for _, f := range []struct {
		set   bool
		field string
	}{
		{in.OptionID != "", fieldOptionID},
		{in.FreeText != "", fieldFreeText},
		{in.UnitOptionID != "", fieldUnitOptionID},
		{in.Skip, fieldSkip},
	} {
		if f.set {
			return answerPlan{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "the delivery address accepts only delivery_area").On(f.field)
		}
	}
	if in.DeliveryArea == nil {
		return answerPlan{}, apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorDeliveryAreaRequired(in.Locale)).On(fieldDeliveryArea)
	}
	area, err := postaladdr.Normalize(postaladdr.Address{
		RegionCode: in.DeliveryArea.RegionCode, AdministrativeArea: in.DeliveryArea.AdministrativeArea, Locality: in.DeliveryArea.Locality,
	}, postaladdr.ForArea(), fieldDeliveryArea)
	if err != nil {
		return answerPlan{}, err
	}
	dest := slots.Destination{RegionCode: area.RegionCode, AdministrativeArea: area.AdministrativeArea, Locality: area.Locality}
	return answerPlan{slot: in.Slot, destination: &dest, message: dest.Display()}, nil
}

func (p *answerPlan) planQuantity(in AnswerSlotInput, card *planner.Question) error {
	switch {
	case in.OptionID != "":
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "quantity has no options; send a number or a unit option").On(fieldOptionID)
	case in.Skip:
		return apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorQuantityNotSkippable(in.Locale)).On(fieldSkip)
	case p.text == "" && in.FreeText != "" && in.UnitOptionID == "":
		return apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorAnswerBlank(in.Locale)).On(fieldFreeText)
	case p.text == "" && in.UnitOptionID == "":
		return apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorQuantityOrUnitRequired(in.Locale)).On(fieldFreeText, fieldUnitOptionID)
	}
	if in.UnitOptionID != "" {
		v, ok := optionValue(card.UnitOptions, in.UnitOptionID)
		if !ok {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "unit option is not on the question").On(fieldUnitOptionID)
		}
		p.unit = v
	}
	return nil
}

func (p *answerPlan) planSingle(in AnswerSlotInput, card *planner.Question) error {
	if in.UnitOptionID != "" {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "this slot has no unit options").On(fieldUnitOptionID)
	}
	if p.text == "" && in.FreeText != "" && in.OptionID == "" && !in.Skip {
		return apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorAnswerBlank(in.Locale)).On(fieldFreeText)
	}
	provided := 0
	for _, on := range []bool{in.OptionID != "", p.text != "", in.Skip} {
		if on {
			provided++
		}
	}
	if provided > 1 || (provided == 0 && in.ReferenceImages == nil) {
		return apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorAnswerExactlyOne(in.Locale)).On(fieldOptionID, fieldFreeText, fieldSkip)
	}
	switch {
	case in.Skip && in.ReferenceImages != nil:
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "skip cannot carry reference images").On(fieldSkip, fieldReferenceImages)
	case in.Skip && !card.CanSkip:
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "this slot cannot be skipped").On(fieldSkip)
	case in.OptionID != "":
		v, ok := optionValue(card.Options, in.OptionID)
		if !ok {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "option is not on the question").On(fieldOptionID)
		}
		p.option = v
	}
	return nil
}

func optionValue(opts []planner.Option, id string) (string, bool) {
	for _, o := range opts {
		if o.ID == id {
			return o.Value, true
		}
	}
	return "", false
}

func (p answerPlan) messageText() string {
	switch {
	case p.skip:
		return ""
	case p.slot == slots.Quantity:
		return trimtext.Trim(p.text + " " + p.unit)
	case p.option != "":
		return p.option
	}
	return p.text
}

func (p answerPlan) patch(l uitext.Locale, current slots.Set, res *slots.Resolution) (slots.Patch, error) {
	patch := slots.Patch{Images: p.imageIDs}
	value := p.text
	if p.option != "" {
		value = p.option
	}
	switch p.slot {
	case slots.Item:
		patch.Item, patch.Resolution = &value, res
	case slots.Spec:
		if value != "" {
			patch.Spec = &value
		}
	case slots.DeliveryAddress:
		patch.Destination = p.destination
	case slots.DeliveryDate:
		patch.DeliveryDate = &value
	case slots.BudgetPerUnit:
		patch.BudgetPerUnit = p.number
	case slots.Quantity:
		if p.fractional {
			patch.FractionalQuantity = true
			if p.unit != "" {
				patch.Unit = &p.unit
			}
			break
		}
		switch {
		case p.number != nil:
			patch.Quantity = p.number
		case current.Quantity == nil:
			return slots.Patch{}, apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorQuantityRequired(l)).On(fieldFreeText)
		}
		switch {
		case p.unit != "":
			patch.Unit = &p.unit
		case current.Unit == nil && current.Quantity != nil:
			return slots.Patch{}, apperr.ForUser(apperr.KindInvalidInput, proctext.ErrorUnitRequired(l)).On(fieldUnitOptionID)
		}
	}
	return patch, nil
}

func answerDecision(l uitext.Locale, now time.Time, prior priorState, p answerPlan, res *slots.Resolution) (decision, error) {
	patch, err := p.patch(l, prior.current, res)
	if err != nil {
		return decision{}, err
	}
	next, rejected := prior.current.Apply(patch, now)
	if p.skip {
		pt := prevTurn{}
		if prior.prevTurn != nil {
			pt = *prior.prevTurn
		}
		if !slices.Contains(pt.skipped, p.slot) {
			pt.skipped = append(slices.Clone(pt.skipped), p.slot)
		}
		prior.prevTurn = &pt
	}
	return finish(l, prior, patch, next, rejected, nil), nil
}
