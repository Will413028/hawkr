//go:build integration

package moderation

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

var (
	authorityRegistrar = idfixture.Admin(31)
	authorityCompleter = idfixture.Admin(32)
)

func (f *fixture) orderIn(kind AuthorityOrderKind, targets ...AuthorityTargetInput) CreateAuthorityOrderInput {
	return CreateAuthorityOrderInput{
		AdminID: authorityRegistrar, Action: "/test/CreateAuthorityOrder", Agency: "臺北市政府衛生局", DocumentNo: "北市衛食字第1150000001號", ReceivedAt: f.now, Kind: kind,
		Summary: "請提供該店家的登記資料", Targets: targets,
	}
}

func (f *fixture) createOrder(t *testing.T, in CreateAuthorityOrderInput) AdminAuthorityOrder {
	t.Helper()
	r, err := f.module.CreateAuthorityOrder(context.Background(), in)
	must(t, err)
	return r.Order
}

func (f *fixture) holdOrder(t *testing.T, accountID ids.AccountID) AdminAuthorityOrder {
	t.Helper()
	return f.createOrder(t, f.orderIn(AuthorityDataRequest, AuthorityTargetInput{AccountID: accountID}))
}

func (f *fixture) orderOf(t *testing.T, id ids.AuthorityOrderID) AdminAuthorityOrder {
	t.Helper()
	o, err := f.module.AuthorityOrder(context.Background(), id)
	must(t, err)
	return o
}

func (f *fixture) notifyAll(o AdminAuthorityOrder) []TargetNoticeInput {
	at := f.now
	out := make([]TargetNoticeInput, len(o.Targets))
	for i := range o.Targets {
		out[i] = TargetNoticeInput{Position: i, Notice: AuthorityNoticeInput{Kind: AuthorityNoticeNotified, NotifiedAt: &at, Note: "電話告知"}}
	}
	return out
}

func (f *fixture) completeOrder(o AdminAuthorityOrder, provide *time.Time, notices []TargetNoticeInput) (AdminAuthorityOrder, error) {
	return f.module.CompleteAuthorityOrder(context.Background(), CompleteAuthorityOrderInput{
		ID: o.ID, AdminID: authorityCompleter, Action: "/test/CompleteAuthorityOrder", ExpectedVersion: o.Version, ResolutionSummary: "已於期限內回覆機關", ProvideTime: provide, TargetNotices: notices,
	})
}

func (f *fixture) closedStore(t *testing.T) (ids.AccountID, seller.Store) {
	t.Helper()
	accountID, s := f.open(t)
	_, err := sellerfixture.Close(context.Background(), f.db, f.seller, accountID)
	must(t, err)
	return accountID, s
}

func wantInvalid(t *testing.T, err error, field, sentence string) {
	t.Helper()
	wantKind(t, err, apperr.KindInvalidInput)
	if got := invalidFields(t, err); !slices.Contains(got, field) {
		t.Fatalf("要指到欄位 %s：%v", field, got)
	}
	if !strings.Contains(errsentence.Of(err), sentence) {
		t.Fatalf("訊息要含 %q：%v（%q）", sentence, err, errsentence.Of(err))
	}
}

func TestCreateAuthorityOrderDefaultsAndCoverage(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	accountID, s := f.open(t)
	buyer := f.account(t)
	for kind, want := range map[AuthorityOrderKind]time.Duration{
		AuthorityRestrictProduct: 48 * time.Hour, AuthoritySuspendAccount: 48 * time.Hour, AuthorityDataRequest: 72 * time.Hour, AuthorityOther: 72 * time.Hour,
	} {
		o := f.createOrder(t, f.orderIn(kind, AuthorityTargetInput{AccountID: accountID}))
		if !o.DueAt.Equal(f.now.Add(want)) || !o.HoldUntil.Equal(f.now.Add(4416*time.Hour)) || o.Version != 1 || !o.Open() || !o.HoldActive {
			t.Errorf("%s：due=%v hold=%v version=%d", kind, o.DueAt, o.HoldUntil, o.Version)
		}
		if len(o.Availability.Complete) != 0 {
			t.Errorf("%s：新來函要能完成", kind)
		}
	}
	o := f.createOrder(t, f.orderIn(AuthorityRestrictProduct,
		AuthorityTargetInput{AccountID: accountID, StoreID: &s.StoreID, ProductIDs: []string{" 00000000-0000-4000-8000-000000000001 ", "00000000-0000-4000-8000-000000000001", "", "00000000-0000-4000-8000-000000000002"}},
		AuthorityTargetInput{AccountID: buyer}))
	if len(o.Targets) != 2 {
		t.Fatalf("targets=%+v", o.Targets)
	}
	first, second := o.Targets[0], o.Targets[1]
	if !slices.Equal(first.ProductIDs, []string{"00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000002"}) || len(first.Stores) != 1 || first.Stores[0].Coverage != CoverageHeld || first.NoSellerData {
		t.Fatalf("第一個對象：%+v", first)
	}
	if !second.NoSellerData || len(second.Stores) != 0 {
		t.Fatalf("沒有店家的帳號要標 no_seller_data：%+v", second)
	}
	if got := f.orderOf(t, o.ID); len(got.Targets) != 2 || got.HoldExtensions != nil {
		t.Fatalf("讀回：%+v", got)
	}
}

func TestCreateAuthorityOrderRejectsBadInput(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	accountID, s := f.open(t)
	otherAccount, other := f.open(t)
	_ = otherAccount
	in := func(mutate func(*CreateAuthorityOrderInput)) error {
		i := f.orderIn(AuthorityDataRequest, AuthorityTargetInput{AccountID: accountID})
		mutate(&i)
		_, err := f.module.CreateAuthorityOrder(context.Background(), i)
		return err
	}
	long := strings.Repeat("字", 101)
	wantInvalid(t, in(func(i *CreateAuthorityOrderInput) { i.Agency = " " }), "Agency", "機關名稱必須是 1 到 100 字")
	wantInvalid(t, in(func(i *CreateAuthorityOrderInput) { i.DocumentNo = long }), "DocumentNo", "文號必須是 1 到 100 字")
	wantInvalid(t, in(func(i *CreateAuthorityOrderInput) { i.Summary = "" }), "Summary", "內容摘要必須是 1 到 4000 字")
	wantInvalid(t, in(func(i *CreateAuthorityOrderInput) { i.Kind = "" }), "Kind", "請選擇來函的種類")
	wantInvalid(t, in(func(i *CreateAuthorityOrderInput) { i.ReceivedAt = f.now.Add(time.Second) }), "ReceivedAt", "收文時間不能晚於現在，也不能早於 1 年前")
	wantInvalid(t, in(func(i *CreateAuthorityOrderInput) { i.ReceivedAt = f.now.Add(-366 * 24 * time.Hour) }), "ReceivedAt", "收文時間不能晚於現在")
	tooSoon, tooLate := f.now.Add(30*time.Minute), f.now.Add(31*24*time.Hour)
	wantInvalid(t, in(func(i *CreateAuthorityOrderInput) { i.DueAt = &tooSoon }), "DueAt", "期限要在收文後 1 小時到 30 天之間")
	wantInvalid(t, in(func(i *CreateAuthorityOrderInput) { i.DueAt = &tooLate }), "DueAt", "期限要在收文後 1 小時到 30 天之間")
	wantInvalid(t, in(func(i *CreateAuthorityOrderInput) { i.Targets = nil }), "Targets", "指名的對象要有 1 到 20 個")
	many := make([]AuthorityTargetInput, 21)
	for i := range many {
		many[i] = AuthorityTargetInput{AccountID: idfixture.Account(int64(i + 1))}
	}
	wantInvalid(t, in(func(i *CreateAuthorityOrderInput) { i.Targets = many }), "Targets", "指名的對象要有 1 到 20 個")
	products := make([]string, 51)
	for i := range products {
		products[i] = uuid.NewV7().String()
	}
	wantInvalid(t, in(func(i *CreateAuthorityOrderInput) { i.Targets[0].ProductIDs = products }), "Targets[0].ProductIDs", "每個對象的商品最多 50 個")
	wantInvalid(t, in(func(i *CreateAuthorityOrderInput) { i.Targets[0].ProductIDs = []string{"not-a-uuid"} }), "Targets[0].ProductIDs", "商品 ID 必須是有效的 UUID")
	wantInvalid(t, in(func(i *CreateAuthorityOrderInput) { i.Targets[0].AccountID = idfixture.Account(999_999) }), "Targets[0].AccountID", "找不到這個帳號")
	wantInvalid(t, in(func(i *CreateAuthorityOrderInput) { i.Targets[0].StoreID = &other.StoreID }), "Targets[0].StoreID", "這個店家不屬於這個帳號")
	missing := idfixture.Store(987_654)
	wantInvalid(t, in(func(i *CreateAuthorityOrderInput) { i.Targets[0].StoreID = &missing }), "Targets[0].StoreID", "這個店家不屬於這個帳號")
	wantInvalid(t, in(func(i *CreateAuthorityOrderInput) { i.Targets = append(i.Targets, i.Targets[0]) }), "Targets[1].AccountID", "同一個帳號或店家重複了")
	overlap := "這個帳號已經整個列為對象，不用再列它的店家。"
	wantInvalid(t, in(func(i *CreateAuthorityOrderInput) {
		i.Targets = append(i.Targets, AuthorityTargetInput{AccountID: accountID, StoreID: &s.StoreID})
	}), "Targets[1].StoreID", overlap)
	wantInvalid(t, in(func(i *CreateAuthorityOrderInput) {
		i.Targets = []AuthorityTargetInput{{AccountID: accountID, StoreID: &s.StoreID}, {AccountID: accountID}}
	}), "Targets[0].StoreID", overlap)
	if f.countRows(t, "SELECT count(*) FROM moderation.authority_orders") != 0 {
		t.Fatal("被拒絕的登記什麼都沒有寫")
	}
}

