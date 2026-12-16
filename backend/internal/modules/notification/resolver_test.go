package notification

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
)

func TestFanoutPageLimitEqualsTheBuyerPageLimit(t *testing.T) {
	t.Parallel()
	if registry.MaxFollowerPage != buyer.MaxLiveAccountsPage {
		t.Fatalf("registry.MaxFollowerPage = %d，buyer.MaxLiveAccountsPage = %d", registry.MaxFollowerPage, buyer.MaxLiveAccountsPage)
	}
}
