package app

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func TestNewSocialWiresStoreBlocks(t *testing.T) {
	if newSocial(nil, events.NewBus(), nil, nil, &seller.Module{}, nil, nil, nil, nil) == nil {
		t.Fatal("newSocial 要回傳模組")
	}
}
