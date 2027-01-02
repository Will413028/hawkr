//go:build integration

package seller_test

import (
	"cmp"
	"context"
	"slices"
	"testing"
	"time"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (f *fixture) stampFirstExposed(t *testing.T) int {
	t.Helper()
	n, err := f.module.StampFirstExposed(context.Background())
	must(t, err)
	return n
}

func (f *fixture) firstExposedAt(t *testing.T, storeID ids.StoreID) *time.Time {
	t.Helper()
	var at *time.Time
	must(t, f.db.Conn(context.Background()).QueryRow(context.Background(), "SELECT first_exposed_at FROM seller.stores WHERE store_id=$1", storeID).Scan(&at))
	return at
}

func (f *fixture) cardIDs(t *testing.T, idList ...ids.StoreID) []ids.StoreID {
	t.Helper()
	cards, err := f.module.StoreCards(context.Background(), idList)
	must(t, err)
	out := make([]ids.StoreID, len(cards))
	for i, c := range cards {
		out[i] = c.StoreID
	}
	return out
}

func (f *fixture) card(t *testing.T, id ids.StoreID) StoreCard {
	t.Helper()
	cards, err := f.module.StoreCards(context.Background(), []ids.StoreID{id})
	must(t, err)
	if len(cards) != 1 {
		t.Fatalf("store %s: cards=%+v", id, cards)
	}
	return cards[0]
}

func TestPublicStoreByCodeReturnsAnExposableStore(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, s := f.exposable(t)
	got, err := f.module.PublicStoreByCode(context.Background(), s.StoreCode)
	must(t, err)
	if got.StoreID != s.StoreID || got.StoreName != s.StoreName || got.LogoKey == nil {
		t.Fatalf("got=%+v", got)
	}
}

func TestPublicStoreByCodeHidesEveryStoreThatIsNotExposable(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	cases := map[string]func(t *testing.T, f *fixture) Store{
		"closed": func(t *testing.T, f *fixture) Store {
			accountID, s := f.exposable(t)
			_, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
			must(t, err)
			return s
		},
		"pending deletion": func(t *testing.T, f *fixture) Store {
			_, s := f.exposable(t)
			must(t, f.db.InTx(ctx, func(ctx context.Context) error { return f.module.BeginDeletion(ctx, s.StoreID) }))
			return s
		},
		"admin suspension": func(t *testing.T, f *fixture) Store {
			_, s := f.exposable(t)
			f.suspend(t, s.StoreID)
			return s
		},
		"governance suspension": func(t *testing.T, f *fixture) Store {
			_, s := f.exposable(t)
			ends := f.now.Add(30 * 24 * time.Hour)
			f.violate(t, s.StoreID, &ends)
			return s
		},
		"kyc not approved": func(t *testing.T, f *fixture) Store {
			accountID, s, _ := f.submitted(t)
			f.logoed(t, accountID, s)
			return s
		},
		"no kyc application": func(t *testing.T, f *fixture) Store {
			accountID, s := f.open(t)
			f.logoed(t, accountID, s)
			return s
		},
		"payment account not enabled": func(t *testing.T, f *fixture) Store {
			accountID, s := f.approvedStore(t)
			f.logoed(t, accountID, s)
			return s
		},
		"missing logo": func(t *testing.T, f *fixture) Store {
			_, s := f.approvedStore(t)
			f.setPayment(t, s.StoreID, enabledSnapshot)
			return s
		},
	}
	for name, setupCase := range cases {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			hidden := setupCase(t, f)
			_, err := f.module.PublicStoreByCode(ctx, hidden.StoreCode)
			if apperr.KindOf(err) != apperr.KindNotFound {
				t.Fatalf("PublicStoreByCode(%d) err=%v, want NotFound", hidden.StoreCode, err)
			}
			_, unknown := f.module.PublicStoreByCode(ctx, 999999999)
			if err.Error() != unknown.Error() || errsentence.Of(err) != errsentence.Of(unknown) {
				t.Fatalf("不公開（%q）與不存在（%q）的錯誤不同", err, unknown)
			}
		})
	}
}