func TestCreateAuthorityOrderRequestIDIsScopedToTheAdmin(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, _ := f.open(t)
	id := uuid.NewV4()
	in := f.orderIn(AuthorityOther, AuthorityTargetInput{AccountID: accountID})
	in.RequestID = &id
	first, err := f.module.CreateAuthorityOrder(ctx, in)
	must(t, err)
	again, err := f.module.CreateAuthorityOrder(ctx, in)
	must(t, err)
	if !again.Replayed || again.Order.ID != first.Order.ID || f.countRows(t, "SELECT count(*) FROM moderation.authority_orders") != 1 {
		t.Fatalf("重送要回原本那一份：%+v", again)
	}
	f.now = f.now.Add(time.Minute)
	again, err = f.module.CreateAuthorityOrder(ctx, in)
	must(t, err)
	if !again.Replayed {
		t.Fatal("時間前進之後重送仍是同一份")
	}
	changed := in
	changed.Summary = "不同的內容"
	_, err = f.module.CreateAuthorityOrder(ctx, changed)
	wantInvalid(t, err, "RequestID", "這次送出的內容和同一個請求先前送出的不同")
	otherAdmin := in
	otherAdmin.AdminID = idfixture.Admin(32)
	second, err := f.module.CreateAuthorityOrder(ctx, otherAdmin)
	must(t, err)
	if second.Replayed || second.Order.ID == first.Order.ID {
		t.Fatal("另一位管理員帶同一個值要建立自己的一份")
	}
}

func TestAuthorityHoldStopsThePurgeOnlyForTheNamedStoreOrAccount(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	wholeAccount, wholeStore := f.closedStore(t)
	storeAccount, firstStint := f.closedStore(t)
	secondStint, err := f.seller.Apply(ctx, validApply(storeAccount))
	must(t, err)
	f.setContact(t, secondStint.StoreID)
	_, err = sellerfixture.Close(ctx, f.db, f.seller, storeAccount)
	must(t, err)
	_, free := f.closedStore(t)
	expiredAccount, expiredStore := f.closedStore(t)
	closedAt := f.now
	f.now = closedAt.Add(24 * time.Hour)

	named := f.createOrder(t, f.orderIn(AuthorityDataRequest,
		AuthorityTargetInput{AccountID: wholeAccount}, AuthorityTargetInput{AccountID: storeAccount, StoreID: &firstStint.StoreID}))
	old := f.orderIn(AuthorityDataRequest, AuthorityTargetInput{AccountID: expiredAccount})
	old.ReceivedAt = f.now.Add(-200 * 24 * time.Hour)
	f.createOrder(t, old)

	f.now = closedAt.Add(retention.Period(retention.StoreClosure) + time.Hour)
	n, err := f.seller.PurgePII(ctx)
	must(t, err)
	if n != 3 || f.purged(t, wholeStore.StoreID) || f.purged(t, firstStint.StoreID) ||
		!f.purged(t, secondStint.StoreID) || !f.purged(t, free.StoreID) || !f.purged(t, expiredStore.StoreID) {
		t.Fatalf("只有被指名的不清：n=%d whole=%v first=%v second=%v free=%v expired=%v", n,
			f.purged(t, wholeStore.StoreID), f.purged(t, firstStint.StoreID), f.purged(t, secondStint.StoreID), f.purged(t, free.StoreID), f.purged(t, expiredStore.StoreID))
	}
	o := f.orderOf(t, named.ID)
	if got := o.Targets[1].Stores; len(got) != 1 || got[0].StoreID != firstStint.StoreID || got[0].Coverage != CoverageHeld {
		t.Fatalf("指名店家的涵蓋：%+v", got)
	}
	f.now = named.HoldUntil.Add(-time.Microsecond)
	if n, err := f.seller.PurgePII(ctx); err != nil || n != 0 {
		t.Fatalf("保存期限之前不清：n=%d err=%v", n, err)
	}
	f.now = named.HoldUntil
	if n, err := f.seller.PurgePII(ctx); err != nil || n != 2 || !f.purged(t, wholeStore.StoreID) || !f.purged(t, firstStint.StoreID) {
		t.Fatalf("保存期限到了就清：n=%d err=%v", n, err)
	}
	o = f.orderOf(t, named.ID)
	for _, tgt := range o.Targets {
		for _, st := range tgt.Stores {
			if st.Coverage != CoveragePurgedAfterHoldEnded {
				t.Fatalf("保存期限已過、之後被清理：%+v", st)
			}
		}
	}
}

func TestExtendingTheHoldAfterThePurgeKeepsTheStoreShownPurged(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s := f.closedStore(t)
	o := f.holdOrder(t, accountID)
	f.now = o.HoldUntil.Add(time.Hour)
	if n, err := f.seller.PurgePII(ctx); err != nil || n != 1 || !f.purged(t, s.StoreID) {
		t.Fatalf("保存期限過後清理：n=%d err=%v", n, err)
	}
	got := f.orderOf(t, o.ID)
	if c := got.Targets[0].Stores[0].Coverage; c != CoveragePurgedAfterHoldEnded || got.HoldActive {
		t.Fatalf("清理之後：%s hold_active=%v", c, got.HoldActive)
	}
	extended, err := f.module.ExtendAuthorityOrderHold(ctx, ExtendAuthorityOrderHoldInput{
		ID: o.ID, AdminID: authorityRegistrar, Action: "/test/ExtendAuthorityOrderHold", ExpectedVersion: got.Version, HoldUntil: f.now.Add(365 * 24 * time.Hour), Reason: "進入訴訟",
	})
	must(t, err)
	if !extended.HoldActive {
		t.Fatal("延長之後保存有效")
	}
	if c := f.orderOf(t, o.ID).Targets[0].Stores[0].Coverage; c != CoveragePurgedAfterHoldEnded {
		t.Fatalf("延長保存之後，已清理的店家仍是保存期限已過後清除：%s", c)
	}
}

func TestReopenIgnoresTheAuthorityHold(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	heldAccount, held, heldMeasure := f.terminated(t, seller.GroundCeasedBusiness)
	_, control, controlMeasure := f.terminated(t, seller.GroundCeasedBusiness)
	o := f.holdOrder(t, heldAccount)
	_, err := f.module.ExtendAuthorityOrderHold(ctx, ExtendAuthorityOrderHoldInput{
		ID: o.ID, AdminID: authorityRegistrar, Action: "/test/ExtendAuthorityOrderHold", ExpectedVersion: o.Version, HoldUntil: f.now.Add(365 * 24 * time.Hour), Reason: "進入訴訟",
	})
	must(t, err)

	f.now = heldMeasure.StartsAt.Add(4416*time.Hour + time.Hour)
	f.revoke(t, heldMeasure)
	f.revoke(t, controlMeasure)
	for _, c := range []struct {
		name  string
		store seller.Store
	}{{"被保存的", held}, {"對照組", control}} {
		if got := f.storeRow(t, c.store.StoreID); got.Status != seller.Closed || f.storeClosures(t, c.store.StoreID) != 0 {
			t.Fatalf("%s：保留期已滿，撤銷終止只撤銷紀錄、不恢復：%+v", c.name, got)
		}
	}
	n, err := f.seller.PurgePII(ctx)
	must(t, err)
	if n != 1 || f.purged(t, held.StoreID) || !f.purged(t, control.StoreID) {
		t.Fatalf("保存的店家還沒被清，對照組被清：n=%d", n)
	}

	again, againStore, againMeasure := f.terminated(t, seller.GroundCeasedBusiness)
	f.holdOrder(t, again)
	f.now = againMeasure.StartsAt.Add(40 * 24 * time.Hour)
	f.revoke(t, againMeasure)
	if got := f.storeRow(t, againStore.StoreID); got.Status != seller.Active || !f.isSeller(t, again) {
		t.Fatalf("保留期內撤銷要恢復，不論有沒有保存：%+v", got)
	}
}

