package rfq

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type fakeStores struct {
	blocked  map[ids.StoreID]struct{}
	closed   map[ids.StoreID]struct{}
	blockErr error
	openErr  error
}

func (f fakeStores) StoreIDsBlockingBuyer(context.Context, ids.BuyerID, []ids.StoreID) (map[ids.StoreID]struct{}, error) {
	return f.blocked, f.blockErr
}

func (f fakeStores) OpenStoreIDs(_ context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]struct{}, error) {
	out := map[ids.StoreID]struct{}{}
	for _, id := range storeIDs {
		if _, shut := f.closed[id]; !shut {
			out[id] = struct{}{}
		}
	}
	return out, f.openErr
}

func serviceWith(f fakeStores) Service { return Service{Blocks: f, Open: f} }

func TestCheckStoresPassesWhenEveryStoreIsOpenAndNotBlocking(t *testing.T) {
	if err := serviceWith(fakeStores{}).checkStores(context.Background(), idfixture.Buyer(1), []ids.StoreID{idfixture.Store(10), idfixture.Store(20)}); err != nil {
		t.Fatal(err)
	}
}

func TestCheckStoresRejectsABlockingOrClosedStoreWithTheSameConflict(t *testing.T) {
	for name, f := range map[string]fakeStores{
		"封鎖": {blocked: map[ids.StoreID]struct{}{idfixture.Store(20): {}}},
		"打烊": {closed: map[ids.StoreID]struct{}{idfixture.Store(20): {}}},
	} {
		err := serviceWith(f).checkStores(context.Background(), idfixture.Buyer(1), []ids.StoreID{idfixture.Store(10), idfixture.Store(20)})
		var ae *apperr.Error
		if !errors.As(err, &ae) || ae.Kind() != apperr.KindVersionConflict || ae.Metadata["conflictTarget"] != TargetCandidateSet {
			t.Fatalf("%s：要 VERSION_CONFLICT candidate_set，得到 %v", name, err)
		}
		if strings.Contains(errsentence.Of(ae)+ae.DeveloperMessage(), "重新載入") || strings.Contains(errsentence.Of(ae)+ae.DeveloperMessage(), "重新預覽") {
			t.Fatalf("%s：重載或重新預覽得到同一個集合，訊息不得叫買家這麼做：%v", name, err)
		}
		if strings.Contains(err.Error(), "20") || strings.Contains(errsentence.Of(err), "20") {
			t.Fatalf("%s：訊息不得帶店 ID：%v", name, err)
		}
	}
}

func TestCheckStoresFailsClosedOnAnyPortError(t *testing.T) {
	boom := errors.New("boom")
	for name, f := range map[string]fakeStores{"封鎖查詢": {blockErr: boom}, "營業查詢": {openErr: boom}} {
		err := serviceWith(f).checkStores(context.Background(), idfixture.Buyer(1), []ids.StoreID{idfixture.Store(10)})
		if !errors.Is(err, boom) || apperr.KindOf(err) == apperr.KindVersionConflict {
			t.Fatalf("%s：要原樣回傳一般錯誤，得到 %v", name, err)
		}
	}
}

func TestCheckStoresWithoutPortsIsAnAssemblyError(t *testing.T) {
	if err := (Service{}).checkStores(context.Background(), idfixture.Buyer(1), []ids.StoreID{idfixture.Store(10)}); err == nil || apperr.KindOf(err) == apperr.KindVersionConflict {
		t.Fatalf("沒給 port 要回組裝錯誤，得到 %v", err)
	}
	f := fakeStores{}
	if err := (Service{Blocks: f}).checkStores(context.Background(), idfixture.Buyer(1), []ids.StoreID{idfixture.Store(10)}); err == nil {
		t.Fatal("缺 Open 也要失敗")
	}
}
