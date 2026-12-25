package measure

import (
	"fmt"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

func TestTerminationViolationRequirementIsTheSameRuleAsCreateMeasure(t *testing.T) {
	wantRequirement := map[model.TerminationGround]model.TerminationViolationRequirement{
		model.GroundNotice:             model.ViolationForbidden,
		model.GroundLinkedAccount:      model.ViolationForbidden,
		model.GroundMaterialBreach:     model.ViolationRequired,
		model.GroundCeasedBusiness:     model.ViolationOptional,
		model.GroundDissolution:        model.ViolationOptional,
		model.GroundBankruptcy:         model.ViolationOptional,
		model.GroundLicenseRevoked:     model.ViolationOptional,
		model.GroundFoodSafetyIncident: model.ViolationOptional,
		model.GroundFraud:              model.ViolationOptional,
		model.GroundPlatformSecurity:   model.ViolationOptional,
		model.GroundOtherSerious:       model.ViolationOptional,
	}
	if len(wantRequirement) != len(model.TerminationGroundValues()) {
		t.Fatalf("預期表要涵蓋全部事由：%d 對 %d", len(wantRequirement), len(model.TerminationGroundValues()))
	}
	for _, g := range model.TerminationGroundValues() {
		want := time.Duration(0)
		if wantRequirement[g] == model.ViolationRequired {
			want = model.MaterialBreachCure
		}
		if got := g.CitedFindingMinAge(); got != want {
			t.Errorf("%s 的 CitedFindingMinAge = %s，期望 %s", g, got, want)
		}
	}
	err := validateTermination(&model.CreateMeasureInput{Kind: model.MeasureTermination, Termination: &model.TerminationBasis{Ground: model.GroundMaterialBreach}})
	if err == nil || !strings.Contains(errsentence.Of(err), fmt.Sprintf("已存在 %d 日以上", int(model.MaterialBreachCure/(24*time.Hour)))) {
		t.Errorf("錯誤句要帶 MaterialBreachCure 的天數：%v", err)
	}
	cited := []uuid.UUID{uuid.MustParse("0190a000-0000-7000-8000-000000000001")}
	newFinding := &model.NewFinding{Category: policy.StoreAssessable()[0], Severity: model.SeverityValues()[0]}
	inputs := []struct {
		name      string
		violation *model.ViolationBasis
		allowedBy func(model.TerminationViolationRequirement) bool
	}{
		{"沒有依據", nil, func(r model.TerminationViolationRequirement) bool { return r != model.ViolationRequired }},
		{"依據只有新認定", &model.ViolationBasis{Finding: newFinding}, func(r model.TerminationViolationRequirement) bool { return r == model.ViolationOptional }},
		{"依據引用既有認定", &model.ViolationBasis{CitedFindingIDs: cited}, func(r model.TerminationViolationRequirement) bool { return r != model.ViolationForbidden }},
	}
	for _, g := range model.TerminationGroundValues() {
		if got := g.ViolationRequirement(); got != wantRequirement[g] {
			t.Errorf("%s 的依據需求 = %s，期望 %s", g, got, wantRequirement[g])
		}
		for _, in := range inputs {
			basis := &model.TerminationBasis{Ground: g, Violation: in.violation}
			if g == model.GroundLinkedAccount {
				source := uuid.MustParse("0190a000-0000-7000-8000-0000000000aa")
				basis.SourceMeasureID = &source
			}
			err := validateTermination(&model.CreateMeasureInput{Kind: model.MeasureTermination, Termination: basis})
			if want := in.allowedBy(g.ViolationRequirement()); (err == nil) != want {
				t.Errorf("%s ×「%s」：驗證 err=%v，需求 %s 允許=%v", g, in.name, err, g.ViolationRequirement(), want)
			}
		}
	}
}
