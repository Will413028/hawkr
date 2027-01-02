//go:build integration

package seller_test

import (
	"context"
	"testing"
	"time"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func TestListLiveStoreAccountsPagesByStoreIDAndExcludesRetired(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	activeAccount, active := f.open(t)
	_, pending := f.open(t)
	must(t, f.db.InTx(ctx, func(ctx context.Context) error { return f.module.BeginDeletion(ctx, pending.StoreID) }))
	retiredAccount, retired := f.open(t)
	_, err := sellerfixture.Close(ctx, f.db, f.module, retiredAccount)
	must(t, err)
	f.now = f.now.Add(StoreRetireAfter + time.Second)
	_, err = f.module.PurgePII(ctx)
	must(t, err)
	if !f.retired(t, retired.StoreID) {
		t.Fatal("要先退場")
	}
	closedAccount, closed := f.closedStore(t)
	if f.retired(t, closed.StoreID) {
		t.Fatal("剛關店的店不該退場")
	}

	want := []StoreAccount{{StoreID: active.StoreID, AccountID: activeAccount}, {StoreID: pending.StoreID, AccountID: pending.AccountID}, {StoreID: closed.StoreID, AccountID: closedAccount}}
	var got []StoreAccount
	after, pages := ids.StoreID{}, 0
	for {
		page, err := f.module.ListLiveStoreAccounts(ctx, after, 2)
		must(t, err)
		pages++
		got = append(got, page...)
		if len(page) < 2 {
			break
		}
		after = page[len(page)-1].StoreID
	}
	if len(got) != len(want) || pages != 2 {
		t.Fatalf("得到 %v（%d 頁），預期 %v（2 頁）", got, pages, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 筆 = %v，預期 %v", i, got[i], want[i])
		}
	}
	for name, c := range map[string]struct {
		after ids.StoreID
		limit int
	}{"limit 0": {ids.StoreID{}, 0}, "limit 過大": {ids.StoreID{}, MaxLiveStoresPage + 1}} {
		if _, err := f.module.ListLiveStoreAccounts(ctx, c.after, c.limit); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：%v，預期 InvalidInput", name, err)
		}
	}
}