func TestPublicStoreByCodeDoesNotAcceptTheStoreID(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, s := f.exposable(t)
	if s.StoreID == idfixture.Store(s.StoreCode) {
		t.Fatal("測試需要 store_id 與 store_code 不同值")
	}
	if _, err := f.module.PublicStoreByCode(context.Background(), 1); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("以 store_id 讀取 err=%v, want NotFound", err)
	}
	for _, bad := range []int64{0, -1} {
		if _, err := f.module.PublicStoreByCode(context.Background(), bad); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Fatalf("PublicStoreByCode(%d) err=%v, want InvalidInput", bad, err)
		}
	}
}

func TestPublicStoresSelectTheSameStoresAsExposableStores(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	_, a := f.exposable(t)
	accountID, closed := f.exposable(t)
	_, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	_, b := f.exposable(t)
	_, unfinished := f.open(t)
	idList := []ids.StoreID{b.StoreID, closed.StoreID, idfixture.Store(999999), unfinished.StoreID, a.StoreID, b.StoreID}
	public, err := f.module.PublicStores(ctx, idList)
	must(t, err)
	got := make([]ids.StoreID, len(public))
	for i, s := range public {
		got[i] = s.StoreID
	}
	if want := f.exposed(t, idList...); !slices.Equal(got, want) || !slices.Equal(got, []ids.StoreID{b.StoreID, a.StoreID}) {
		t.Fatalf("PublicStores=%v ExposableStores=%v", got, want)
	}
	if public[0].AccountID == idfixture.Account(0) {
		t.Fatalf("PublicStores 要帶擁有者帳號（追蹤檢查自己的店用）：%+v", public[0])
	}
}

func TestStoreCardsReturnEveryEverExposedStoreWithItsStatus(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	_, open := f.exposable(t)
	_, suspended := f.exposable(t)
	_, deleting := f.exposable(t)
	closer, closed := f.exposable(t)
	_, rejected := f.exposable(t)
	f.stampFirstExposed(t)
	f.suspend(t, suspended.StoreID)
	must(t, f.db.InTx(ctx, func(ctx context.Context) error { return f.module.BeginDeletion(ctx, deleting.StoreID) }))
	_, err := sellerfixture.Close(ctx, f.db, f.module, closer)
	must(t, err)
	f.now = f.now.Add(time.Hour)
	f.setPayment(t, rejected.StoreID, rejectedSnapshot)
	for name, c := range map[string]struct {
		store  Store
		status CardStatus
	}{
		"open": {open, CardOpen}, "suspended": {suspended, CardPaused}, "pending deletion": {deleting, CardPaused},
		"closed": {closed, CardClosed}, "payment account rejected later": {rejected, CardPaused},
	} {
		got := f.card(t, c.store.StoreID)
		if c.store.Address == nil || got.RegionCode == nil || got.AdministrativeArea == nil || got.Locality == nil ||
			*got.RegionCode != c.store.Address.RegionCode || *got.AdministrativeArea != c.store.Address.AdministrativeArea || *got.Locality != c.store.Address.Locality {
			t.Errorf("%s: card location=%v %v %v, want the store's %+v", name, got.RegionCode, got.AdministrativeArea, got.Locality, c.store.Address)
		}
		if got.Status != c.status || got.StoreCode != c.store.StoreCode || got.Name == nil || *got.Name != c.store.StoreName {
			t.Errorf("%s: card=%+v, want status %s with the store's name and code", name, got, c.status)
		}
	}
	if got := f.card(t, open.StoreID); got.LogoKey == nil {
		t.Errorf("營業中的店有 logo：%+v", got)
	}
	if got := f.card(t, closed.StoreID); got.LogoKey != nil || got.CoverKey != nil {
		t.Errorf("關閉的店沒有目前的 logo 與封面：%+v", got)
	}
}

func TestStoreCardsHaveNoTownOrNameAfterThePersonalDataIsPurged(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	closer, s := f.exposable(t)
	f.stampFirstExposed(t)
	if before := f.card(t, s.StoreID); before.Locality == nil || before.Name == nil {
		t.Fatalf("清除之前卡片有所在地與店名：%+v", before)
	}
	_, err := sellerfixture.Close(ctx, f.db, f.module, closer)
	must(t, err)
	f.now = f.now.Add(retention.Period(retention.StoreClosure) + time.Second)
	n, err := f.module.PurgePII(ctx)
	must(t, err)
	if n != 1 {
		t.Fatalf("purged=%d", n)
	}
	got := f.card(t, s.StoreID)
	if got.RegionCode != nil || got.AdministrativeArea != nil || got.Locality != nil || got.Name != nil || got.Status != CardClosed {
		t.Fatalf("清除之後的卡片：%+v", got)
	}
}

