package app

import (
	"context"
	"errors"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"uuid"
)

type fakeSocialSellers struct{}

func (fakeSocialSellers) Store(context.Context, int64) (seller.Store, error) {
	return seller.Store{}, nil
}

func (fakeSocialSellers) StoreBlocksBuyer(context.Context, int64, int64) (bool, error) {
	return false, nil
}

func (fakeSocialSellers) MeasureLinkedAccountIDs(context.Context, db.DBTX, uuid.UUID, int64) ([]int64, error) {
	return nil, nil
}

// 正式組裝路徑把 seller 同時接成 social 的店家讀取與店家封鎖檢查：social.New 缺任何一個必要依賴就 panic，
// 所以拿掉 StoreBlocks 的接線，這個測試失敗。
func TestNewSocialWiresStoreBlocks(t *testing.T) {
	if newSocial(nil, events.NewBus(), nil, nil, fakeSocialSellers{}, nil, nil, socialProducts{}, delegation.NewScheduleAuthorizer(delegation.Deps{Seller: fakeSocialSellers{}}), nil) == nil {
		t.Fatal("newSocial 要回傳模組")
	}
}

func (fakeSocialSellers) HasOpenMatchReview(context.Context, seller.ContentRef) (bool, error) {
	return false, nil
}

func (fakeSocialSellers) AssessRepostInTx(context.Context, seller.AssessRepostInput) (seller.AssessRepostResult, error) {
	return seller.AssessRepostResult{}, errors.New("此測試組裝不做重刊比對")
}
