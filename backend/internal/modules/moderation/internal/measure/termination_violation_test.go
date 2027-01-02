package measure

import (
	"fmt"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

func TestTerminationViolationRequirementIsTheSameRuleAsCreateMeasure(t *testing.T) {
	wantRequirement := map[seller.TerminationGround]seller.TerminationViolationRequirement{
		seller.GroundNotice:             seller.ViolationForbidden,
		seller.GroundLinkedAccount:      seller.ViolationForbidden,
		seller.GroundMaterialBreach:     seller.ViolationRequired,
		seller.GroundCeasedBusiness:     seller.ViolationOptional,
		seller.GroundDissolution:        seller.ViolationOptional,
		seller.GroundBankruptcy:         seller.ViolationOptional,
		seller.GroundLicenseRevoked:     seller.ViolationOptional,
		seller.GroundFoodSafetyIncident: seller.ViolationOptional,
		seller.GroundFraud:              seller.ViolationOptional,
		seller.GroundPlatformSecurity:   seller.ViolationOptional,
		seller.GroundOtherSerious:       seller.ViolationOptional,
	}
	if len(wantRequirement) != len(sanction.TerminationGroundValues()) {
		t.Fatalf("預期表要涵蓋全部事由：%d 對 %d", len(wantRequirement), len(sanction.TerminationGroundValues()))
	}
	for _, g := range sanction.TerminationGroundValues() {
		want := time.Duration(0)
		if wantRequirement[g] == seller.ViolationRequired {
			want = seller.MaterialBreachCure
		}
		if got := g.CitedFindingMinAge(); got != want {
			t.Errorf("%s 的 CitedFindingMinAge = %s，期望 %s", g, got, want)
		}
	}
	err := validateTermination(&sanction.CreateMeasureInput{Action: "test", Kind: sanction.MeasureTermination, Termination: &sanction.TerminationBasis{Ground: seller.GroundMaterialBreach}})
	if err == nil || !strings.Contains(errsentence.Of(err), fmt.Sprintf("已存在 %d 日以上", int(seller.MaterialBreachCure/(24*time.Hour)))) {
		t.Errorf("錯誤句要帶 MaterialBreachCure 的天數：%v", err)
	}
	cited := []uuid.UUID{uuid.MustParse("0190a000-0000-7000-8000-000000000001")}
	newFinding := &sanction.NewFinding{Category: policy.Assessable()[0], Severity: sanction.SeverityValues()[0]}
	inputs := []struct {
		name      string
		violation *sanction.ViolationBasis
		allowedBy func(seller.TerminationViolationRequirement) bool
	}{
		{"沒有依據", nil, func(r seller.TerminationViolationRequirement) bool { return r != seller.ViolationRequired }},
		{"依據只有新認定", &sanction.ViolationBasis{Finding: newFinding}, func(r seller.TerminationViolationRequirement) bool { return r == seller.ViolationOptional }},
		{"依據引用既有認定", &sanction.ViolationBasis{CitedFindingIDs: cited}, func(r seller.TerminationViolationRequirement) bool { return r != seller.ViolationForbidden }},
	}
	for _, g := range sanction.TerminationGroundValues() {
		if got := g.ViolationRequirement(); got != wantRequirement[g] {
			t.Errorf("%s 的依據需求 = %s，期望 %s", g, got, wantRequirement[g])
		}
		for _, in := range inputs {
			basis := &sanction.TerminationBasis{Ground: g, Violation: in.violation}
			if g == seller.GroundLinkedAccount {
				source := ids.MustParse[ids.MeasureID]("0190a000-0000-7000-8000-0000000000aa")
				basis.SourceMeasureID = &source
			}
			err := validateTermination(&sanction.CreateMeasureInput{Action: "test", Kind: sanction.MeasureTermination, Termination: basis})
			if want := in.allowedBy(g.ViolationRequirement()); (err == nil) != want {
				t.Errorf("%s ×「%s」：驗證 err=%v，需求 %s 允許=%v", g, in.name, err, g.ViolationRequirement(), want)
			}
		}
	}
}
