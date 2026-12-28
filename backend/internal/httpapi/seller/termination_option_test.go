package seller

import (
	"testing"

	modpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/measurepb"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
)

func TestTerminationViolationRequirementMatchesTheContract(t *testing.T) {
	if got := rpc.EnumMismatches[modpb.TerminationViolationRequirement](model.TerminationViolationRequirementValues()); len(got) != 0 {
		t.Fatalf("TerminationViolationRequirement：%v", got)
	}
	for _, g := range moderation.TerminationGroundValues() {
		o := measurepb.ToTerminationOption(moderation.TerminationEffect{Ground: g})
		if o.GetViolationRequirement() == modpb.TerminationViolationRequirement_TERMINATION_VIOLATION_REQUIREMENT_UNSPECIFIED {
			t.Errorf("%s 的 violation_requirement 不能是 UNSPECIFIED", g)
		}
	}
}
