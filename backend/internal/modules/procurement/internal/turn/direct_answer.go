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
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type AnswerSlotInput struct {
	BuyerID            int64
	RequestID          uuid.UUID
	Slot               model.SlotKey
	OptionID           string
	FreeText           string
	UnitOptionID       string
	Skip               bool
	DeliveryArea       *model.DeliveryArea
	ExpectedRevisionID uuid.UUID
	ClientRequestID    uuid.UUID
	Locale             uitext.Locale
	ReferenceImages    *[]ReferenceImageInput
	UploaderID         int64
}

type ReferenceImageInput struct {
	ID          uuid.UUID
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
	imageIDs           *[]uuid.UUID
}

func planAnswer(in AnswerSlotInput) (answerPlan, error) {
	if !slices.Contains(answerable, in.Slot) {
		return answerPlan{}, apperr.InvalidInputOn([]string{fieldSlotKey}, "這個欄位不能用回答送出")
	}
	if err := checkReferenceImages(in); err != nil {
		return answerPlan{}, err
	}
	if in.Slot == slots.DeliveryAddress {
		return planAreaAnswer(in)
	}
	if in.DeliveryArea != nil {
		return answerPlan{}, apperr.InvalidInputOn([]string{fieldDeliveryArea}, "只有送達地點能帶地區")
	}
	text := trimtext.Trim(in.FreeText)
	if utf8.RuneCountInString(text) > MaxFreeTextRunes {
		return answerPlan{}, apperr.InvalidInputOn([]string{fieldFreeText}, "回答的文字不能超過 %d 個字元", MaxFreeTextRunes)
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
				return answerPlan{}, apperr.InvalidInputOn([]string{fieldFreeText}, "要輸入整數")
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
		return apperr.InvalidInputOn([]string{fieldReferenceImages}, "只有規格能附參考圖")
	}
	images := *in.ReferenceImages
	if len(images) > slots.MaxReferenceImages {
		return apperr.InvalidInputOn([]string{fieldImageList}, "參考圖最多 %d 張", slots.MaxReferenceImages)
	}
	seen := make(map[ReferenceImageInput]bool, len(images))
	for i, image := range images {
		if (image.ID == uuid.Nil()) == (image.StagedToken == "") {
			return apperr.InvalidInputOn([]string{imageField(i)}, "每張參考圖要帶既有的圖或新上傳的圖，恰好一個")
		}
		if seen[image] {
			return apperr.InvalidInputOn([]string{imageField(i)}, "參考圖重複")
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
			return answerPlan{}, apperr.InvalidInputOn([]string{f.field}, "送達地點只能選縣市與行政區")
		}
	}
	if in.DeliveryArea == nil {
		return answerPlan{}, apperr.InvalidInputOn([]string{fieldDeliveryArea}, "要選一個送達地點")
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
		return apperr.InvalidInputOn([]string{fieldOptionID}, "數量沒有選項，要輸入數字或選單位")
	case in.Skip:
		return apperr.InvalidInputOn([]string{fieldSkip}, "數量不能略過")
	case p.text == "" && in.FreeText != "" && in.UnitOptionID == "":
		return apperr.InvalidInputOn([]string{fieldFreeText}, "回答的文字不能是空白")
	case p.text == "" && in.UnitOptionID == "":
		return apperr.InvalidInputOn([]string{fieldFreeText, fieldUnitOptionID}, "要輸入數量，或選一個單位")
	}
	if in.UnitOptionID != "" {
		v, ok := optionValue(card.UnitOptions, in.UnitOptionID)
		if !ok {
			return apperr.InvalidInputOn([]string{fieldUnitOptionID}, "這個單位選項不在問題上")
		}
		p.unit = v
	}
	return nil
}

func (p *answerPlan) planSingle(in AnswerSlotInput, card *planner.Question) error {
	if in.UnitOptionID != "" {
		return apperr.InvalidInputOn([]string{fieldUnitOptionID}, "這個欄位沒有單位選項")
	}
	if p.text == "" && in.FreeText != "" && in.OptionID == "" && !in.Skip {
		return apperr.InvalidInputOn([]string{fieldFreeText}, "回答的文字不能是空白")
	}
	provided := 0
	for _, on := range []bool{in.OptionID != "", p.text != "", in.Skip} {
		if on {
			provided++
		}
	}
	if provided > 1 || (provided == 0 && in.ReferenceImages == nil) {
		return apperr.InvalidInputOn([]string{fieldOptionID, fieldFreeText, fieldSkip}, "要選一個選項、輸入文字，或略過，三者恰好一個")
	}
	switch {
	case in.Skip && in.ReferenceImages != nil:
		return apperr.InvalidInputOn([]string{fieldSkip, fieldReferenceImages}, "略過不能附參考圖")
	case in.Skip && !card.CanSkip:
		return apperr.InvalidInputOn([]string{fieldSkip}, "這個欄位不能略過")
	case in.OptionID != "":
		v, ok := optionValue(card.Options, in.OptionID)
		if !ok {
			return apperr.InvalidInputOn([]string{fieldOptionID}, "這個選項不在問題上")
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

func (p answerPlan) patch(current slots.Set, res *slots.Resolution) (slots.Patch, error) {
	patch := slots.Patch{Images: p.imageIDs}
	if p.skip {
		return patch, nil
	}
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
			return slots.Patch{}, apperr.InvalidInputOn([]string{fieldFreeText}, "要輸入數量")
		}
		switch {
		case p.unit != "":
			patch.Unit = &p.unit
		case current.Unit == nil && current.Quantity != nil:
			return slots.Patch{}, apperr.InvalidInputOn([]string{fieldUnitOptionID}, "要選一個單位")
		}
	}
	return patch, nil
}

func answerDecision(l uitext.Locale, now time.Time, prior priorState, p answerPlan, res *slots.Resolution) (decision, error) {
	patch, err := p.patch(prior.current, res)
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
