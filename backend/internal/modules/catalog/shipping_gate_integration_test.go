//go:build integration

package catalog

import (
	"errors"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestActivationRequiresStoreShippingFee(t *testing.T) {
	t.Parallel()
	f := newProductFixture(t)
	storeID, acct := f.store()
	live := f.active(storeID, acct, f.input("已上架"))
	draft := f.create(storeID, acct, f.input("草稿"))
	archived := f.active(storeID, acct, f.input("已下架"))
	if _, err := f.m.SetProductStatus(f.ct, storeID, archived.ID, f.mustProduct(storeID, archived.ID).Version, StatusArchived, nil); err != nil {
		t.Fatal(err)
	}
	f.setNoFee(storeID, true)
	events := f.listen(false)
	changed := len(f.content.changed())

	for _, c := range []struct {
		name  string
		id    uuid.UUID
		actor *delegatedactor.Actor
	}{{"草稿上架", draft.ID, nil}, {"代行上架", draft.ID, testActor()}, {"已下架重新上架", archived.ID, nil}} {
		before := f.mustProduct(storeID, c.id)
		_, err := f.m.SetProductStatus(f.ct, storeID, c.id, before.Version, StatusActive, c.actor)
		if !isShippingFeeNotConfigured(err) {
			t.Fatalf("%s：未設定運費 err = %v，預期 failed_precondition＋SHIPPING_FEE_NOT_CONFIGURED", c.name, err)
		}
		after := f.mustProduct(storeID, c.id)
		if after.Status != before.Status || after.Version != before.Version {
			t.Fatalf("%s：被擋的上架改了商品 status=%s→%s version=%d→%d", c.name, before.Status, after.Status, before.Version, after.Version)
		}
	}
	if len(*events) != 0 || len(f.content.changed()) != changed {
		t.Fatalf("被擋的上架發了事件 %v 或排了篩選 job", *events)
	}

	cur := f.mustProduct(storeID, live.ID)
	if _, err := f.m.SetProductStatus(f.ct, storeID, live.ID, cur.Version, StatusActive, nil); err != nil {
		t.Fatalf("已上架商品重送上架不受運費設定影響：%v", err)
	}
	if _, err := f.m.SetProductStatus(f.ct, storeID, live.ID, cur.Version, StatusArchived, nil); err != nil {
		t.Fatalf("未設定運費時下架應照常：%v", err)
	}

	f.setNoFee(storeID, false)
	if _, err := f.m.SetProductStatus(f.ct, storeID, draft.ID, f.mustProduct(storeID, draft.ID).Version, StatusActive, nil); err != nil {
		t.Fatalf("設定運費後應可上架：%v", err)
	}
}

func isShippingFeeNotConfigured(err error) bool {
	var ae *apperr.Error
	return errors.As(err, &ae) && ae.Kind() == apperr.KindFailedPrecondition && ae.Reason == apperr.ReasonShippingFeeNotConfigured
}

func (f *productFixture) setNoFee(storeID ids.StoreID, missing bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.noFee[storeID] = missing
}
