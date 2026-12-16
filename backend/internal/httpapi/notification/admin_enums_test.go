package notification

import (
	"slices"
	"strings"
	"testing"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/notification/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
)

func TestDeliveryFailureReasonEnumMatchesTheModule(t *testing.T) {
	all := notification.DeliveryFailureReasons()
	upper := make([]string, len(all))
	for i, r := range all {
		upper[i] = strings.ToUpper(r)
	}
	if bad := rpc.EnumMismatches[adminpb.DeliveryFailureReason](upper); len(bad) != 0 {
		t.Fatal(bad)
	}
	for _, r := range notification.ResendableReasons() {
		if !slices.Contains(all, r) {
			t.Errorf("可重送的原因 %q 不在全部原因裡", r)
		}
	}
}