func TestStoreCardsCoverTheStampLag(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, exposable := f.exposable(t)
	_, stamped := f.exposable(t)
	_, lagging := f.exposable(t)
	f.stampFirstExposed(t)
	_, err := f.db.Conn(context.Background()).Exec(context.Background(), "UPDATE seller.stores SET first_exposed_at = NULL WHERE store_id = $1", lagging.StoreID)
	must(t, err)
	if f.firstExposedAt(t, lagging.StoreID) != nil {
		t.Fatal("測試需要一間還沒被記下的店")
	}
	if got := f.card(t, lagging.StoreID); got.Status != CardOpen {
		t.Fatalf("job 還沒追上的可曝光店 card=%+v, want OPEN", got)
	}
	facts, err := f.module.StoreFacts(context.Background(), lagging.StoreID)
	must(t, err)
	if !facts.FirstExposed || facts.Suspended {
		t.Fatalf("stamp lag facts=%+v，應有公開卡且未停權", facts)
	}
	f.suspend(t, lagging.StoreID)
	if got := f.cardIDs(t, lagging.StoreID); len(got) != 0 {
		t.Fatalf("沒被記下的店被停權之後不該有卡片：%v", got)
	}
	facts, err = f.module.StoreFacts(context.Background(), lagging.StoreID)
	must(t, err)
	if facts.FirstExposed || !facts.Suspended {
		t.Fatalf("stamp lag 結束後 facts=%+v，應沒有公開卡且已停權", facts)
	}
	f.suspend(t, stamped.StoreID)
	if got := f.card(t, stamped.StoreID); got.Status != CardPaused {
		t.Fatalf("已記下時間的店被停權 card=%+v, want PAUSED", got)
	}
	_, direct := f.open(t)
	_, err = f.db.Conn(context.Background()).Exec(context.Background(), "UPDATE seller.stores SET first_exposed_at = $2 WHERE store_id = $1", direct.StoreID, f.now)
	must(t, err)
	if got := f.card(t, direct.StoreID); got.Status != CardPaused {
		t.Fatalf("有時間但不可曝光的店 card=%+v, want PAUSED", got)
	}
	_ = exposable
}

func TestFirstExposedAtIsStampedWhenTheStoreBecomesExposableAndNeverOverwritten(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, first := f.exposable(t)
	_, unfinished := f.open(t)
	accountID, pending := f.approvedStore(t)
	firstAt := f.now
	f.stampFirstExposed(t)
	if at := f.firstExposedAt(t, first.StoreID); at == nil || !at.Equal(firstAt) {
		t.Fatalf("first=%v, want %v", at, firstAt)
	}
	for name, id := range map[string]ids.StoreID{"unfinished": unfinished.StoreID, "payment account pending": pending.StoreID} {
		if f.firstExposedAt(t, id) != nil {
			t.Errorf("%s 不可曝光，不該有時間", name)
		}
	}
	f.now = f.now.Add(time.Hour)
	f.setPayment(t, pending.StoreID, enabledSnapshot)
	if at := f.firstExposedAt(t, pending.StoreID); at != nil {
		t.Fatalf("收款帳戶啟用但還沒有 logo，不該有時間：%v", at)
	}
	f.logoed(t, accountID, pending)
	secondAt := f.now
	f.stampFirstExposed(t)
	if at := f.firstExposedAt(t, pending.StoreID); at == nil || !at.Equal(secondAt) {
		t.Fatalf("pending=%v, want %v", at, secondAt)
	}
	f.now = f.now.Add(time.Hour)
	f.stampFirstExposed(t)
	if at := f.firstExposedAt(t, first.StoreID); at == nil || !at.Equal(firstAt) {
		t.Fatalf("已有的時間被覆寫：%v, want %v", at, firstAt)
	}
}