func TestCompletingADataRequestExtendsTheHoldToSixMonthsAfterProvision(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, _ := f.open(t)
	in := f.orderIn(AuthorityDataRequest, AuthorityTargetInput{AccountID: accountID})
	in.ReceivedAt = f.now.Add(-5 * 24 * time.Hour)
	o := f.createOrder(t, in)
	provide := f.now.Add(-2 * 24 * time.Hour)
	done, err := f.completeOrder(o, &provide, f.notifyAll(o))
	must(t, err)
	want := provide.Add(4416 * time.Hour)
	if !done.HoldUntil.Equal(want) || done.State() != AuthorityStateCompleted {
		t.Fatalf("hold=%v 預期 %v", done.HoldUntil, want)
	}
	if len(done.HoldExtensions) != 1 || done.HoldExtensions[0].Cause != HoldExtensionDataProvided || !done.HoldExtensions[0].From.Equal(o.HoldUntil) ||
		!done.HoldExtensions[0].To.Equal(want) || done.HoldExtensions[0].AdminID != authorityCompleter {
		t.Fatalf("延長歷史：%+v", done.HoldExtensions)
	}

	equal := f.orderIn(AuthorityDataRequest, AuthorityTargetInput{AccountID: accountID})
	equal.ReceivedAt = f.now.Add(-3 * 24 * time.Hour)
	o2 := f.createOrder(t, equal)
	atReceipt := o2.ReceivedAt
	d2, err := f.completeOrder(o2, &atReceipt, f.notifyAll(o2))
	must(t, err)
	if !d2.HoldUntil.Equal(o2.HoldUntil) || len(d2.HoldExtensions) != 0 {
		t.Fatalf("提供時間等於收文不延長：%+v", d2.HoldExtensions)
	}
	o3 := f.createOrder(t, f.orderIn(AuthorityDataRequest, AuthorityTargetInput{AccountID: accountID}))
	far := f.now.Add(800 * 24 * time.Hour)
	o3b, err := f.module.ExtendAuthorityOrderHold(ctx, ExtendAuthorityOrderHoldInput{ID: o3.ID, AdminID: authorityRegistrar, Action: "/test/ExtendAuthorityOrderHold", ExpectedVersion: o3.Version, HoldUntil: far, Reason: "訴訟"})
	must(t, err)
	d3, err := f.completeOrder(o3b, nil, f.notifyAll(o3b))
	must(t, err)
	if !d3.HoldUntil.Equal(far) || len(d3.HoldExtensions) != 1 {
		t.Fatalf("完成不縮短保存：%v %+v", d3.HoldUntil, d3.HoldExtensions)
	}

	o4 := f.createOrder(t, f.orderIn(AuthorityDataRequest, AuthorityTargetInput{AccountID: accountID}))
	before, after := o4.ReceivedAt.Add(-time.Second), f.now.Add(time.Second)
	_, err = f.completeOrder(o4, &before, f.notifyAll(o4))
	wantInvalid(t, err, "ProvideTime", "提供資料的時間不能早於收文，也不能晚於現在")
	_, err = f.completeOrder(o4, &after, f.notifyAll(o4))
	wantInvalid(t, err, "ProvideTime", "提供資料的時間不能早於收文，也不能晚於現在")
	other := f.createOrder(t, f.orderIn(AuthoritySuspendAccount, AuthorityTargetInput{AccountID: accountID}))
	now := f.now
	_, err = f.completeOrder(other, &now, f.notifyAll(other))
	wantInvalid(t, err, "ProvideTime", "只有調取資料的來函可以填寫提供資料的時間")
	if got := f.orderOf(t, o4.ID); !got.Open() || got.Version != 1 {
		t.Fatal("被拒絕的完成什麼都沒有寫")
	}
}

func TestCompletingAnOrderRequiresAndValidatesEveryTargetNotice(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountA, sA := f.open(t)
	accountB := f.account(t)
	o := f.createOrder(t, f.orderIn(AuthoritySuspendAccount, AuthorityTargetInput{AccountID: accountA}, AuthorityTargetInput{AccountID: accountB}))
	notified := f.notifyAll(o)

	_, err := f.completeOrder(o, nil, notified[:1])
	wantInvalid(t, err, "TargetNotices", "請為每個指名的對象選擇告知的方式")
	_, err = f.completeOrder(o, nil, []TargetNoticeInput{notified[0], notified[0]})
	wantInvalid(t, err, "TargetNotices[1]", "請為每個指名的對象選擇告知的方式")
	_, err = f.completeOrder(o, nil, []TargetNoticeInput{notified[0], {Position: 5, Notice: notified[1].Notice}})
	wantInvalid(t, err, "TargetNotices[1]", "請為每個指名的對象選擇告知的方式")
	_, err = f.completeOrder(o, nil, []TargetNoticeInput{notified[0], {Position: 1}})
	wantInvalid(t, err, "TargetNotices[1].Notice.Kind", "請為每個指名的對象選擇告知的方式")
	_, err = f.completeOrder(o, nil, []TargetNoticeInput{notified[0], {Position: 1, Notice: AuthorityNoticeInput{Kind: AuthorityNoticeWithheld}}})
	wantInvalid(t, err, "TargetNotices[1].Notice.RecheckOn", "暫不告知時，請填寫向機關確認的日期")
	_, err = f.completeOrder(o, nil, []TargetNoticeInput{notified[0], {Position: 1, Notice: AuthorityNoticeInput{Kind: AuthorityNoticeNotified}}})
	wantInvalid(t, err, "TargetNotices[1].Notice.NotifiedAt", "告知的時間不能早於收文，也不能晚於現在")
	early := o.ReceivedAt.Add(-time.Second)
	_, err = f.completeOrder(o, nil, []TargetNoticeInput{notified[0], {Position: 1, Notice: AuthorityNoticeInput{Kind: AuthorityNoticeNotified, NotifiedAt: &early}}})
	wantInvalid(t, err, "TargetNotices[1].Notice.NotifiedAt", "告知的時間不能早於收文")
	byMeasure := TargetNoticeInput{Position: 0, Notice: AuthorityNoticeInput{Kind: AuthorityNoticeMeasure}}
	_, err = f.completeOrder(o, nil, []TargetNoticeInput{byMeasure, notified[1]})
	wantInvalid(t, err, "TargetNotices[0].Notice.Kind", "只有暫停帳號或限制商品的來函、而且已建立措施時")
	review := f.now.Add(7 * 24 * time.Hour)
	_, err = f.module.CreateMeasure(ctx, CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(7), StoreID: sA.StoreID, Kind: MeasureSuspension, Statement: "依主管機關來函暫停", Note: "來函導出", ReviewBy: &review,
		Risk: &RiskBasis{Ground: seller.RiskFraud}, SourceAuthorityOrderID: &o.ID,
	})
	must(t, err)
	bToo := TargetNoticeInput{Position: 1, Notice: AuthorityNoticeInput{Kind: AuthorityNoticeMeasure}}
	_, err = f.completeOrder(o, nil, []TargetNoticeInput{byMeasure, bToo})
	wantInvalid(t, err, "TargetNotices[1].Notice.Kind", "只有暫停帳號或限制商品的來函、而且已建立措施時")
	data := f.createOrder(t, f.orderIn(AuthorityDataRequest, AuthorityTargetInput{AccountID: accountA}))
	_, err = f.completeOrder(data, nil, []TargetNoticeInput{byMeasure})
	wantInvalid(t, err, "TargetNotices[0].Notice.Kind", "只有暫停帳號或限制商品的來函、而且已建立措施時")

	if got := f.orderOf(t, o.ID); !got.Open() || got.Version != 1 || f.countRows(t, "SELECT count(*) FROM moderation.authority_order_targets WHERE notice IS NOT NULL") != 0 {
		t.Fatal("被拒絕的完成什麼都沒有寫")
	}
	stale := o
	stale.Version = 99
	_, err = f.completeOrder(stale, nil, []TargetNoticeInput{byMeasure, notified[1]})
	wantKind(t, err, apperr.KindVersionConflict)
	recheck := day(2026, 10, 20)
	withheld := TargetNoticeInput{Position: 1, Notice: AuthorityNoticeInput{Kind: AuthorityNoticeWithheld, RecheckOn: &recheck, Note: "偵查不公開"}}
	done, err := f.completeOrder(o, nil, []TargetNoticeInput{byMeasure, withheld})
	must(t, err)
	if done.State() != AuthorityStateCompleted || done.Version != 2 || done.Targets[0].Notice.Kind != AuthorityNoticeMeasure ||
		done.Targets[1].Notice.Kind != AuthorityNoticeWithheld || !done.Targets[1].Notice.RecheckOn.Equal(recheck) || done.Targets[1].Notice.Note != "偵查不公開" {
		t.Fatalf("完成：%+v", done.Targets)
	}
	if len(done.Availability.Complete) == 0 {
		t.Fatal("已完成不能再完成")
	}
	again := done
	_, err = f.completeOrder(again, nil, f.notifyAll(done))
	wantBlocked(t, err, "這筆來函已完成。")
}

