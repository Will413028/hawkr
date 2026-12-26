package seller

import (
	"testing"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
)

func TestTerminationViolationRequirementMatchesTheContract(t *testing.T) {
	if got := rpc.EnumMismatches[adminpb.TerminationViolationRequirement](model.TerminationViolationRequirementValues()); len(got) != 0 {
		t.Fatalf("TerminationViolationRequirement：%v", got)
	}
	for _, g := range moderation.TerminationGroundValues() {
		o := toTerminationOption(moderation.TerminationEffect{Ground: g})
		if o.GetViolationRequirement() == adminpb.TerminationViolationRequirement_TERMINATION_VIOLATION_REQUIREMENT_UNSPECIFIED {
			t.Errorf("%s 的 violation_requirement 不能是 UNSPECIFIED", g)
		}
	}
}
