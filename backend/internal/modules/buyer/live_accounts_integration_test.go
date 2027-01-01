//go:build integration

package buyer_test

import (
	"context"
	"testing"
	"time"

	. "github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestListLiveAccountsPagesByBuyerIDAndExcludesClosed(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	active := profile(t, fixture, idfixture.Account(11))
	closing := profile(t, fixture, idfixture.Account(12))
	closed := profile(t, fixture, idfixture.Account(13))
	last := profile(t, fixture, idfixture.Account(14))
	must(t, fixture.module.BeginDeletion(ctx, closing.BuyerID))
	must(t, fixture.module.CloseForDeletion(ctx, closed.BuyerID))

	want := []AccountRef{{BuyerID: active.BuyerID, AccountID: idfixture.Account(11)}, {BuyerID: closing.BuyerID, AccountID: idfixture.Account(12)}, {BuyerID: last.BuyerID, AccountID: idfixture.Account(14)}}
	var got []AccountRef
	after, pages := int64(0), 0
	for {
		page, err := fixture.module.ListLiveAccounts(ctx, after, 2)
		must(t, err)
		pages++
		got = append(got, page...)
		if len(page) < 2 {
			break
		}
		after = page[len(page)-1].BuyerID
	}
	if len(got) != len(want) || pages != 2 {
		t.Fatalf("得到 %v（%d 頁），預期 %v（2 頁）", got, pages, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 筆 = %v，預期 %v", i, got[i], want[i])
		}
	}
	if page, err := fixture.module.ListLiveAccounts(ctx, last.BuyerID, 5); err != nil || len(page) != 0 {
		t.Errorf("最後一個之後 = %v（%v），預期空", page, err)
	}
	for name, c := range map[string]struct {
		after int64
		limit int
	}{"limit 0": {0, 0}, "limit 過大": {0, MaxLiveAccountsPage + 1}, "after 為負": {-1, 1}} {
		if _, err := fixture.module.ListLiveAccounts(ctx, c.after, c.limit); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：%v，預期 InvalidInput", name, err)
		}
	}
}

func TestListLiveFollowerAccountsPagesByBuyerIDForOneStore(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	first := profile(t, fixture, idfixture.Account(21))
	closing := profile(t, fixture, idfixture.Account(22))
	other := profile(t, fixture, idfixture.Account(23))
	last := profile(t, fixture, idfixture.Account(24))
	for _, b := range []Profile{first, closing, last} {
		must(t, fixture.module.Follow(ctx, b.BuyerID, 5))
	}
	must(t, fixture.module.Follow(ctx, other.BuyerID, 6))
	must(t, fixture.module.BeginDeletion(ctx, closing.BuyerID))

	want := []AccountRef{{BuyerID: first.BuyerID, AccountID: idfixture.Account(21)}, {BuyerID: closing.BuyerID, AccountID: idfixture.Account(22)}, {BuyerID: last.BuyerID, AccountID: idfixture.Account(24)}}
	var got []AccountRef
	after, pages := int64(0), 0
	for {
		page, err := fixture.module.ListLiveFollowerAccounts(ctx, idfixture.Store(5), after, 2, fixture.now)
		must(t, err)
		pages++
		got = append(got, page...)
		if len(page) < 2 {
			break
		}
		after = page[len(page)-1].BuyerID
	}
	if len(got) != len(want) || pages != 2 {
		t.Fatalf("得到 %v（%d 頁），預期 %v（2 頁）", got, pages, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 筆 = %v，預期 %v", i, got[i], want[i])
		}
	}
	if page, err := fixture.module.ListLiveFollowerAccounts(ctx, idfixture.Store(99), idfixture.Buyer(0), 5, fixture.now); err != nil || len(page) != 0 {
		t.Errorf("沒有人追蹤的店 = %v（%v），預期空", page, err)
	}
	for name, c := range map[string]struct {
		store, after int64
		limit        int
	}{"limit 0": {idfixture.Store(5), 0, 0}, "limit 過大": {idfixture.Store(5), 0, MaxLiveAccountsPage + 1}, "after 為負": {idfixture.Store(5), -1, 1}, "店不合法": {idfixture.Store(0), 0, 1}} {
		if _, err := fixture.module.ListLiveFollowerAccounts(ctx, c.store, c.after, c.limit, fixture.now); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：%v，預期 InvalidInput", name, err)
		}
	}
}

func TestListLiveFollowerAccountsExcludesFollowersAfterTheEvent(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	early := profile(t, fixture, idfixture.Account(31))
	atEvent := profile(t, fixture, idfixture.Account(32))
	late := profile(t, fixture, idfixture.Account(33))
	eventAt := fixture.now
	fixture.now = eventAt.Add(-time.Hour)
	must(t, fixture.module.Follow(ctx, early.BuyerID, 7))
	fixture.now = eventAt
	must(t, fixture.module.Follow(ctx, atEvent.BuyerID, 7))
	fixture.now = eventAt.Add(time.Second)
	must(t, fixture.module.Follow(ctx, late.BuyerID, 7))

	got, err := fixture.module.ListLiveFollowerAccounts(ctx, idfixture.Store(7), idfixture.Buyer(0), 10, eventAt)
	must(t, err)
	want := []AccountRef{{BuyerID: early.BuyerID, AccountID: idfixture.Account(31)}, {BuyerID: atEvent.BuyerID, AccountID: idfixture.Account(32)}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("得到 %v，預期 %v", got, want)
	}
	if _, err := fixture.module.ListLiveFollowerAccounts(ctx, idfixture.Store(7), idfixture.Buyer(0), 10, time.Time{}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Errorf("零值 followedBy：%v，預期 InvalidInput", err)
	}
}