func TestStoreCardsOmitStoresThatWereNeverExposed(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	_, approved := f.exposable(t)
	_, noApplication := f.open(t)
	_, inReview, _ := f.submitted(t)
	_, rejected, sub := f.submitted(t)
	_, err := f.module.RejectKYC(ctx, RejectKYCInput{ApplicationID: sub.ID, ExpectedVersion: sub.Version, AdminID: idfixture.Admin(9), Issues: anIssue(), Reason: "證件模糊"})
	must(t, err)
	_, approvedPending := f.approvedStore(t)
	f.stampFirstExposed(t)
	storeIDs := []ids.StoreID{noApplication.StoreID, inReview.StoreID, rejected.StoreID, approvedPending.StoreID, approved.StoreID}
	if got := f.cardIDs(t, storeIDs...); !slices.Equal(got, []ids.StoreID{approved.StoreID}) {
		t.Fatalf("cards=%v, want only the exposed store %s", got, approved.StoreID)
	}
	_, other := f.exposable(t)
	if got := f.cardIDs(t, other.StoreID, idfixture.Store(999999), approved.StoreID, other.StoreID); !slices.Equal(got, []ids.StoreID{other.StoreID, approved.StoreID}) {
		t.Fatalf("cards=%v, want [%s %s]", got, other.StoreID, approved.StoreID)
	}
}

func TestStoreCardHasNoNameAfterThePIIPurge(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	accountID, s := f.exposable(t)
	f.stampFirstExposed(t)
	_, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	if got := f.card(t, s.StoreID); got.Name == nil {
		t.Fatalf("清除之前應該有店名：%+v", got)
	}
	f.now = f.now.Add(retention.Period(retention.StoreClosure) + time.Second)
	if _, err := f.module.PurgePII(ctx); err != nil {
		t.Fatal(err)
	}
	if got := f.card(t, s.StoreID); got.Name != nil || got.Status != CardClosed {
		t.Fatalf("card=%+v, want closed without a name", got)
	}
}

func TestStoreCardsValidateTheBatch(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	if got, err := f.module.StoreCards(ctx, nil); err != nil || len(got) != 0 {
		t.Fatalf("empty batch: %v %v", got, err)
	}
	for name, idList := range map[string][]ids.StoreID{"non-positive": {idfixture.Store(1), ids.StoreID{}}, "too many": make([]ids.StoreID, MaxBatchSize+1)} {
		for i := range idList {
			if name == "too many" {
				idList[i] = idfixture.Store(int64(i + 1))
			}
		}
		if _, err := f.module.StoreCards(ctx, idList); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s: err=%v, want InvalidInput", name, err)
		}
	}
}

func TestAnOpenCardIsExactlyAnExposableStore(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	_, open := f.exposable(t)
	_, rejected := f.exposable(t)
	f.stampFirstExposed(t)
	f.now = f.now.Add(time.Hour)
	f.setPayment(t, rejected.StoreID, rejectedSnapshot)
	if got := f.card(t, rejected.StoreID); got.Status != CardPaused || got.Name == nil {
		t.Fatalf("收款帳戶被停用的店 card=%+v, want PAUSED", got)
	}
	_, unfinished := f.approvedStore(t)
	for _, c := range []struct {
		store  Store
		status CardStatus
	}{{open, CardOpen}, {rejected, CardPaused}} {
		card := f.card(t, c.store.StoreID)
		_, byCodeErr := f.module.PublicStoreByCode(ctx, c.store.StoreCode)
		public, err := f.module.PublicStores(ctx, []ids.StoreID{c.store.StoreID})
		must(t, err)
		if card.Status != c.status || (card.Status == CardOpen) != (byCodeErr == nil) || (card.Status == CardOpen) != (len(public) == 1) {
			t.Errorf("store %s: card=%s byCodeErr=%v followable=%d, want status %s", c.store.StoreID, card.Status, byCodeErr, len(public), c.status)
		}
	}
	if got := f.cardIDs(t, unfinished.StoreID); len(got) != 0 {
		t.Errorf("從沒公開過的店沒有卡片：%v", got)
	}
}

func (f *fixture) listPublic(t *testing.T, size int32, after *PublicStoreCursor) PublicStorePage {
	t.Helper()
	page, err := f.module.ListPublicStores(context.Background(), ListPublicStoresInput{PageSize: size, After: after})
	must(t, err)
	return page
}