func TestWithheldNoticeCanBeReplacedAndKeepsHistory(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, _ := f.open(t)
	o := f.createOrder(t, f.orderIn(AuthorityOther, AuthorityTargetInput{AccountID: accountID}))
	recheck := day(2026, 10, 5)
	done, err := f.completeOrder(o, nil, []TargetNoticeInput{{Position: 0, Notice: AuthorityNoticeInput{Kind: AuthorityNoticeWithheld, RecheckOn: &recheck}}})
	must(t, err)
	record := func(order AdminAuthorityOrder, position int, n AuthorityNoticeInput) (AdminAuthorityOrder, error) {
		return f.module.RecordAuthorityTargetNotice(ctx, RecordAuthorityTargetNoticeInput{ID: order.ID, AdminID: idfixture.Admin(33), Action: "/test/RecordAuthorityTargetNotice", ExpectedVersion: order.Version, Position: position, Notice: n})
	}
	next := day(2026, 10, 30)
	moved, err := record(done, 0, AuthorityNoticeInput{Kind: AuthorityNoticeWithheld, RecheckOn: &next, Note: "機關再延"})
	must(t, err)
	if moved.Version != done.Version+1 || !moved.Targets[0].Notice.RecheckOn.Equal(next) || moved.Targets[0].Notice.RecordedByAdminID != idfixture.Admin(33) {
		t.Fatalf("新的確認日期：%+v", moved.Targets[0].Notice)
	}
	at := f.now
	notified, err := record(moved, 0, AuthorityNoticeInput{Kind: AuthorityNoticeNotified, NotifiedAt: &at, Note: "已 email 告知"})
	must(t, err)
	if notified.Targets[0].Notice.Kind != AuthorityNoticeNotified {
		t.Fatalf("已告知：%+v", notified.Targets[0].Notice)
	}
	if n := f.countRows(t, "SELECT count(*) FROM moderation.authority_target_notice_history WHERE order_id=$1 AND position=0 AND notice='WITHHELD'", o.ID); n != 2 {
		t.Fatalf("兩次取代各留一列歷史：%d", n)
	}
	if f.countRows(t, "SELECT count(*) FROM moderation.authority_target_notice_history WHERE order_id=$1 AND seq=2 AND recheck_on=$2 AND replaced_by_admin_id='00000000-0000-7000-8000-000000000021'", o.ID, next) != 1 {
		t.Fatal("第二列歷史是被取代的新確認日期")
	}
	_, err = record(notified, 0, AuthorityNoticeInput{Kind: AuthorityNoticeWithheld, RecheckOn: &next})
	wantBlocked(t, err, "這個對象不是暫不告知的狀態，不能再記下告知")
	_, err = record(done, 0, AuthorityNoticeInput{Kind: AuthorityNoticeWithheld, RecheckOn: &next})
	wantKind(t, err, apperr.KindVersionConflict)
	_, err = record(notified, 3, AuthorityNoticeInput{Kind: AuthorityNoticeWithheld, RecheckOn: &next})
	wantInvalid(t, err, "TargetPosition", "找不到這個對象")
	fresh := f.createOrder(t, f.orderIn(AuthorityOther, AuthorityTargetInput{AccountID: accountID}))
	_, err = record(fresh, 0, AuthorityNoticeInput{Kind: AuthorityNoticeNotified, NotifiedAt: &at})
	wantBlocked(t, err, "這個對象不是暫不告知的狀態")
	w2, err := f.completeOrder(fresh, nil, []TargetNoticeInput{{Position: 0, Notice: AuthorityNoticeInput{Kind: AuthorityNoticeWithheld, RecheckOn: &recheck}}})
	must(t, err)
	_, err = record(w2, 0, AuthorityNoticeInput{Kind: AuthorityNoticeMeasure})
	wantInvalid(t, err, "Notice.Kind", "請為每個指名的對象選擇告知的方式")
	_, err = record(w2, 0, AuthorityNoticeInput{Kind: AuthorityNoticeWithheld})
	wantInvalid(t, err, "Notice.RecheckOn", "暫不告知時，請填寫向機關確認的日期")
}

func TestExtendingTheHoldIsOnlyForwardAndKeepsHistory(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, _ := f.open(t)
	o := f.holdOrder(t, accountID)
	extend := func(order AdminAuthorityOrder, until time.Time, reason string) (AdminAuthorityOrder, error) {
		return f.module.ExtendAuthorityOrderHold(ctx, ExtendAuthorityOrderHoldInput{ID: order.ID, AdminID: idfixture.Admin(34), Action: "/test/ExtendAuthorityOrderHold", ExpectedVersion: order.Version, HoldUntil: until, Reason: reason})
	}
	_, err := extend(o, o.HoldUntil, "沒有延長")
	wantBlocked(t, err, "新的保存期限必須晚於目前的保存期限")
	_, err = extend(o, o.HoldUntil.Add(-time.Hour), "縮短")
	wantBlocked(t, err, "新的保存期限必須晚於目前的保存期限")
	_, err = extend(o, o.HoldUntil.Add(time.Hour), " ")
	wantInvalid(t, err, "Reason", "延長的原因必須是 1 到 2000 字")
	stale := o
	stale.Version = 7
	_, err = extend(stale, o.HoldUntil.Add(time.Hour), "原因")
	wantKind(t, err, apperr.KindVersionConflict)
	first := o.HoldUntil.Add(90 * 24 * time.Hour)
	e1, err := extend(o, first, "進入訴訟")
	must(t, err)
	done, err := f.completeOrder(e1, nil, f.notifyAll(e1))
	must(t, err)
	second := first.Add(100 * 24 * time.Hour)
	e2, err := extend(done, second, "裁判確定後 3 個月")
	must(t, err)
	if e2.State() != AuthorityStateCompleted || !e2.HoldUntil.Equal(second) || e2.Version != 4 {
		t.Fatalf("已完成也能延長：%+v", e2)
	}
	if len(e2.HoldExtensions) < 2 {
		t.Fatalf("歷史：%+v", e2.HoldExtensions)
	}
	last := e2.HoldExtensions[len(e2.HoldExtensions)-1]
	prev := e2.HoldExtensions[len(e2.HoldExtensions)-2]
	if last.Cause != HoldExtensionAdmin || last.Reason != "裁判確定後 3 個月" || !last.From.Equal(first) || !last.To.Equal(second) || !prev.To.Equal(first) || !prev.From.Equal(o.HoldUntil) {
		t.Fatalf("前後值：prev=%+v last=%+v", prev, last)
	}
	f.assertHoldInvariant(t)
}

func (f *fixture) assertHoldInvariant(t *testing.T) {
	t.Helper()
	if n := f.countRows(t, `SELECT count(*) FROM moderation.authority_orders o WHERE o.hold_until <> COALESCE(
		(SELECT e.to_until FROM moderation.authority_order_hold_extensions e WHERE e.order_id = o.id ORDER BY e.seq DESC LIMIT 1), o.received_at + interval '4416 hours')`); n != 0 {
		t.Fatalf("%d 份來函的 hold_until 不等於最後一列延長（J5）", n)
	}
	if n := f.countRows(t, `SELECT count(*) FROM moderation.authority_orders o WHERE o.completed_at IS NOT NULL AND EXISTS (
		SELECT 1 FROM moderation.authority_order_targets t WHERE t.order_id = o.id AND t.notice IS NULL)`); n != 0 {
		t.Fatalf("%d 份已完成的來函有對象沒有告知", n)
	}
	if n := f.countRows(t, `SELECT count(*) FROM moderation.authority_orders o WHERE o.completed_at IS NULL AND EXISTS (
		SELECT 1 FROM moderation.authority_order_targets t WHERE t.order_id = o.id AND t.notice IS NOT NULL)`); n != 0 {
		t.Fatalf("%d 份未完成的來函有對象已有告知", n)
	}
}

