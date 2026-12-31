package seller

import (
	"testing"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
)

func DeclaredCapability(procedure string) (model.Capability, bool) {
	d, ok := declarations[procedure]
	return d.Capability, ok && d.Capability != ""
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
