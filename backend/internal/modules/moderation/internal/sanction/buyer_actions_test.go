package sanction

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestAPendingAppealFreezesStoreMeasuresOnly(t *testing.T) {
	for name, tt := range map[string]struct {
		buyerID ids.BuyerID
		free    bool
	}{"店家措施": {ids.BuyerID{}, false}, "買家措施": {idfixture.Buyer(7), true}} {
		m := Measure{
			BuyerID: tt.buyerID, Kind: MeasureKind("BUYER_RESTRICTION"), Status: MeasureStatusEnforced, State: StateActive,
			Requests: []MeasureRequest{{Kind: RequestKindAppeal, State: RequestPending}},
		}
		if m.CanRevoke() != tt.free || m.CanExtend() != tt.free || !m.CanShorten() || !m.CanDecideAppeal() {
			t.Errorf("%s：revoke=%v extend=%v shorten=%v decide=%v", name, m.CanRevoke(), m.CanExtend(), m.CanShorten(), m.CanDecideAppeal())
		}
	}
}