func TestListAuthorityOrdersOrderingAndFilters(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	a1, _ := f.open(t)
	a2, _ := f.open(t)
	var open, all []AdminAuthorityOrder
	for i := range 5 {
		f.now = f.now.Add(time.Hour)
		in := f.orderIn(AuthorityOther, AuthorityTargetInput{AccountID: a1})
		if i%2 == 1 {
			in.Targets[0].AccountID = a2
		}
		due := f.now.Add(time.Duration(20-3*i) * time.Hour)
		in.DueAt = &due
		o := f.createOrder(t, in)
		all = append(all, o)
		if i == 3 {
			_, err := f.completeOrder(o, nil, f.notifyAll(o))
			must(t, err)
		} else {
			open = append(open, o)
		}
	}
	list := func(state *AuthorityOrderState, account ids.AccountID) []ids.AuthorityOrderID {
		var out []ids.AuthorityOrderID
		var after *AuthorityCursor
		for {
			page, err := f.module.AuthorityOrders(ctx, AuthorityOrderListInput{State: state, AccountID: account, PageSize: 2, After: after})
			must(t, err)
			for _, it := range page.Items {
				out = append(out, it.ID)
			}
			if page.Next == nil {
				return out
			}
			after = page.Next
		}
	}
	openState, doneState := AuthorityStateOpen, AuthorityStateCompleted
	wantOpen := []ids.AuthorityOrderID{open[3].ID, open[2].ID, open[1].ID, open[0].ID}
	if got := list(&openState, idfixture.Account(0)); !slices.Equal(got, wantOpen) {
		t.Fatalf("處理中依期限舊到新：%v 預期 %v", got, wantOpen)
	}
	if got := list(&doneState, idfixture.Account(0)); !slices.Equal(got, []ids.AuthorityOrderID{all[3].ID}) {
		t.Fatalf("已完成：%v", got)
	}
	wantAll := []ids.AuthorityOrderID{all[4].ID, all[3].ID, all[2].ID, all[1].ID, all[0].ID}
	if got := list(nil, idfixture.Account(0)); !slices.Equal(got, wantAll) {
		t.Fatalf("全部依收文時間新到舊：%v", got)
	}
	if got := list(nil, a2); !slices.Equal(got, []ids.AuthorityOrderID{all[3].ID, all[1].ID}) {
		t.Fatalf("指名帳號 a2：%v", got)
	}
	for _, id := range list(&openState, idfixture.Account(0)) {
		if !f.orderOf(t, id).Open() {
			t.Fatalf("%s 不是處理中", id)
		}
	}
	f.assertHoldInvariant(t)
}

func TestMeasureSourceAuthorityOrderNamingAndListFilter(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	account, s1 := f.open(t)
	_, err := sellerfixture.Close(ctx, f.db, f.seller, account)
	must(t, err)
	s2, err := f.seller.Apply(ctx, validApply(account))
	must(t, err)
	f.setContact(t, s2.StoreID)
	strangerAccount, stranger := f.open(t)
	_ = strangerAccount

	wholeAccount := f.createOrder(t, f.orderIn(AuthorityOther, AuthorityTargetInput{AccountID: account}))
	firstStintOnly := f.createOrder(t, f.orderIn(AuthorityOther, AuthorityTargetInput{AccountID: account, StoreID: &s1.StoreID}))
	review := f.now.Add(7 * 24 * time.Hour)
	risk := func(storeID ids.StoreID, order *ids.AuthorityOrderID) (CreateMeasureResult, error) {
		return f.module.CreateMeasure(ctx, CreateMeasureInput{Action: "test",
			AdminID: idfixture.Admin(7), StoreID: storeID, Kind: MeasureSuspension, Statement: "疑似詐欺", Note: "來函導出", ReviewBy: &review,
			Risk: &RiskBasis{Ground: seller.RiskFraud}, SourceAuthorityOrderID: order,
		})
	}
	_, err = risk(stranger.StoreID, &wholeAccount.ID)
	wantInvalid(t, err, "SourceAuthorityOrderID", "這筆來函沒有指名這個帳號")
	_, err = risk(s2.StoreID, &firstStintOnly.ID)
	wantInvalid(t, err, "SourceAuthorityOrderID", "這筆來函沒有指名這個帳號")
	missing := ids.New[ids.AuthorityOrderID](uuid.NewV7)
	_, err = risk(s2.StoreID, &missing)
	wantInvalid(t, err, "SourceAuthorityOrderID", "這筆來函沒有指名這個帳號")
	reqID := uuid.NewV4()
	withReq := func(order ids.AuthorityOrderID) (CreateMeasureResult, error) {
		return f.module.CreateMeasure(ctx, CreateMeasureInput{Action: "test",
			AdminID: idfixture.Admin(7), RequestID: &reqID, StoreID: s2.StoreID, Kind: MeasureWarning, Statement: "警告", Note: "n",
			Violation: &ViolationBasis{Finding: &NewFinding{Category: policy.Fraud, Severity: SeverityLow}}, SourceAuthorityOrderID: &order,
		})
	}
	replayable, err := withReq(wholeAccount.ID)
	must(t, err)
	other := f.createOrder(t, f.orderIn(AuthorityOther, AuthorityTargetInput{AccountID: account}))
	_, err = withReq(other.ID)
	wantKind(t, err, apperr.KindInvalidInput)
	if got := invalidFields(t, err); !slices.Contains(got, "RequestID") || !strings.Contains(err.Error(), "request_id was already used for a different request") {
		t.Fatalf("要指到欄位 RequestID 並說明 request_id 已用過：%v（%v）", got, err)
	}

	linked, err := risk(s2.StoreID, &wholeAccount.ID)
	must(t, err)
	viaFinding, err := f.module.CreateMeasure(ctx, CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(7), StoreID: s2.StoreID, Kind: MeasureWarning, Statement: "警告", Note: "n",
		Violation: &ViolationBasis{Finding: &NewFinding{Category: policy.Fraud, Severity: SeverityLow, SourceAuthorityOrderIDs: []ids.AuthorityOrderID{wholeAccount.ID}}},
	})
	must(t, err)
	cited, err := f.module.CreateMeasure(ctx, CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(7), StoreID: s2.StoreID, Kind: MeasureWarning, Statement: "再警告", Note: "n",
		Violation: &ViolationBasis{CitedFindingIDs: []uuid.UUID{viaFinding.Measure.Findings[0].ID}},
	})
	must(t, err)
	viaOther, err := f.module.CreateMeasure(ctx, CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(7), StoreID: s2.StoreID, Kind: MeasureWarning, Statement: "警告", Note: "n",
		Violation: &ViolationBasis{Finding: &NewFinding{Category: policy.Fraud, Severity: SeverityLow, SourceAuthorityOrderIDs: []ids.AuthorityOrderID{other.ID}}},
	})
	must(t, err)
	onFirst, err := f.module.CreateMeasure(ctx, CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(7), StoreID: stranger.StoreID, Kind: MeasureWarning, Statement: "無關", Note: "n",
		Violation: &ViolationBasis{Finding: &NewFinding{Category: policy.Fraud, Severity: SeverityLow}},
	})
	must(t, err)
	_ = onFirst
	list := func(id ids.AuthorityOrderID) []ids.MeasureID {
		var out []ids.MeasureID
		var after *MeasureCursor
		for {
			page, err := f.module.AdminMeasures(ctx, AdminMeasureListInput{SourceAuthorityOrderID: &id, PageSize: 2, After: after})
			must(t, err)
			for _, m := range page.Items {
				out = append(out, m.ID)
			}
			if page.Next == nil {
				slices.SortFunc(out, ids.MeasureID.Compare)
				return out
			}
			after = page.Next
		}
	}
	want := []ids.MeasureID{replayable.Measure.ID, linked.Measure.ID, viaFinding.Measure.ID, cited.Measure.ID}
	slices.SortFunc(want, ids.MeasureID.Compare)
	if got := list(wholeAccount.ID); !slices.Equal(got, want) {
		t.Fatalf("來函導出的措施：%v 預期 %v", got, want)
	}
	if got := list(other.ID); !slices.Equal(got, []ids.MeasureID{viaOther.Measure.ID}) {
		t.Fatalf("別的來函：%v", got)
	}
	dup := []ids.AuthorityOrderID{wholeAccount.ID, wholeAccount.ID}
	_, err = f.module.CreateMeasure(ctx, CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(7), StoreID: s2.StoreID, Kind: MeasureWarning, Statement: "警告", Note: "n",
		Violation: &ViolationBasis{Finding: &NewFinding{Category: policy.Fraud, Severity: SeverityLow, SourceAuthorityOrderIDs: dup}},
	})
	wantInvalid(t, err, "Violation.Finding.SourceAuthorityOrderIDs[1]", "引用的來函不能是空的，也不能重複")
	six := make([]ids.AuthorityOrderID, 6)
	for i := range six {
		six[i] = ids.New[ids.AuthorityOrderID](uuid.NewV7)
	}
	_, err = f.module.CreateMeasure(ctx, CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(7), StoreID: s2.StoreID, Kind: MeasureWarning, Statement: "警告", Note: "n",
		Violation: &ViolationBasis{Finding: &NewFinding{Category: policy.Fraud, Severity: SeverityLow, SourceAuthorityOrderIDs: six}},
	})
	wantInvalid(t, err, "Violation.Finding.SourceAuthorityOrderIDs", "一個認定最多引用 5 份來函")
	_, err = f.module.CreateMeasure(ctx, CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(7), StoreID: stranger.StoreID, Kind: MeasureWarning, Statement: "警告", Note: "n",
		Violation: &ViolationBasis{Finding: &NewFinding{Category: policy.Fraud, Severity: SeverityLow, SourceAuthorityOrderIDs: []ids.AuthorityOrderID{wholeAccount.ID}}},
	})
	wantInvalid(t, err, "Violation.Finding.SourceAuthorityOrderIDs[0]", "這筆來函沒有指名這個帳號")
	suspend := f.createOrder(t, f.orderIn(AuthoritySuspendAccount, AuthorityTargetInput{AccountID: account}))
	_, err = risk(s2.StoreID, &suspend.ID)
	must(t, err)
	done, err := f.completeOrder(suspend, nil, []TargetNoticeInput{{Position: 0, Notice: AuthorityNoticeInput{Kind: AuthorityNoticeMeasure}}})
	must(t, err)
	if done.Targets[0].Notice.Kind != AuthorityNoticeMeasure {
		t.Fatalf("%+v", done.Targets[0].Notice)
	}
	f.assertHoldInvariant(t)
}

