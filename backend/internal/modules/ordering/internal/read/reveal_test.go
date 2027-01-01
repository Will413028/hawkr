package read

import (
	"maps"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestRevealEntryRecordsTheGroundsAndNothingElse(t *testing.T) {
	for _, tc := range []struct {
		grounds model.RevealGrounds
		want    map[string]any
	}{
		{model.RevealGrounds{Reason: model.RevealReasonBuyerComplaint}, map[string]any{"reason": "BUYER_COMPLAINT"}},
		{
			model.RevealGrounds{Reason: model.RevealReasonRiskInvestigation, CaseReference: "HK-7"},
			map[string]any{"reason": "RISK_INVESTIGATION", "case_reference": "HK-7"},
		},
	} {
		got := revealEntry(adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "reveal"}, revealAuditTarget, "O1", tc.grounds)
		if !maps.Equal(got.Detail, tc.want) || got.TargetType != "order" || got.TargetID != "O1" {
			t.Errorf("entry = %+v", got)
		}
	}
}
