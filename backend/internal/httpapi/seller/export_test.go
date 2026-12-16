package seller

import (
	"testing"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
)

func DeclaredCapability(procedure string) (model.Capability, bool) {
	d, ok := declarations[procedure]
	return d.capability, ok && d.capability != ""
}

func CapabilityStatusOf(t *testing.T, caps []*pb.CapabilityStatus, c pb.SellerCapability) *pb.CapabilityStatus {
	t.Helper()
	for _, st := range caps {
		if st.GetCapability() == c {
			return st
		}
	}
	t.Fatalf("GetMyStore 沒有回報能力 %v：%v", c, caps)
	return nil
}

func NewTestGovernance(t *testing.T, m GovernanceModule, override ...func(*GovernanceDeps)) *Governance {
	t.Helper()
	d := GovernanceDeps{Module: m, ContentOwners: ownsEverything{storeID: 12}, Links: fakeLinks{}}
	for _, o := range override {
		o(&d)
	}
	g, err := NewGovernance(d)
	if err != nil {
		t.Fatal(err)
	}
	return g
}