func TestPreservationPredicateDecidesWhichOrdersCount(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	type scenario struct {
		name           string
		keep           bool
		receivedOffset time.Duration
		byStore        bool
		noOrder        bool
		account        ids.AccountID
		store          seller.Store
	}
	scenarios := []*scenario{
		{name: "沒有來函", noOrder: true},
		{name: "指名帳號、保存中", keep: true},
		{name: "指名店家、保存中", keep: true, byStore: true},
		{name: "指名帳號、保存已到期", receivedOffset: -300 * 24 * time.Hour},
	}
	for _, sc := range scenarios {
		sc.account, sc.store = f.open(t)
		_, err := sellerfixture.Close(ctx, f.db, f.seller, sc.account)
		must(t, err)
	}
	closedAt := f.now
	f.now = closedAt.Add(10 * 24 * time.Hour)
	for _, sc := range scenarios {
		if sc.noOrder {
			continue
		}
		var storeID *ids.StoreID
		if sc.byStore {
			storeID = &sc.store.StoreID
		}
		f.holdOrderAt(t, sc.account, storeID, sc.receivedOffset)
	}
	f.now = closedAt.Add(retention.Period(retention.StoreClosure) + time.Hour)
	if _, err := f.seller.PurgePII(ctx); err != nil {
		t.Fatal(err)
	}
	for _, sc := range scenarios {
		if purged := f.purged(t, sc.store.StoreID); purged == sc.keep {
			t.Errorf("%s：保存=%v，店家已清=%v", sc.name, sc.keep, purged)
		}
	}
}

func (f *fixture) holdOrderAt(t *testing.T, accountID ids.AccountID, storeID *ids.StoreID, receivedOffset time.Duration) AdminAuthorityOrder {
	t.Helper()
	in := f.orderIn(AuthorityDataRequest, AuthorityTargetInput{AccountID: accountID, StoreID: storeID})
	in.ReceivedAt = f.now.Add(receivedOffset)
	return f.createOrder(t, in)
}