func (f *fixture) listAllPublic(t *testing.T, size int32) []ids.StoreID {
	t.Helper()
	var storeIDs []ids.StoreID
	var after *PublicStoreCursor
	for range 100 {
		page := f.listPublic(t, size, after)
		if limit := cmp.Or(size, 100); int32(len(page.Items)) > limit {
			t.Fatalf("page of %d items exceeds page size %d", len(page.Items), limit)
		}
		for _, s := range page.Items {
			storeIDs = append(storeIDs, s.StoreID)
		}
		if page.Next == nil {
			return storeIDs
		}
		if after != nil && cmp.Or(page.Next.CreatedAt.Compare(after.CreatedAt), page.Next.StoreID.Compare(after.StoreID)) <= 0 {
			t.Fatalf("next cursor %+v does not advance past %+v", page.Next, after)
		}
		after = page.Next
	}
	t.Fatal("paging did not terminate")
	return nil
}

func (f *fixture) hiddenWorld(t *testing.T) (visible, hidden []ids.StoreID) {
	t.Helper()
	ctx := context.Background()
	_, a := f.exposable(t)
	closer, closed := f.exposable(t)
	_, err := sellerfixture.Close(ctx, f.db, f.module, closer)
	must(t, err)
	_, deleting := f.exposable(t)
	must(t, f.db.InTx(ctx, func(ctx context.Context) error { return f.module.BeginDeletion(ctx, deleting.StoreID) }))
	_, b := f.exposable(t)
	_, suspended := f.exposable(t)
	_, c := f.exposable(t)
	f.suspend(t, suspended.StoreID)
	accountID, notApproved, _ := f.submitted(t)
	f.logoed(t, accountID, notApproved)
	_, unfinished := f.open(t)
	return []ids.StoreID{a.StoreID, b.StoreID, c.StoreID}, []ids.StoreID{closed.StoreID, deleting.StoreID, suspended.StoreID, notApproved.StoreID, unfinished.StoreID}
}

func TestListPublicStoresReturnsOnlyExposableStoresInCreationOrder(t *testing.T) {
	t.Parallel()
	f := setup(t)
	visible, hidden := f.hiddenWorld(t)
	for _, size := range []int32{0, 1, 2, 3, 100} {
		got := f.listAllPublic(t, size)
		if !slices.Equal(got, visible) {
			t.Fatalf("page_size %d：ListPublicStores=%v, want %v（不可曝光的 %v 不得出現）", size, got, visible, hidden)
		}
	}
	all := slices.Concat(visible, hidden)
	if want := f.exposed(t, all...); !slices.Equal(want, visible) {
		t.Fatalf("ExposableStores=%v, want %v", want, visible)
	}
}

func TestListPublicStoresPagesAreFullWhenHiddenStoresSitBetweenVisibleOnes(t *testing.T) {
	t.Parallel()
	f := setup(t)
	visible, _ := f.hiddenWorld(t)
	first := f.listPublic(t, 2, nil)
	if len(first.Items) != 2 || first.Next == nil || first.Items[0].StoreID != visible[0] || first.Items[1].StoreID != visible[1] {
		t.Fatalf("first page=%+v, want %v", first, visible[:2])
	}
	second := f.listPublic(t, 2, first.Next)
	if len(second.Items) != 1 || second.Items[0].StoreID != visible[2] || second.Next != nil {
		t.Fatalf("second page=%+v", second)
	}
	exact := f.listPublic(t, 3, nil)
	if len(exact.Items) != 3 || exact.Next != nil {
		t.Fatalf("page_size 等於可曝光的店數時沒有下一頁：%+v", exact)
	}
}

