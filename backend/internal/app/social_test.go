package app

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func TestNewSocialHandsOverEveryModule(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("newSocial 漏接模組：%v", r)
		}
	}()
	if newSocial(&db.DB{}, events.NewBus(), &jobs.Client{}, &buyer.Module{}, &seller.Module{}, &media.Module{}, &contentmatch.Module{}, &catalog.Module{}, nil) == nil {
		t.Fatal("newSocial 要回傳模組")
	}
}
