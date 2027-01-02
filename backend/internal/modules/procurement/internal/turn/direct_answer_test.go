package turn

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/planner"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/slots"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func fieldsOf(t *testing.T, err error) []string {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindInvalidInput {
		t.Fatalf("要 INVALID_ARGUMENT，得到 %v", err)
	}
	var out []string
	for _, v := range ae.FieldViolations() {
		out = append(out, v.Field)
	}
	return out
}

func TestPlanAnswerChecksTheShapeAndNamesTheFields(t *testing.T) {
	for name, tc := range map[string]struct {
		in     AnswerSlotInput
		fields []string
	}{
		"area":                          {AnswerSlotInput{Slot: slots.DeliveryAddress, DeliveryArea: area()}, nil},
		"area missing":                  {AnswerSlotInput{Slot: slots.DeliveryAddress}, []string{"DeliveryArea"}},
		"area unknown county":           {AnswerSlotInput{Slot: slots.DeliveryAddress, DeliveryArea: &model.DeliveryArea{RegionCode: "TW", AdministrativeArea: "00000", Locality: "63000020"}}, []string{"DeliveryArea.administrative_area"}},
		"area town of another county":   {AnswerSlotInput{Slot: slots.DeliveryAddress, DeliveryArea: &model.DeliveryArea{RegionCode: "TW", AdministrativeArea: "63000", Locality: "66000060"}}, []string{"DeliveryArea.locality"}},
		"area unsupported region":       {AnswerSlotInput{Slot: slots.DeliveryAddress, DeliveryArea: &model.DeliveryArea{RegionCode: "JP", AdministrativeArea: "63000", Locality: "63000020"}}, []string{"DeliveryArea.region_code"}},
		"area with option":              {AnswerSlotInput{Slot: slots.DeliveryAddress, DeliveryArea: area(), OptionID: "city-taipei"}, []string{"OptionID"}},
		"area with text":                {AnswerSlotInput{Slot: slots.DeliveryAddress, DeliveryArea: area(), FreeText: "臺北市"}, []string{"FreeText"}},
		"area with blank text":          {AnswerSlotInput{Slot: slots.DeliveryAddress, DeliveryArea: area(), FreeText: " "}, []string{"FreeText"}},
		"area with unit option":         {AnswerSlotInput{Slot: slots.DeliveryAddress, DeliveryArea: area(), UnitOptionID: "unit-box"}, []string{"UnitOptionID"}},
		"area skipped":                  {AnswerSlotInput{Slot: slots.DeliveryAddress, DeliveryArea: area(), Skip: true}, []string{"Skip"}},
		"area on a text slot":           {AnswerSlotInput{Slot: slots.Spec, FreeText: "米白", DeliveryArea: area()}, []string{"DeliveryArea"}},
		"area on quantity":              {AnswerSlotInput{Slot: slots.Quantity, FreeText: "2", DeliveryArea: area()}, []string{"DeliveryArea"}},
		"nothing":                       {AnswerSlotInput{Slot: slots.Spec}, []string{"OptionID", "FreeText", "Skip"}},
		"blank text":                    {AnswerSlotInput{Slot: slots.Spec, FreeText: " \t　"}, []string{"FreeText"}},
		"unit option on a single slot":  {AnswerSlotInput{Slot: slots.Spec, FreeText: "米白", UnitOptionID: "unit-box"}, []string{"UnitOptionID"}},
		"skip spec":                     {AnswerSlotInput{Slot: slots.Spec, Skip: true}, nil},
		"skip budget":                   {AnswerSlotInput{Slot: slots.BudgetPerUnit, Skip: true}, nil},
		"skip date is quote required":   {AnswerSlotInput{Slot: slots.DeliveryDate, Skip: true}, []string{"Skip"}},
		"skip quantity":                 {AnswerSlotInput{Slot: slots.Quantity, Skip: true}, []string{"Skip"}},
		"skip with text":                {AnswerSlotInput{Slot: slots.Spec, Skip: true, FreeText: "米白"}, []string{"OptionID", "FreeText", "Skip"}},
		"quantity text and unit":        {AnswerSlotInput{Slot: slots.Quantity, FreeText: "20", UnitOptionID: "unit-box"}, nil},
		"quantity text only":            {AnswerSlotInput{Slot: slots.Quantity, FreeText: "20"}, nil},
		"quantity unit only":            {AnswerSlotInput{Slot: slots.Quantity, UnitOptionID: "unit-set"}, nil},
		"quantity neither":              {AnswerSlotInput{Slot: slots.Quantity}, []string{"FreeText", "UnitOptionID"}},
		"quantity option id":            {AnswerSlotInput{Slot: slots.Quantity, OptionID: "x", FreeText: "20"}, []string{"OptionID"}},
		"quantity not a number":         {AnswerSlotInput{Slot: slots.Quantity, FreeText: "二十"}, []string{"FreeText"}},
		"quantity bad unit":             {AnswerSlotInput{Slot: slots.Quantity, FreeText: "2", UnitOptionID: "unit-ton"}, []string{"UnitOptionID"}},
		"budget not a number":           {AnswerSlotInput{Slot: slots.BudgetPerUnit, FreeText: "很多"}, []string{"FreeText"}},
		"item by option":                {AnswerSlotInput{Slot: slots.Item, OptionID: optID(1)}, []string{"OptionID"}},
		"item text":                     {AnswerSlotInput{Slot: slots.Item, FreeText: "蘋果"}, nil},
		"item skip":                     {AnswerSlotInput{Slot: slots.Item, Skip: true}, []string{"Skip"}},
		"unit slot folds into quantity": {AnswerSlotInput{Slot: slots.Unit, OptionID: "unit-box"}, []string{"SlotKey"}},
		"disambiguation is run owned":   {AnswerSlotInput{Slot: slots.ItemDisambiguation, FreeText: "x"}, []string{"SlotKey"}},
		"resolution is server filled":   {AnswerSlotInput{Slot: slots.ItemResolution, FreeText: "x"}, []string{"SlotKey"}},
		"no slot":                       {AnswerSlotInput{FreeText: "x"}, []string{"SlotKey"}},
		"text too long":                 {AnswerSlotInput{Slot: slots.Spec, FreeText: strings.Repeat("字", MaxFreeTextRunes+1)}, []string{"FreeText"}},
	} {
		_, err := planAnswer(tc.in)
		if len(tc.fields) == 0 {
			if err != nil {
				t.Errorf("%s：%v，要合法", name, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s：要 INVALID_ARGUMENT %v", name, tc.fields)
			continue
		}
		if got := fieldsOf(t, err); !slices.Equal(got, tc.fields) {
			t.Errorf("%s：欄位 %v，要 %v", name, got, tc.fields)
		}
	}
}

func TestPlanAnswerMessageIsTheOptionValueOrTheTrimmedText(t *testing.T) {
	for name, tc := range map[string]struct {
		in   AnswerSlotInput
		want string
	}{
		"text":          {AnswerSlotInput{Slot: slots.Spec, FreeText: "  米白  "}, "米白"},
		"quantity":      {AnswerSlotInput{Slot: slots.Quantity, FreeText: "20", UnitOptionID: "unit-box"}, "20 BOX"},
		"quantity text": {AnswerSlotInput{Slot: slots.Quantity, FreeText: "20"}, "20"},
		"skip":          {AnswerSlotInput{Slot: slots.Spec, Skip: true}, ""},
	} {
		p, err := planAnswer(tc.in)
		if err != nil || p.message != tc.want {
			t.Errorf("%s：message = %q %v，要 %q", name, p.message, err, tc.want)
		}
	}
}

func area() *model.DeliveryArea {
	return &model.DeliveryArea{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000020"}
}

func ip32(i int32) *int32 { return &i }
func dp() *time.Time      { d := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC); return &d }

func readyPrior() priorState {
	return priorState{current: resolved(), requestOf: statusRequirementReady}
}

func TestAnswerDecisionAppliesTheAnswerAndRecordsIt(t *testing.T) {
	prior := priorState{current: slots.Set{Item: sp("蘋果"), Unit: sp("BOX")}, requestOf: statusClarifying}
	p, err := planAnswer(AnswerSlotInput{Slot: slots.DeliveryAddress, DeliveryArea: area()})
	if err != nil {
		t.Fatal(err)
	}
	if p.destination == nil || p.destination.Locality != "63000020" || p.message != "臺北市信義區" {
		t.Fatalf("plan = %+v", p)
	}
	d, err := answerDecision(uitext.ZhTW, now, prior, p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if d.next.Destination == nil || *d.next.Destination != *p.destination || len(d.recorded) != 1 || d.recorded[0].Value != "臺北市信義區" || d.interrupt != nil {
		t.Fatalf("decision = %+v", d)
	}
	if d.question == nil && d.status == statusClarifying {
		t.Errorf("還缺品項解析卻沒有問題：%+v", d)
	}
}

func TestAnswerDecisionQuantityNeedsAnExistingUnitOrAUnitOption(t *testing.T) {
	prior := priorState{current: slots.Set{Item: sp("蘋果")}, requestOf: statusClarifying}
	p, _ := planAnswer(AnswerSlotInput{Slot: slots.Quantity, FreeText: "20"})
	defaulted, err := answerDecision(uitext.ZhTW, now, prior, p, nil)
	if err != nil || defaulted.next.Unit == nil || *defaulted.next.Unit != "PIECE" {
		t.Fatalf("第一次說數量沒選單位要是 PIECE：%+v %v", defaulted.next, err)
	}
	prior.current.UnitMentioned = true
	asked, err := answerDecision(uitext.ZhTW, now, prior, p, nil)
	if err != nil || asked.next.Unit != nil {
		t.Fatalf("提過單位之後沒選單位要留空：%+v %v", asked.next, err)
	}
	prior.current.Quantity = ip32(3)
	_, err = answerDecision(uitext.ZhTW, now, prior, p, nil)
	if got := fieldsOf(t, err); !slices.Equal(got, []string{"UnitOptionID"}) {
		t.Fatalf("缺單位 = %v", got)
	}
	prior.current.Quantity = nil
	p, _ = planAnswer(AnswerSlotInput{Slot: slots.Quantity, UnitOptionID: "unit-box"})
	_, err = answerDecision(uitext.ZhTW, now, prior, p, nil)
	if got := fieldsOf(t, err); !slices.Equal(got, []string{"FreeText"}) {
		t.Fatalf("缺數量 = %v", got)
	}
	prior.current.Unit = sp("SET")
	p, _ = planAnswer(AnswerSlotInput{Slot: slots.Quantity, FreeText: "20"})
	d, err := answerDecision(uitext.ZhTW, now, prior, p, nil)
	if err != nil || d.next.Quantity == nil || *d.next.Quantity != 20 || *d.next.Unit != "SET" {
		t.Fatalf("已有單位時只給數量 = %+v %v", d.next, err)
	}
}

func TestDecimalQuantityAnswerIsRejectedInTheResultAndKeepsTheChosenUnit(t *testing.T) {
	prior := priorState{current: slots.Set{Item: sp("帆布袋")}, requestOf: statusClarifying}
	p, err := planAnswer(AnswerSlotInput{Slot: slots.Quantity, FreeText: "2.5", UnitOptionID: "unit-set"})
	if err != nil {
		t.Fatal(err)
	}
	d, err := answerDecision(uitext.ZhTW, now, prior, p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.rejected) != 1 || d.rejected[0] != (slots.Rejection{Key: slots.Quantity, Reason: slots.ReasonQuantityNotInteger}) ||
		d.next.Quantity != nil || d.next.Unit == nil || *d.next.Unit != "SET" {
		t.Fatalf("decision = %+v rejected = %+v", d.next, d.rejected)
	}
	whole, err := planAnswer(AnswerSlotInput{Slot: slots.Quantity, FreeText: "3.0"})
	if err != nil || whole.number == nil || *whole.number != 3 {
		t.Fatalf("3.0 是整數 3：%+v %v", whole, err)
	}
	for _, text := range []string{"2.", ".5", "1.2.3", "兩個半"} {
		_, err := planAnswer(AnswerSlotInput{Slot: slots.Quantity, FreeText: text})
		if got := fieldsOf(t, err); !slices.Equal(got, []string{"FreeText"}) {
			t.Fatalf("%q = %v", text, got)
		}
	}
	_, err = planAnswer(AnswerSlotInput{Slot: slots.BudgetPerUnit, FreeText: "2.5"})
	if got := fieldsOf(t, err); !slices.Equal(got, []string{"FreeText"}) {
		t.Fatalf("單價預算的小數 = %v", got)
	}
}

func TestChangingTheItemDropsTheOldSpecAndItsSkip(t *testing.T) {
	prior := readyPrior()
	prior.current.Spec = sp("米白色")
	prior.prevTurn = &prevTurn{skipped: []model.SlotKey{slots.Spec, slots.BudgetPerUnit}}

	extracted := decideOK(t, &fakeResolver{}, prior, slots.Patch{Item: sp("辦公椅")})
	p, err := planAnswer(AnswerSlotInput{Slot: slots.Item, FreeText: "辦公椅"})
	if err != nil {
		t.Fatal(err)
	}
	answered, err := answerDecision(uitext.ZhTW, now, prior, p, nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, d := range map[string]decision{"抽取": extracted, "直接回答": answered} {
		if d.next.Spec != nil || slices.Contains(d.plan.Skipped, slots.Spec) || !slices.Contains(d.plan.Skipped, slots.BudgetPerUnit) {
			t.Errorf("%s：spec = %v skipped = %v", name, d.next.Spec, d.plan.Skipped)
		}
	}
	same := decideOK(t, &fakeResolver{}, prior, slots.Patch{Quantity: ip(3)})
	if same.next.Spec == nil || !slices.Contains(same.plan.Skipped, slots.Spec) {
		t.Errorf("品項沒變時規格與略過要保留：%v %v", same.next.Spec, same.plan.Skipped)
	}
}

func TestAnswerDecisionOutOfRangeValuesAreRejectedInTheResultNotAsAnError(t *testing.T) {
	p, _ := planAnswer(AnswerSlotInput{Slot: slots.BudgetPerUnit, FreeText: "0"})
	d, err := answerDecision(uitext.ZhTW, now, readyPrior(), p, nil)
	if err != nil || len(d.rejected) != 1 || d.rejected[0].Key != slots.BudgetPerUnit || d.next.BudgetPerUnit != nil {
		t.Fatalf("rejected = %+v err = %v", d.rejected, err)
	}
}

func TestAnswerDecisionSkipCarriesTheSkippedSlotAndAsksSomethingElse(t *testing.T) {
	prior := readyPrior()
	prior.current.Quantity, prior.current.DeliveryDate = ip32(3), dp()
	p, _ := planAnswer(AnswerSlotInput{Slot: slots.Spec, Skip: true})
	d, err := answerDecision(uitext.ZhTW, now, prior, p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(d.plan.Skipped, slots.Spec) {
		t.Fatalf("skipped = %v", d.plan.Skipped)
	}
	if d.question == nil || d.question.Slot == slots.Spec {
		t.Errorf("略過的欄位不再問：%+v", d.question)
	}
	if !sameContent(prior.current, d.next) {
		t.Error("略過不改內容")
	}
}

func TestAnswerDecisionItemTakesTheResolutionAndRegressesMatching(t *testing.T) {
	prior := readyPrior()
	prior.requestOf = statusMatching
	res := &slots.Resolution{Kind: slots.CategoryConfirmed, CategoryID: catID(9), Label: "梨"}
	p, _ := planAnswer(AnswerSlotInput{Slot: slots.Item, FreeText: "梨"})
	d, err := answerDecision(uitext.ZhTW, now, prior, p, res)
	if err != nil {
		t.Fatal(err)
	}
	if *d.next.Item != "梨" || d.next.Resolution == nil || d.next.Resolution.CategoryID != catID(9) || d.interrupt != nil {
		t.Fatalf("next = %+v", d.next)
	}
	if d.status != statusRequirementReady {
		t.Errorf("MATCHING 時改了品項解析要退回，status = %s", d.status)
	}
}

func TestAnswerDecisionSkipIsNotARejectedInput(t *testing.T) {
	for _, slot := range []model.SlotKey{slots.Spec, slots.BudgetPerUnit} {
		prior := readyPrior()
		prior.current.Quantity, prior.current.DeliveryDate = ip32(3), dp()
		p, err := planAnswer(AnswerSlotInput{Slot: slot, Skip: true})
		if err != nil {
			t.Fatal(err)
		}
		d, err := answerDecision(uitext.ZhTW, now, prior, p, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(d.rejected) != 0 || len(d.recorded) != 0 {
			t.Errorf("%s：略過不該有拒絕或記錄：rejected=%+v recorded=%+v", slot, d.rejected, d.recorded)
		}
		if d.plan.Act == planner.InputRejected {
			t.Errorf("%s：略過不該出 INPUT_REJECTED", slot)
		}
	}
}

func TestAnswerDecisionSkippingTheSameSlotTwiceStoresItOnce(t *testing.T) {
	prior := readyPrior()
	prior.current.Quantity, prior.current.DeliveryDate = ip32(3), dp()
	p, _ := planAnswer(AnswerSlotInput{Slot: slots.Spec, Skip: true})
	d1, err := answerDecision(uitext.ZhTW, now, prior, p, nil)
	if err != nil {
		t.Fatal(err)
	}
	prior.prevTurn = &prevTurn{skipped: d1.plan.Skipped}
	d2, err := answerDecision(uitext.ZhTW, now, prior, p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := slices.Index(d2.plan.Skipped, slots.Spec); n < 0 || slices.Index(d2.plan.Skipped[n+1:], slots.Spec) >= 0 {
		t.Errorf("skipped = %v，要只出現一次", d2.plan.Skipped)
	}
}

func TestPlanAnswerRejectsUnitSlotBecauseUnitAnswersUseQuantity(t *testing.T) {
	_, err := planAnswer(AnswerSlotInput{Slot: slots.Unit, UnitOptionID: "unit-box"})
	if got := fieldsOf(t, err); !slices.Equal(got, []string{"SlotKey"}) {
		t.Fatalf("UNIT 回答 = %v，要 SlotKey", got)
	}
}

func TestCheckReferenceImagesRefusesWrongSlotCountAndShape(t *testing.T) {
	id := ids.New[ids.ReferenceImageID](uuid.NewV7)
	upload := func(token string) ReferenceImageInput { return ReferenceImageInput{StagedToken: token} }
	for name, tc := range map[string]struct {
		slot   model.SlotKey
		images []ReferenceImageInput
		field  string
	}{
		"not the spec slot":  {slots.Item, []ReferenceImageInput{upload("a")}, "reference_images"},
		"four images":        {slots.Spec, []ReferenceImageInput{upload("a"), upload("b"), upload("c"), upload("d")}, "reference_images.images"},
		"both id and upload": {slots.Spec, []ReferenceImageInput{{ID: id, StagedToken: "a"}}, "reference_images.images[0]"},
		"neither":            {slots.Spec, []ReferenceImageInput{{}}, "reference_images.images[0]"},
		"duplicate":          {slots.Spec, []ReferenceImageInput{{ID: id}, {ID: id}}, "reference_images.images[1]"},
	} {
		err := checkReferenceImages(AnswerSlotInput{Slot: tc.slot, ReferenceImages: &tc.images})
		if got := fieldsOf(t, err); !slices.Equal(got, []string{tc.field}) {
			t.Errorf("%s：欄位 = %v，要 %s", name, got, tc.field)
		}
	}
	three := []ReferenceImageInput{upload("a"), upload("b"), upload("c")}
	if err := checkReferenceImages(AnswerSlotInput{Slot: slots.Spec, ReferenceImages: &three}); err != nil {
		t.Fatalf("3 張要收：%v", err)
	}
}

func TestPlanAnswerTakesImagesWithoutTextAndRefusesImagesOnSkip(t *testing.T) {
	images := []ReferenceImageInput{{StagedToken: "a"}}
	p, err := planAnswer(AnswerSlotInput{Slot: slots.Spec, ReferenceImages: &images})
	if err != nil || p.skip {
		t.Fatalf("只附圖要收且不算略過：skip = %v err = %v", p.skip, err)
	}
	for name, list := range map[string][]ReferenceImageInput{"附圖": images, "空清單": {}} {
		_, err := planAnswer(AnswerSlotInput{Slot: slots.Spec, Skip: true, ReferenceImages: &list})
		if got := fieldsOf(t, err); !slices.Equal(got, []string{"Skip", "reference_images"}) {
			t.Errorf("略過又帶%s：欄位 = %v", name, got)
		}
	}
}