func TestListPublicStoresPagesOverOnlyExposableStores(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	_, a := f.exposable(t)
	must(t, func() error {
		_, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO identity.accounts (id, email) SELECT gen_random_uuid(), 'filler-' || g || '@example.test' FROM generate_series(1, 250) g`)
		return err
	}())
	_, err := f.db.Conn(ctx).Exec(ctx, `
		INSERT INTO seller.stores (store_id, store_code, account_id, store_name, currency, created_at, updated_at)
		SELECT uuidv7(), 3000000000 + row_number() OVER (ORDER BY id), id, 'filler', 'TWD', $1, $1 FROM identity.accounts WHERE email LIKE 'filler-%'`, f.now)
	must(t, err)
	_, b := f.exposable(t)
	first := f.listPublic(t, 1, nil)
	if len(first.Items) != 1 || first.Items[0].StoreID != a.StoreID || first.Next == nil || first.Next.StoreID != a.StoreID {
		t.Fatalf("first=%+v", first)
	}
	second := f.listPublic(t, 1, first.Next)
	if len(second.Items) != 1 || second.Items[0].StoreID != b.StoreID || second.Next != nil {
		t.Fatalf("不可曝光的店不是候選，不影響頁數：%+v", second)
	}
}

func TestListPublicStoresFillsEveryPageBecauseTheRuleFiltersInSQL(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	_, a := f.exposable(t)
	_, b := f.exposable(t)
	_, c := f.exposable(t)
	_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.stores SET status='CLOSING' WHERE store_id=$1", b.StoreID)
	must(t, err)
	if len(f.exposed(t, b.StoreID)) != 0 {
		t.Fatal("測試前提：b 現在不可曝光")
	}
	first := f.listPublic(t, 1, nil)
	if len(first.Items) != 1 || first.Items[0].StoreID != a.StoreID || first.Next == nil || first.Next.StoreID != a.StoreID {
		t.Fatalf("first=%+v", first)
	}
	second := f.listPublic(t, 1, first.Next)
	if len(second.Items) != 1 || second.Items[0].StoreID != c.StoreID || second.Next != nil {
		t.Fatalf("second=%+v", second)
	}
	alone := f.listPublic(t, 1, &PublicStoreCursor{CreatedAt: first.Next.CreatedAt, StoreID: a.StoreID})
	if len(alone.Items) != 1 || alone.Items[0].StoreID != c.StoreID {
		t.Fatalf("游標之後的下一個可曝光店要直接在這一頁：%+v", alone)
	}
	if got := f.listAllPublic(t, 1); !slices.Equal(got, []ids.StoreID{a.StoreID, c.StoreID}) {
		t.Fatalf("listAll=%v", got)
	}
}

func TestListPublicStoresShowsAStoreAgainOnceItIsExposableAgain(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	_, a := f.exposable(t)
	_, b := f.exposable(t)
	m := f.suspend(t, b.StoreID)
	if got := f.listAllPublic(t, 10); !slices.Equal(got, []ids.StoreID{a.StoreID}) {
		t.Fatalf("停權的店不列出：%v", got)
	}
	f.now = f.now.Add(time.Hour)
	_, err := f.lift(ctx, m)
	must(t, err)
	if got := f.listAllPublic(t, 10); !slices.Equal(got, []ids.StoreID{a.StoreID, b.StoreID}) {
		t.Fatalf("恢復之後要重新列出：%v", got)
	}
}

func TestListPublicStoresFollowsExposureChangesBetweenPagesWithoutRepeating(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, a := f.exposable(t)
	_, b := f.exposable(t)
	_, c := f.exposable(t)
	first := f.listPublic(t, 1, nil)
	if len(first.Items) != 1 || first.Items[0].StoreID != a.StoreID {
		t.Fatalf("first=%+v", first)
	}
	_, d := f.exposable(t)
	f.suspend(t, b.StoreID)
	var got []ids.StoreID
	for after := first.Next; ; {
		page := f.listPublic(t, 1, after)
		for _, s := range page.Items {
			got = append(got, s.StoreID)
		}
		if page.Next == nil {
			break
		}
		after = page.Next
	}
	if want := []ids.StoreID{c.StoreID, d.StoreID}; !slices.Equal(got, want) {
		t.Fatalf("got=%v, want %v", got, want)
	}
}

func TestListPublicStoresWithNoExposableStoreIsEmpty(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.open(t)
	page := f.listPublic(t, 10, nil)
	if len(page.Items) != 0 || page.Next != nil {
		t.Fatalf("page=%+v", page)
	}
}

func TestListPublicStoresValidatesPaging(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	f.exposable(t)
	for name, in := range map[string]ListPublicStoresInput{
		"negative page size":  {PageSize: -1},
		"zero cursor":         {After: &PublicStoreCursor{}},
		"cursor without time": {After: &PublicStoreCursor{StoreID: idfixture.Store(1)}},
	} {
		if _, err := f.module.ListPublicStores(ctx, in); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：err=%v, want InvalidInput", name, err)
		}
	}
	page, err := f.module.ListPublicStores(ctx, ListPublicStoresInput{PageSize: 5000})
	must(t, err)
	if len(page.Items) != 1 {
		t.Fatalf("超過上限以上限計：%+v", page)
	}
}

func TestPublicUpdateTimeMovesOnlyWhenPublicContentChanges(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	accountID, a := f.exposable(t)
	updateTime := func() time.Time {
		t.Helper()
		s, err := f.module.PublicStoreByCode(ctx, a.StoreCode)
		must(t, err)
		return s.UpdateTime
	}
	save := func(in UpdateProfileInput) {
		t.Helper()
		cur, err := f.module.Store(ctx, a.StoreID)
		must(t, err)
		in.StoreID, in.ExpectedVersion, in.UploaderID = a.StoreID, cur.Version, accountID
		_, err = f.module.UpdateProfile(ctx, in, nil)
		must(t, err)
	}
	str := func(v string) *string { return &v }
	start := updateTime()
	f.now = f.now.Add(time.Hour)
	save(UpdateProfileInput{ContactName: str("李大華"), ContactMobile: str("0987654321"), SupportEmail: str("other@example.com")})
	if row := f.storeRow(t, a.StoreID); !row.UpdatedAt.Equal(f.now) {
		t.Fatalf("測試前提：聯絡資料要真的寫入，updated_at=%v want %v", row.UpdatedAt, f.now)
	}
	if got := updateTime(); !got.Equal(start) {
		t.Fatalf("非公開欄位改變不動 update_time：%v -> %v", start, got)
	}
	f.now = f.now.Add(time.Hour)
	save(UpdateProfileInput{})
	if got := updateTime(); !got.Equal(start) {
		t.Fatalf("內容沒變的儲存不動 update_time：%v -> %v", start, got)
	}
	f.now = f.now.Add(time.Hour)
	m := f.suspend(t, a.StoreID)
	f.now = f.now.Add(time.Hour)
	_, err := f.lift(ctx, m)
	must(t, err)
	if got := updateTime(); !got.Equal(start) {
		t.Fatalf("停權與恢復不動 update_time：%v -> %v", start, got)
	}
	f.now = f.now.Add(time.Hour)
	save(UpdateProfileInput{Description: str("新的介紹")})
	if got := updateTime(); !got.Equal(f.now) {
		t.Fatalf("公開欄位改變要把 update_time 前進到 %v，got %v", f.now, got)
	}
	f.now = f.now.Add(time.Hour)
	save(UpdateProfileInput{CoverToken: f.logoToken(t, accountID)})
	if got := updateTime(); !got.Equal(f.now) {
		t.Fatalf("換封面要把 update_time 前進到 %v，got %v", f.now, got)
	}
}

func TestPublicStoreUpdateTimeIsTheLastPublicEditOrTheCreation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	_, plain := f.exposable(t)
	var createdAt time.Time
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT created_at FROM seller.stores WHERE store_id=$1", plain.StoreID).Scan(&createdAt))
	for name, c := range map[string]struct {
		publicUpdatedAt *time.Time
		want            time.Time
	}{
		"edited after creation": {ptr(createdAt.Add(time.Hour)), createdAt.Add(time.Hour)},
		"never edited":          {nil, createdAt},
	} {
		_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.stores SET public_updated_at=$2 WHERE store_id=$1", plain.StoreID, c.publicUpdatedAt)
		must(t, err)
		byCode, err := f.module.PublicStoreByCode(ctx, plain.StoreCode)
		must(t, err)
		page := f.listPublic(t, 1000, nil)
		var listed *PublicStore
		for i := range page.Items {
			if page.Items[i].StoreID == plain.StoreID {
				listed = &page.Items[i]
			}
		}
		if !byCode.UpdateTime.Equal(c.want) || listed == nil || !listed.UpdateTime.Equal(c.want) {
			t.Errorf("%s：GetStore %v、ListStores %v，want %v", name, byCode.UpdateTime, listed, c.want)
		}
	}
}

func TestStoreCardsAndStoreFactsAgreeOnTheSameStores(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	_, rejected := f.exposable(t)
	visible, hidden := f.hiddenWorld(t)
	f.stampFirstExposed(t)
	f.now = f.now.Add(time.Hour)
	f.setPayment(t, rejected.StoreID, rejectedSnapshot)
	idList := slices.Concat(visible, hidden, []ids.StoreID{rejected.StoreID})
	stores, err := f.module.StoresByIDs(ctx, idList)
	must(t, err)
	if len(stores) != len(idList) {
		t.Fatalf("stores=%d, want %d", len(stores), len(idList))
	}
	exposed := f.exposed(t, idList...)
	cards, err := f.module.StoreCards(ctx, idList)
	must(t, err)
	missingID := idfixture.Store(9_999_999_999)
	factsByID := make(map[ids.StoreID]StoreFacts, len(idList)+1)
	for _, id := range append(slices.Clone(idList), missingID) {
		facts, err := f.module.StoreFacts(ctx, id)
		must(t, err)
		factsByID[id] = facts
	}
	if factsByID[missingID] != (StoreFacts{StoreID: missingID}) {
		t.Fatalf("missing store facts=%+v", factsByID[missingID])
	}
	byID := make(map[ids.StoreID]StoreCard, len(cards))
	for _, c := range cards {
		byID[c.StoreID] = c
	}
	var withCard, withoutCard int
	for _, st := range stores {
		card, hasCard := byID[st.StoreID]
		facts := factsByID[st.StoreID]
		exposable := slices.Contains(exposed, st.StoreID)
		if exposable != (hasCard && card.Status == CardOpen) {
			t.Errorf("store %s：Exposable=%v，card=%+v（有卡片 %v）", st.StoreID, exposable, card, hasCard)
		}
		if !facts.Exists || facts.Closed != (st.Status == Closed) || facts.Suspended != st.Suspended() || facts.Closing != !st.Conditions.NotClosing || facts.FirstExposed != hasCard {
			t.Errorf("store %s：facts=%+v，store=%+v card=%v", st.StoreID, facts, st, hasCard)
		}
		if hasCard {
			withCard++
		} else {
			withoutCard++
		}
	}
	if withCard == 0 || withoutCard == 0 {
		t.Fatalf("測試要同時涵蓋有卡片（%d）與沒有卡片（%d）的店", withCard, withoutCard)
	}
	facts, err := f.module.StoreFacts(ctx, visible[0])
	must(t, err)
	if !facts.Exists || !facts.FirstExposed || facts.Suspended {
		t.Fatalf("single store facts=%+v", facts)
	}
}

func TestStoreFactsReportsPendingDeletion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	accountID, st := f.open(t)
	f.beginDeletion(t, accountID, st.StoreID)
	facts, err := f.module.StoreFacts(ctx, st.StoreID)
	must(t, err)
	if !facts.Exists || !facts.Closing || facts.Suspended {
		t.Fatalf("pending-deletion store facts = %+v", facts)
	}
}

func TestStoreFactsUsesPublicCardDuringExposureStampLag(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	_, st := f.exposable(t)
	_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.stores SET first_exposed_at = NULL WHERE store_id = $1", st.StoreID)
	must(t, err)
	facts, err := f.module.StoreFacts(ctx, st.StoreID)
	must(t, err)
	cards, err := f.module.StoreCards(ctx, []ids.StoreID{st.StoreID})
	must(t, err)
	if !facts.Exists || !facts.FirstExposed || len(cards) != 1 || cards[0].StoreID != st.StoreID {
		t.Fatalf("unstamped exposable store facts=%+v cards=%+v", facts, cards)
	}
}

func TestListPublicStoresFollowsCreationTimeEvenWhenTheLaterIDWasCreatedEarlier(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, smallerID := f.exposable(t)
	base := f.now
	f.now = base.Add(-48 * time.Hour)
	_, largerID := f.exposable(t)
	f.now = base
	if largerID.StoreID.Compare(smallerID.StoreID) <= 0 || !largerID.CreatedAt.Before(smallerID.CreatedAt) {
		t.Fatalf("測試前提：建立時間與 ID 順序相反：%+v %+v", smallerID, largerID)
	}
	if got := f.listAllPublic(t, 1); !slices.Equal(got, []ids.StoreID{largerID.StoreID, smallerID.StoreID}) {
		t.Fatalf("公開店家依建立時間由舊到新：%v", got)
	}
}