func TestAuthorityOrderSchemaConstraints(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	accountID, s := f.open(t)
	o := f.holdOrder(t, accountID)
	order := func(set string) string {
		cols := map[string]string{
			"agency": "'a'", "document_no": "'b'", "received_at": "now() - interval '1 hour'", "kind": "'OTHER'", "summary": "'s'",
			"due_at": "now() + interval '1 day'", "hold_until": "now() + interval '184 days'", "registered_at": "now()", "registered_by_admin_id": "'" + idfixture.Admin(1).String() + "'",
		}
		extra := ""
		for _, kv := range strings.Split(set, ";") {
			if kv == "" {
				continue
			}
			k, v, _ := strings.Cut(kv, "=")
			if _, ok := cols[k]; ok {
				cols[k] = v
			} else {
				extra += ", " + k + ", " + v
			}
		}
		names, values := "id", "uuidv7()"
		for _, k := range []string{"agency", "document_no", "received_at", "kind", "summary", "due_at", "hold_until", "registered_at", "registered_by_admin_id"} {
			names += ", " + k
			values += ", " + cols[k]
		}
		if extra != "" {
			parts := strings.Split(strings.TrimPrefix(extra, ", "), ", ")
			for i := 0; i+1 < len(parts); i += 2 {
				names += ", " + parts[i]
				values += ", " + parts[i+1]
			}
		}
		return "INSERT INTO moderation.authority_orders (" + names + ") VALUES (" + values + ")"
	}
	for _, v := range []struct{ name, constraint, sql string }{
		{"種類不認得", "authority_orders_kind_check", order("kind='OTHERS'")},
		{"機關是空的", "authority_orders_text_check", order("agency=''")},
		{"機關超過 100 字", "authority_orders_text_check", order("agency=repeat('字', 101)")},
		{"文號超過 100 字", "authority_orders_text_check", order("document_no=repeat('字', 101)")},
		{"摘要超過 4000 字", "authority_orders_text_check", order("summary=repeat('字', 4001)")},
		{"保存期限不晚於收文", "authority_orders_times_check", order("hold_until=now() - interval '2 hours'")},
		{"期限不晚於收文", "authority_orders_times_check", order("due_at=now() - interval '2 hours'")},
		{"登記早於收文", "authority_orders_times_check", order("registered_at=now() - interval '2 hours'")},
		{"完成只有時間", "authority_orders_complete_check", order("completed_at=now()")},
		{"完成的處理摘要是空的", "authority_orders_complete_check", order("completed_at=now();completed_by_admin_id='00000000-0000-7000-8000-000000000001';resolution_summary=''")},
		{"完成早於登記", "authority_orders_complete_check", order("completed_at=now() - interval '1 day';completed_by_admin_id='00000000-0000-7000-8000-000000000001';resolution_summary='x'")},
		{"只有 request_id", "authority_orders_request_check", order("request_id=uuidv7()")},
		{"只有 request_hash", "authority_orders_request_check", order("request_hash='\\x01'")},
		{"版本是 0", "authority_orders_version_check", order("version=0")},
	} {
		f.wantViolates(t, v.name, v.constraint, v.sql)
	}
	target := func(position int, account ids.AccountID, store string, extraColumns, extraValues string) string {
		return fmt.Sprintf("INSERT INTO moderation.authority_order_targets (order_id, position, account_id, store_id%s) VALUES ('%s', %d, '%s', %s%s)", extraColumns, o.ID, position, account, store, extraValues)
	}
	noticeColumns := ", notice, notified_at, notice_note, recheck_on, notice_recorded_at, notice_recorded_by_admin_id"
	for _, v := range []struct{ name, constraint, sql string }{
		{"位置超過 19", "authority_order_targets_position_check", fmt.Sprintf("INSERT INTO moderation.authority_order_targets (order_id, position, account_id) SELECT '%s', p, uuidv7() FROM generate_series(1, 20) p", o.ID)},
		{"商品超過 50 個", "authority_order_targets_products_check", target(1, ids.New[ids.AccountID](uuid.NewV7), "NULL", ", product_ids", ", array_fill('00000000-0000-4000-8000-000000000001'::uuid, ARRAY[51])")},
		{"同一個帳號整個列兩次", "authority_order_targets_unique", target(1, accountID, "NULL", "", "")},
		{"告知只有說明", "authority_order_targets_notice_check", target(1, ids.New[ids.AccountID](uuid.NewV7), "NULL", ", notice_note", ", 'x'")},
		{"已告知沒有時間", "authority_order_targets_notice_check", target(1, ids.New[ids.AccountID](uuid.NewV7), "NULL", noticeColumns, ", 'NOTIFIED', NULL, NULL, NULL, now(), '00000000-0000-7000-8000-000000000001'")},
		{"暫不告知沒有確認日期", "authority_order_targets_notice_check", target(1, ids.New[ids.AccountID](uuid.NewV7), "NULL", noticeColumns, ", 'WITHHELD', NULL, NULL, NULL, now(), '00000000-0000-7000-8000-000000000001'")},
		{"由措施告知帶了確認日期", "authority_order_targets_notice_check", target(1, ids.New[ids.AccountID](uuid.NewV7), "NULL", noticeColumns, ", 'MEASURE_IS_NOTICE', NULL, NULL, current_date, now(), '00000000-0000-7000-8000-000000000001'")},
		{"告知方式不認得", "authority_order_targets_notice_check", target(1, ids.New[ids.AccountID](uuid.NewV7), "NULL", noticeColumns, ", 'OTHER', NULL, NULL, NULL, now(), '00000000-0000-7000-8000-000000000001'")},
		{"告知說明超過 2000 字", "authority_order_targets_note_check", target(1, ids.New[ids.AccountID](uuid.NewV7), "NULL", noticeColumns, ", 'NOTIFIED', now(), repeat('字', 2001), NULL, now(), '00000000-0000-7000-8000-000000000001'")},
	} {
		f.wantViolates(t, v.name, v.constraint, v.sql)
	}
	_, err := f.db.Conn(context.Background()).Exec(context.Background(), target(1, accountID, "'"+s.StoreID.String()+"'", "", ""))
	must(t, err)
	f.wantViolates(t, "同一個店家列兩次", "authority_order_targets_unique", target(2, accountID, "'"+s.StoreID.String()+"'", "", ""))
	history := func(extra string) string {
		return fmt.Sprintf("INSERT INTO moderation.authority_target_notice_history (order_id, position, seq, notice, recheck_on, recorded_at, recorded_by_admin_id, replaced_at, replaced_by_admin_id) VALUES ('%s', 0, 1, %s)", o.ID, extra)
	}
	for _, v := range []struct{ name, constraint, sql string }{
		{"被取代的不是暫不告知", "authority_target_notice_history_notice_check", history("'NOTIFIED', current_date, now() - interval '1 hour', '00000000-0000-7000-8000-000000000001', now(), '00000000-0000-7000-8000-000000000001'")},
		{"取代早於記下", "authority_target_notice_history_notice_check", history("'WITHHELD', current_date, now(), '00000000-0000-7000-8000-000000000001', now() - interval '1 hour', '00000000-0000-7000-8000-000000000001'")},
		{"對象不存在", "authority_target_notice_history_target_fkey", strings.Replace(history("'WITHHELD', current_date, now() - interval '1 hour', '00000000-0000-7000-8000-000000000001', now(), '00000000-0000-7000-8000-000000000001'"), "0, 1,", "9, 1,", 1)},
	} {
		f.wantViolates(t, v.name, v.constraint, v.sql)
	}
	extension := func(extra string) string {
		return fmt.Sprintf("INSERT INTO moderation.authority_order_hold_extensions (order_id, seq, from_until, to_until, cause, reason, admin_id, created_at) VALUES ('%s', 1, %s)", o.ID, extra)
	}
	for _, v := range []struct{ name, constraint, sql string }{
		{"新值不晚於前值", "authority_order_hold_extensions_order_check", extension("now() + interval '2 days', now() + interval '1 day', 'ADMIN', 'x', '00000000-0000-7000-8000-000000000001', now()")},
		{"管理員延長沒有原因", "authority_order_hold_extensions_cause_check", extension("now(), now() + interval '1 day', 'ADMIN', NULL, '00000000-0000-7000-8000-000000000001', now()")},
		{"提供資料之後帶了原因", "authority_order_hold_extensions_cause_check", extension("now(), now() + interval '1 day', 'DATA_PROVIDED', 'x', '00000000-0000-7000-8000-000000000001', now()")},
		{"原因超過 2000 字", "authority_order_hold_extensions_cause_check", extension("now(), now() + interval '1 day', 'ADMIN', repeat('字', 2001), '00000000-0000-7000-8000-000000000001', now()")},
	} {
		f.wantViolates(t, v.name, v.constraint, v.sql)
	}
}

func TestRevokeAuthorityOrderReleasesTheHoldAndKeepsTheRecord(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	o := f.holdOrder(t, accountID)
	if len(o.Availability.Revoke) != 0 || !o.HoldActive {
		t.Fatalf("新來函可以撤銷：%+v", o.Availability)
	}
	revoke := func(adminID ids.AdminID, version int64, reason string) (RevokeAuthorityOrderResult, error) {
		return f.module.RevokeAuthorityOrder(ctx, RevokeAuthorityOrderInput{ID: o.ID, AdminID: adminID, Action: "/test/RevokeAuthorityOrder", ExpectedVersion: version, Reason: reason})
	}
	_, err := revoke(authorityRegistrar, o.Version, "  ")
	wantInvalid(t, err, "Reason", "撤銷的原因必須是 1 到 2000 字。")
	_, err = revoke(authorityRegistrar, o.Version+1, "帳號登記錯了")
	wantKind(t, err, apperr.KindVersionConflict)

	f.now = f.now.Add(time.Hour)
	r, err := revoke(authorityRegistrar, o.Version, "  帳號登記錯了  ")
	must(t, err)
	got := r.Order
	if r.AlreadyRevoked || got.State() != AuthorityStateRevoked || got.Open() || got.HoldActive || got.Revoked == nil ||
		got.Revoked.Reason != "帳號登記錯了" || got.Revoked.AdminID != authorityRegistrar || !got.Revoked.At.Equal(f.now) || got.Version != o.Version+1 {
		t.Fatalf("撤銷之後：%+v revoked=%+v", got.AuthorityOrder, got.Revoked)
	}
	for name, blocks := range map[string][]AuthorityOrderBlock{
		"完成": got.Availability.Complete, "延長": got.Availability.ExtendHold, "撤銷": got.Availability.Revoke, "記下告知": got.Availability.RecordNotice[0],
	} {
		if len(blocks) == 0 || blocks[0] != AuthorityBlockRevoked {
			t.Errorf("%s 要被撤銷擋下：%v", name, blocks)
		}
	}
	if st := got.Targets[0].Stores; len(st) != 1 || st[0].CanCreateMeasure || st[0].CanCreateTermination {
		t.Fatalf("撤銷的來函不能建立措施：%+v", st)
	}
	again, err := revoke(authorityRegistrar, o.Version, "另一個原因")
	must(t, err)
	if !again.AlreadyRevoked || again.Order.Version != got.Version || again.Order.Revoked.Reason != "帳號登記錯了" {
		t.Fatalf("同一位管理員重送回原本的紀錄：%+v", again)
	}
	_, err = revoke(authorityCompleter, got.Version, "x")
	wantBlocked(t, err, "這筆來函已撤銷登記。")
	_, err = revoke(authorityCompleter, o.Version, "x")
	wantBlocked(t, err, "這筆來函已撤銷登記。")
	for _, st := range got.Targets[0].Stores {
		if st.Coverage != CoverageHoldReleasedByRevocation || !got.HoldUntil.After(f.now) {
			t.Fatalf("撤銷之後的涵蓋狀態：%+v hold_until=%s now=%s", st, got.HoldUntil, f.now)
		}
	}
	_, err = f.completeOrder(got, nil, f.notifyAll(got))
	wantBlocked(t, err, "這筆來函已撤銷登記。")
	_, err = f.module.ExtendAuthorityOrderHold(ctx, ExtendAuthorityOrderHoldInput{ID: o.ID, AdminID: authorityRegistrar, Action: "/test/ExtendAuthorityOrderHold", ExpectedVersion: got.Version, HoldUntil: got.HoldUntil.Add(time.Hour), Reason: "訴訟"})
	wantBlocked(t, err, "這筆來函已撤銷登記。")

	_, err = f.module.CreateMeasure(ctx, f.riskFromOrder(s.StoreID, o.ID))
	wantInvalid(t, err, "SourceAuthorityOrderID", "這筆來函已撤銷登記，不能當作措施的來源。")

	open, revokedState := AuthorityStateOpen, AuthorityStateRevoked
	page, err := f.module.AuthorityOrders(ctx, AuthorityOrderListInput{State: &open})
	must(t, err)
	if len(page.Items) != 0 {
		t.Fatalf("處理中不含撤銷的來函：%d", len(page.Items))
	}
	page, err = f.module.AuthorityOrders(ctx, AuthorityOrderListInput{State: &revokedState})
	must(t, err)
	if len(page.Items) != 1 || page.Items[0].ID != o.ID {
		t.Fatalf("REVOKED 清單：%+v", page.Items)
	}

	other := f.holdOrder(t, accountID)
	done, err := f.completeOrder(other, nil, f.notifyAll(other))
	must(t, err)
	if len(done.Availability.Revoke) == 0 || done.Availability.Revoke[0] != AuthorityBlockCompleted {
		t.Fatalf("已完成的來函不能撤銷：%v", done.Availability.Revoke)
	}
	_, err = f.module.RevokeAuthorityOrder(ctx, RevokeAuthorityOrderInput{ID: other.ID, AdminID: authorityRegistrar, Action: "/test/RevokeAuthorityOrder", ExpectedVersion: done.Version, Reason: "x"})
	wantBlocked(t, err, "這筆來函已完成。")
}

func TestTargetNoticeAndMeasureEntryAvailabilityAreServerDerived(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	openAccount, openStore := f.open(t)
	closedAccount, closedStore := f.closedStore(t)
	supersededAccount, superseded := f.closedStore(t)
	newer, err := f.seller.Apply(ctx, validApply(supersededAccount))
	must(t, err)
	o := f.createOrder(t, f.orderIn(AuthoritySuspendAccount,
		AuthorityTargetInput{AccountID: openAccount}, AuthorityTargetInput{AccountID: closedAccount}, AuthorityTargetInput{AccountID: supersededAccount}))
	for i, blocks := range o.Availability.RecordNotice {
		if len(blocks) == 0 || blocks[0] != AuthorityBlockNoticeNotWithheld {
			t.Fatalf("完成之前對象 %d 不能記下告知：%v", i, blocks)
		}
	}
	type flags struct{ measure, termination bool }
	want := map[ids.StoreID]flags{openStore.StoreID: {true, true}, closedStore.StoreID: {false, true}, superseded.StoreID: {false, false}, newer.StoreID: {true, true}}
	for _, tgt := range o.Targets {
		for _, st := range tgt.Stores {
			if w := want[st.StoreID]; st.CanCreateMeasure != w.measure || st.CanCreateTermination != w.termination {
				t.Errorf("店家 %s：measure=%v termination=%v，期望 %+v", st.StoreID, st.CanCreateMeasure, st.CanCreateTermination, w)
			}
		}
	}
	_, err = f.module.CreateMeasure(ctx, f.riskFromOrder(closedStore.StoreID, o.ID))
	if err == nil {
		t.Fatal("關閉的店不能建立停權")
	}
	recheck := f.now.Add(72 * time.Hour)
	at := f.now
	done, err := f.completeOrder(o, nil, []TargetNoticeInput{
		{Position: 0, Notice: AuthorityNoticeInput{Kind: AuthorityNoticeWithheld, RecheckOn: &recheck}},
		{Position: 1, Notice: AuthorityNoticeInput{Kind: AuthorityNoticeNotified, NotifiedAt: &at}},
		{Position: 2, Notice: AuthorityNoticeInput{Kind: AuthorityNoticeNotified, NotifiedAt: &at}},
	})
	must(t, err)
	if len(done.Availability.RecordNotice[0]) != 0 || len(done.Availability.RecordNotice[1]) == 0 {
		t.Fatalf("暫不告知的可以記、已告知的不行：%v", done.Availability.RecordNotice)
	}
	_, err = f.module.RecordAuthorityTargetNotice(ctx, RecordAuthorityTargetNoticeInput{
		ID: o.ID, AdminID: authorityCompleter, Action: "/test/RecordAuthorityTargetNotice", ExpectedVersion: done.Version, Position: 1, Notice: AuthorityNoticeInput{Kind: AuthorityNoticeNotified, NotifiedAt: &at},
	})
	wantBlocked(t, err, "這個對象不是暫不告知的狀態，不能再記下告知。")
	_, err = f.module.RecordAuthorityTargetNotice(ctx, RecordAuthorityTargetNoticeInput{
		ID: o.ID, AdminID: authorityCompleter, Action: "/test/RecordAuthorityTargetNotice", ExpectedVersion: done.Version, Position: 0, Notice: AuthorityNoticeInput{Kind: AuthorityNoticeNotified, NotifiedAt: &at},
	})
	must(t, err)
}

func (f *fixture) riskFromOrder(storeID ids.StoreID, order ids.AuthorityOrderID) CreateMeasureInput {
	review := f.now.Add(7 * 24 * time.Hour)
	return CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(7), StoreID: storeID, Kind: MeasureSuspension, Statement: "依主管機關來函暫停", Note: "來函導出", ReviewBy: &review,
		Risk: &RiskBasis{Ground: seller.RiskFraud}, SourceAuthorityOrderID: &order,
	}
}

func TestTwoAdminsRevokingConcurrentlyGetOneSuccessAndOneFailedPrecondition(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, _ := f.open(t)
	o := f.holdOrder(t, accountID)
	admins := []ids.AdminID{authorityRegistrar, authorityCompleter}
	errs := make([]error, len(admins))
	var wg sync.WaitGroup
	for i, admin := range admins {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = f.module.RevokeAuthorityOrder(ctx, RevokeAuthorityOrderInput{ID: o.ID, AdminID: admin, Action: "/test/RevokeAuthorityOrder", ExpectedVersion: o.Version, Reason: "登記錯了"})
		}()
	}
	wg.Wait()
	var ok, blocked int
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case apperr.KindOf(err) == apperr.KindFailedPrecondition:
			blocked++
		default:
			t.Errorf("非預期的錯誤：%v", err)
		}
	}
	if ok != 1 || blocked != 1 {
		t.Fatalf("成功 %d、failed_precondition %d：%v", ok, blocked, errs)
	}
}

func TestAuthorityOrderRecordsAccountsAlreadyErasableAtRegistration(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	erased, live := f.account(t), f.account(t)
	_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE identity.accounts SET deleted_at = $2, erasable_at = $2, self_entered_email = NULL WHERE id = $1", erased, f.now)
	must(t, err)
	o := f.createOrder(t, f.orderIn(AuthorityDataRequest, AuthorityTargetInput{AccountID: erased}, AuthorityTargetInput{AccountID: live}))
	var recorded []ids.AccountID
	rows, err := f.db.Conn(ctx).Query(ctx, "SELECT account_id FROM moderation.authority_order_prepurged_accounts WHERE order_id = $1", o.ID)
	must(t, err)
	defer rows.Close()
	for rows.Next() {
		var id ids.AccountID
		must(t, rows.Scan(&id))
		recorded = append(recorded, id)
	}
	must(t, rows.Err())
	if len(recorded) != 1 || recorded[0] != erased {
		t.Fatalf("登記時已清除 = %v，預期只有 %s", recorded, erased)
	}
	if !o.Targets[0].ClearingStarted || o.Targets[1].ClearingStarted {
		t.Fatalf("來函要標出登記時已開始清除的帳號：%+v", o.Targets)
	}
}

func TestAuthorityTargetStoresFollowCreationTimeNotID(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, smallerID := f.closedStore(t)
	f.tick(-48 * time.Hour)
	largerID, err := f.seller.Apply(ctx, validApply(accountID))
	must(t, err)
	f.setContact(t, largerID.StoreID)
	_, err = sellerfixture.Close(ctx, f.db, f.seller, accountID)
	must(t, err)
	f.tick(72 * time.Hour)
	order := f.createOrder(t, f.orderIn(AuthorityDataRequest, AuthorityTargetInput{AccountID: accountID}))
	stores := f.orderOf(t, order.ID).Targets[0].Stores
	if len(stores) != 2 || stores[0].StoreID != largerID.StoreID || stores[1].StoreID != smallerID.StoreID {
		t.Fatalf("帳號的店家依建立時間舊到新：%+v", stores)
	}
	if stores[0].Target.LatestOfAccount || !stores[1].Target.LatestOfAccount {
		t.Fatalf("最近的 stint 依建立時間：%+v", stores)
	}
}
