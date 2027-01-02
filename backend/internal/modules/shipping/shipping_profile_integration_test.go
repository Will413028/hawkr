//go:build integration

package shipping_test

import (
	"uuid"

	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	. "github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
)

var taipei = postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000010"}

func (f *fixture) standardOption(t *testing.T, storeID ids.StoreID) ids.ShippingOptionID {
	t.Helper()
	options, err := f.module.ShippingOptions(context.Background(), storeID)
	must(t, err)
	if len(options) == 0 {
		t.Fatalf("店家 %s 沒有寄送選項", storeID)
	}
	return options[0].ID
}

func (f *fixture) profileInput(t *testing.T, storeID ids.StoreID, name string, isDefault bool, zones ...Zone) ShippingProfileInput {
	t.Helper()
	option := f.standardOption(t, storeID)
	zones = slices.Clone(zones)
	for i := range zones {
		zones[i].Rates = slices.Clone(zones[i].Rates)
		for j := range zones[i].Rates {
			if zones[i].Rates[j].OptionID.IsZero() {
				zones[i].Rates[j].OptionID = option
			}
		}
	}
	return ShippingProfileInput{StoreID: storeID, Name: name, IsDefault: isDefault, HandlingDays: 3, Zones: zones}
}

func twZone(name string, amount int64, members ...Member) Zone {
	if len(members) == 0 {
		members = []Member{{RegionCode: "TW"}}
	}
	return Zone{
		Name: name, Members: members,
		Rates: []Rate{{Kind: RateFlat, Currency: "TWD", Amount: amount, TransitDaysMin: 1, TransitDaysMax: 3}},
	}
}

func TestShippingProfileUpdateReplacesTheWholeGroupAndBumpsTheVersion(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.exposable(t)
	if configured, err := f.module.ShippingFeeConfigured(ctx, s.StoreID); err != nil || configured {
		t.Fatalf("尚未設定：configured=%v err=%v", configured, err)
	}
	created, err := f.module.CreateShippingProfile(ctx, f.profileInput(t, s.StoreID, "一般", true, twZone("台灣", 60)))
	must(t, err)
	if created.Version != 1 || !created.IsDefault || len(created.Zones) != 1 || created.Zones[0].Rates[0].Amount != 60 {
		t.Fatalf("created = %+v", created)
	}
	if configured, err := f.module.ShippingFeeConfigured(ctx, s.StoreID); err != nil || !configured {
		t.Fatalf("有預設檔：configured=%v err=%v", configured, err)
	}
	in := f.profileInput(t, s.StoreID, "一般", true, twZone("本島", 70, Member{RegionCode: "TW", AdministrativeArea: "63000"}), twZone("離島", 200, Member{RegionCode: "TW", AdministrativeArea: "10016"}))
	in.ProfileID, in.ExpectedVersion = created.ID, created.Version
	updated, err := f.module.UpdateShippingProfile(ctx, in)
	must(t, err)
	if updated.Version != 2 || len(updated.Zones) != 2 || updated.Zones[0].Name != "本島" || updated.Zones[1].Rates[0].Amount != 200 {
		t.Fatalf("updated = %+v", updated)
	}
	var zones int
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT count(*) FROM shipping.shipping_zones WHERE profile_id = $1", created.ID).Scan(&zones))
	if zones != 2 {
		t.Fatalf("舊區域要整組換掉：%d", zones)
	}
	in.ExpectedVersion = updated.Version
	same, err := f.module.UpdateShippingProfile(ctx, in)
	must(t, err)
	if same.Version != 2 {
		t.Fatalf("內容相同不寫入：version = %d", same.Version)
	}
}

func TestShippingProfileRejectsOverlapsAndStaleVersions(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.exposable(t)
	overlap := f.profileInput(t, s.StoreID, "一般", true, twZone("台灣", 60), twZone("離島", 200, Member{RegionCode: "TW", AdministrativeArea: "10016"}))
	if _, err := f.module.CreateShippingProfile(ctx, overlap); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("成員重疊：%v", err)
	}
	var rows int
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT count(*) FROM shipping.shipping_profiles WHERE store_id = $1", s.StoreID).Scan(&rows))
	if rows != 0 {
		t.Fatalf("驗證失敗不能留列：%d", rows)
	}
	created, err := f.module.CreateShippingProfile(ctx, f.profileInput(t, s.StoreID, "一般", true, twZone("台灣", 60)))
	must(t, err)
	stale := f.profileInput(t, s.StoreID, "一般", true, twZone("台灣", 80))
	stale.ProfileID, stale.ExpectedVersion = created.ID, created.Version+5
	if _, err := f.module.UpdateShippingProfile(ctx, stale); apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("版本不符：%v", err)
	}
	unversioned := f.profileInput(t, s.StoreID, "一般", true, twZone("台灣", 80))
	unversioned.ProfileID = created.ID
	if _, err := f.module.UpdateShippingProfile(ctx, unversioned); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("更新沒帶版本：%v", err)
	}
}

func TestShippingProfileKeepsExactlyOneDefault(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.exposable(t)
	if _, err := f.module.CreateShippingProfile(ctx, f.profileInput(t, s.StoreID, "第一個", false, twZone("台灣", 60))); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("第一個設定檔必須是預設：%v", err)
	}
	first, err := f.module.CreateShippingProfile(ctx, f.profileInput(t, s.StoreID, "一般", true, twZone("台灣", 60)))
	must(t, err)
	second, err := f.module.CreateShippingProfile(ctx, f.profileInput(t, s.StoreID, "大件", true, twZone("台灣", 300)))
	must(t, err)
	got, err := f.module.ShippingProfile(ctx, s.StoreID, first.ID)
	must(t, err)
	if got.IsDefault || got.Version != first.Version+1 || !second.IsDefault {
		t.Fatalf("新預設要取代舊預設：first=%+v second=%+v", got, second)
	}
	listed, err := f.module.ShippingProfiles(ctx, s.StoreID)
	must(t, err)
	current, err := f.module.ShippingProfile(ctx, s.StoreID, second.ID)
	must(t, err)
	if !reflect.DeepEqual(listed, []ShippingProfile{current, got}) || current.CreatedAt.IsZero() || current.UpdatedAt.IsZero() || len(current.Zones) != 1 {
		t.Fatalf("列表要回本店每個設定檔、預設在前、內容與單筆讀取相同：%+v", listed)
	}
	demote := f.profileInput(t, s.StoreID, "大件", false, twZone("台灣", 300))
	demote.ProfileID, demote.ExpectedVersion = second.ID, second.Version
	if _, err := f.module.UpdateShippingProfile(ctx, demote); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("不能把預設檔改成非預設：%v", err)
	}
	if err := f.module.DeleteShippingProfile(ctx, s.StoreID, second.ID, second.Version); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("預設檔不能刪：%v", err)
	}
}

func (f *fixture) profileDeletions() *recorded[ShippingProfileDeleted] {
	r := &recorded[ShippingProfileDeleted]{}
	events.SubscribeNamed(f.bus, ShippingProfileCatalogSubscriber, func(_ context.Context, e ShippingProfileDeleted) error {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.items = append(r.items, e)
		return nil
	})
	return r
}

func TestShippingProfileDeleteFailsAndKeepsTheRowsWhenNoCatalogSubscriberIsWired(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.exposable(t)
	_, err := f.module.CreateShippingProfile(ctx, f.profileInput(t, s.StoreID, "一般", true, twZone("台灣", 60)))
	must(t, err)
	extra, err := f.module.CreateShippingProfile(ctx, f.profileInput(t, s.StoreID, "大件", false, twZone("台灣", 300)))
	must(t, err)
	if err := f.module.DeleteShippingProfile(ctx, s.StoreID, extra.ID, extra.Version); !errors.Is(err, events.ErrNoSubscriber) {
		t.Fatalf("沒有 catalog 訂閱者時刪除要失敗：%v", err)
	}
	if _, err := f.module.ShippingProfile(ctx, s.StoreID, extra.ID); err != nil {
		t.Fatalf("失敗的刪除不能留下半套狀態：%v", err)
	}
}

func TestShippingProfileDeleteReleasesProductsAndRemovesRows(t *testing.T) {
	t.Parallel()
	f := setup(t)
	deleted := f.profileDeletions()
	ctx := context.Background()
	_, s := f.exposable(t)
	_, err := f.module.CreateShippingProfile(ctx, f.profileInput(t, s.StoreID, "一般", true, twZone("台灣", 60)))
	must(t, err)
	extra, err := f.module.CreateShippingProfile(ctx, f.profileInput(t, s.StoreID, "大件", false, twZone("台灣", 300)))
	must(t, err)
	if err := f.module.DeleteShippingProfile(ctx, s.StoreID, extra.ID, extra.Version+1); apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("版本不符：%v", err)
	}
	if got := deleted.all(); len(got) != 0 {
		t.Fatalf("失敗的刪除不能發事件：%+v", got)
	}
	must(t, f.module.DeleteShippingProfile(ctx, s.StoreID, extra.ID, extra.Version))
	if got := deleted.all(); len(got) != 1 || got[0] != (ShippingProfileDeleted{StoreID: s.StoreID, ProfileID: extra.ID}) {
		t.Fatalf("刪除要在同一個 transaction 發出 ShippingProfileDeleted：%+v", got)
	}
	var rows int
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT (SELECT count(*) FROM shipping.shipping_profiles WHERE store_id = $1) + (SELECT count(*) FROM shipping.shipping_zones WHERE profile_id = $2) + (SELECT count(*) FROM shipping.shipping_rates r WHERE NOT EXISTS (SELECT 1 FROM shipping.shipping_zones z WHERE z.zone_id = r.zone_id))", s.StoreID, extra.ID).Scan(&rows))
	if rows != 1 {
		t.Fatalf("只剩預設檔：%d", rows)
	}
}

func TestShippingProfileWritesRequireStorefrontWriteAndStayInTheirStore(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	in := func(id ids.StoreID) ShippingProfileInput {
		return f.profileInput(t, id, "一般", true, twZone("台灣", 60))
	}
	_, unapproved := f.open(t)
	created, err := f.module.CreateShippingProfile(ctx, in(unapproved.StoreID))
	if err != nil {
		t.Fatalf("尚未完成收款開通仍可設定運費：%v", err)
	}
	_, suspended := f.exposable(t)
	f.suspend(t, suspended.StoreID)
	if _, err := f.module.CreateShippingProfile(ctx, in(suspended.StoreID)); apperr.KindOf(err) != apperr.KindPermissionDenied {
		t.Fatalf("停權：%v", err)
	}
	accountID, pendingDeletion := f.open(t)
	f.beginDeletion(t, accountID, pendingDeletion.StoreID)
	if _, err := f.module.CreateShippingProfile(ctx, in(pendingDeletion.StoreID)); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("等待刪除：%v", err)
	}
	missing := in(suspended.StoreID)
	missing.StoreID = ids.New[ids.StoreID](uuid.NewV7)
	if _, err := f.module.CreateShippingProfile(ctx, missing); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("店家不存在：%v", err)
	}
	_, other := f.exposable(t)
	if profiles, err := f.module.ShippingProfiles(ctx, other.StoreID); err != nil || len(profiles) != 0 {
		t.Fatalf("另一家店不能有設定：%+v %v", profiles, err)
	}
	if _, err := f.module.ShippingProfile(ctx, other.StoreID, created.ID); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("不能讀別家店的設定檔：%v", err)
	}
	if ok, err := f.module.ShippingProfileInStore(ctx, other.StoreID, created.ID); err != nil || ok {
		t.Fatalf("ShippingProfileInStore 跨店：%v %v", ok, err)
	}
}

func TestQuoteStoreShippingFeeAddsEveryProfileAndRefusesUnservedDestinations(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.exposable(t)
	tw := postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000010"}
	lines := []ShippingQuoteLine{{Quantity: 1, Subtotal: 100}}
	if _, err := f.module.QuoteStoreShippingFee(ctx, s.StoreID, lines, tw); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("未設定的店家報價：%v", err)
	}
	flat := twZone("台灣", 60)
	flat.Rates[0].FreeShippingThreshold = ptr(int64(500))
	def, err := f.module.CreateShippingProfile(ctx, f.profileInput(t, s.StoreID, "一般", true, flat))
	must(t, err)
	perItem := twZone("台灣", 300)
	perItem.Rates[0].Kind, perItem.Rates[0].AdditionalItemAmount = RatePerItem, 100
	big, err := f.module.CreateShippingProfile(ctx, f.profileInput(t, s.StoreID, "大件", false, perItem))
	must(t, err)
	q, err := f.module.QuoteStoreShippingFee(ctx, s.StoreID, lines, tw)
	must(t, err)
	if len(q.Options) != 1 || q.Options[0].Fee != 60 || len(q.Options[0].Profiles) != 1 || q.Options[0].Profiles[0].ProfileID != def.ID || *q.Options[0].Profiles[0].FreeShippingRemaining != 400 {
		t.Fatalf("只有預設檔：%+v", q)
	}
	q, err = f.module.QuoteStoreShippingFee(ctx, s.StoreID, []ShippingQuoteLine{
		{Quantity: 1, Subtotal: 300},
		{ShippingProfileID: &big.ID, Quantity: 3, Subtotal: 900},
	}, tw)
	must(t, err)
	if len(q.Options) != 1 || q.Options[0].Fee != 560 || len(q.Options[0].Profiles) != 2 || q.Options[0].Profiles[0].Fee != 60 || q.Options[0].Profiles[1].Fee != 500 || q.Currency != "TWD" {
		t.Fatalf("多個設定檔各自計價相加：%+v", q)
	}
	_, err = f.module.QuoteStoreShippingFee(ctx, s.StoreID, lines, postaladdr.Address{RegionCode: "JP"})
	ae := apperrOf(t, err)
	if ae.Reason != apperr.ReasonDestinationNotServed {
		t.Fatalf("未涵蓋的目的地：%v", err)
	}
	_, other := f.exposable(t)
	foreign := []ShippingQuoteLine{{ShippingProfileID: &def.ID, Quantity: 1, Subtotal: 1}}
	_, err = f.module.QuoteStoreShippingFee(ctx, other.StoreID, foreign, tw)
	if reason := apperrOf(t, err).Reason; reason != apperr.ReasonShippingFeeNotConfigured {
		t.Fatalf("沒有預設檔的店家不能用別家店的設定檔報價：%v", err)
	}
	own, err := f.module.CreateShippingProfile(ctx, f.profileInput(t, other.StoreID, "一般", true, twZone("台灣", 90)))
	must(t, err)
	q, err = f.module.QuoteStoreShippingFee(ctx, other.StoreID, foreign, tw)
	must(t, err)
	if q.Options[0].Fee != 90 || q.Options[0].Profiles[0].ProfileID != own.ID {
		t.Fatalf("別家店的設定檔不能拿來報價，改用本店預設：%+v", q)
	}
}

func TestAProductWriteThatChecksAProfileDoesNotBlockItsDeletionAndTheStaleReferenceQuotesTheDefault(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.profileDeletions()
	ctx := context.Background()
	_, s := f.exposable(t)
	def, err := f.module.CreateShippingProfile(ctx, f.profileInput(t, s.StoreID, "一般", true, twZone("台灣", 60)))
	must(t, err)
	extra, err := f.module.CreateShippingProfile(ctx, f.profileInput(t, s.StoreID, "大件", false, twZone("台灣", 300)))
	must(t, err)
	must(t, f.db.InTx(ctx, func(txCtx context.Context) error {
		ok, err := f.module.ShippingProfileInStore(txCtx, s.StoreID, extra.ID)
		if err != nil {
			return err
		}
		if !ok {
			t.Error("檢查時設定檔存在")
		}
		limited, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		return f.module.DeleteShippingProfile(limited, s.StoreID, extra.ID, extra.Version)
	}))
	q, err := f.module.QuoteStoreShippingFee(ctx, s.StoreID, []ShippingQuoteLine{{ShippingProfileID: &extra.ID, Quantity: 1, Subtotal: 100}}, taipei)
	must(t, err)
	if len(q.Options) != 1 || q.Options[0].Fee != 60 || q.Options[0].Profiles[0].ProfileID != def.ID {
		t.Fatalf("已刪的設定檔要改用預設：%+v", q)
	}
}

func (f *fixture) newOption(t *testing.T, storeID ids.StoreID, name string) ShippingOption {
	t.Helper()
	o, err := f.module.CreateShippingOption(context.Background(), ShippingOptionInput{StoreID: storeID, Name: name})
	must(t, err)
	return o
}

func twoOptionZone(name string, std, express int64, expressOption ids.ShippingOptionID) Zone {
	z := twZone(name, std)
	z.Rates = append(z.Rates, Rate{OptionID: expressOption, Kind: RateFlat, Currency: "TWD", Amount: express, TransitDaysMin: 1, TransitDaysMax: 1})
	return z
}

func TestANewStoreStartsWithOneStandardShippingOption(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, s := f.open(t)
	options, err := f.module.ShippingOptions(context.Background(), s.StoreID)
	must(t, err)
	if len(options) != 1 || options[0].Name != "標準運費" || options[0].Version != 1 || options[0].ZoneCount != 0 {
		t.Fatalf("options = %+v", options)
	}
}

func TestShippingOptionsAreRenamedWithoutChangingTheirIdentity(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.exposable(t)
	std := f.standardOption(t, s.StoreID)
	express := f.newOption(t, s.StoreID, "快遞")
	if _, err := f.module.CreateShippingOption(ctx, ShippingOptionInput{StoreID: s.StoreID, Name: "快遞"}); apperr.KindOf(err) != apperr.KindAlreadyExists {
		t.Fatalf("同名：%v", err)
	}
	for _, name := range []string{"", " 快遞", strings.Repeat("a", 51)} {
		if _, err := f.module.CreateShippingOption(ctx, ShippingOptionInput{StoreID: s.StoreID, Name: name}); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Fatalf("名稱 %q：%v", name, err)
		}
	}
	profile, err := f.module.CreateShippingProfile(ctx, f.profileInput(t, s.StoreID, "一般", true, twoOptionZone("台灣", 60, 150, express.ID)))
	must(t, err)
	renamed, err := f.module.UpdateShippingOption(ctx, ShippingOptionInput{StoreID: s.StoreID, OptionID: express.ID, ExpectedVersion: express.Version, Name: "隔日快遞"})
	must(t, err)
	if renamed.ID != express.ID || renamed.Name != "隔日快遞" || renamed.Version != express.Version+1 || renamed.ZoneCount != 1 {
		t.Fatalf("renamed = %+v", renamed)
	}
	got, err := f.module.ShippingProfile(ctx, s.StoreID, profile.ID)
	must(t, err)
	if got.Version != profile.Version || got.Zones[0].Rates[1].OptionID != express.ID {
		t.Fatalf("改名不動設定檔與費率的鍵：%+v", got)
	}
	if _, err := f.module.UpdateShippingOption(ctx, ShippingOptionInput{StoreID: s.StoreID, OptionID: express.ID, ExpectedVersion: express.Version, Name: "又改"}); apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("版本不符：%v", err)
	}
	if _, err := f.module.UpdateShippingOption(ctx, ShippingOptionInput{StoreID: s.StoreID, OptionID: express.ID, ExpectedVersion: renamed.Version, Name: "標準運費"}); apperr.KindOf(err) != apperr.KindAlreadyExists {
		t.Fatalf("改成同名：%v", err)
	}
	_, other := f.exposable(t)
	if _, err := f.module.UpdateShippingOption(ctx, ShippingOptionInput{StoreID: other.StoreID, OptionID: std, ExpectedVersion: 1, Name: "偷改"}); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("不能改別家店的選項：%v", err)
	}
}

func TestShippingOptionsAreCappedPerStore(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.exposable(t)
	for i := 1; i < MaxOptionsPerStore; i++ {
		f.newOption(t, s.StoreID, fmt.Sprintf("選項 %d", i))
	}
	if _, err := f.module.CreateShippingOption(ctx, ShippingOptionInput{StoreID: s.StoreID, Name: "多一個"}); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("第 11 個：%v", err)
	}
}

func TestDeletingAShippingOptionRemovesItsRatesAndBumpsTheProfilesThatUsedIt(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.profileDeletions()
	ctx := context.Background()
	_, s := f.exposable(t)
	express := f.newOption(t, s.StoreID, "快遞")
	profile, err := f.module.CreateShippingProfile(ctx, f.profileInput(t, s.StoreID, "一般", true, twoOptionZone("台灣", 60, 150, express.ID)))
	must(t, err)
	if err := f.module.DeleteShippingOption(ctx, s.StoreID, express.ID, express.Version+1); apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("版本不符：%v", err)
	}
	must(t, f.module.DeleteShippingOption(ctx, s.StoreID, express.ID, express.Version))
	got, err := f.module.ShippingProfile(ctx, s.StoreID, profile.ID)
	must(t, err)
	if len(got.Zones[0].Rates) != 1 || got.Zones[0].Rates[0].OptionID == express.ID || got.Version != profile.Version+1 {
		t.Fatalf("費率一併移除且設定檔版本加一：%+v", got)
	}
	options, err := f.module.ShippingOptions(ctx, s.StoreID)
	must(t, err)
	if len(options) != 1 {
		t.Fatalf("options = %+v", options)
	}
}

func TestShippingOptionDeleteRefusesTheLastOptionAndOptionsThatWouldEmptyAZone(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.profileDeletions()
	ctx := context.Background()
	_, s := f.exposable(t)
	std := f.standardOption(t, s.StoreID)
	only, err := f.module.ShippingOptions(ctx, s.StoreID)
	must(t, err)
	if err := f.module.DeleteShippingOption(ctx, s.StoreID, std, only[0].Version); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("最後一個選項不能刪：%v", err)
	}
	express := f.newOption(t, s.StoreID, "快遞")
	zone := twZone("快遞專區", 150, Member{RegionCode: "JP"})
	zone.Rates[0].OptionID = express.ID
	_, err = f.module.CreateShippingProfile(ctx, f.profileInput(t, s.StoreID, "一般", true, twZone("台灣", 60), zone))
	must(t, err)
	if err := f.module.DeleteShippingOption(ctx, s.StoreID, express.ID, express.Version); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("有區域只提供這個選項：%v", err)
	}
	var rates int
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT count(*) FROM shipping.shipping_rates WHERE option_id = $1", express.ID).Scan(&rates))
	if rates != 1 {
		t.Fatalf("被拒絕的刪除不能動費率：%d", rates)
	}
}

func TestShippingProfileRatesMustUseOptionsOfTheSameStore(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.exposable(t)
	_, other := f.exposable(t)
	foreign := f.standardOption(t, other.StoreID)
	zone := twZone("台灣", 60)
	zone.Rates[0].OptionID = foreign
	_, err := f.module.CreateShippingProfile(ctx, f.profileInput(t, s.StoreID, "一般", true, zone))
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("別家店的選項：%v", err)
	}
	gone := twZone("台灣", 60)
	gone.Rates[0].OptionID = ids.New[ids.ShippingOptionID](uuid.NewV7)
	if _, err := f.module.CreateShippingProfile(ctx, f.profileInput(t, s.StoreID, "一般", true, gone)); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("不存在的選項：%v", err)
	}
}

func TestQuoteStoreShippingFeeMergesProfilesByOptionAndSynthesizesCombined(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.exposable(t)
	std := f.standardOption(t, s.StoreID)
	express := f.newOption(t, s.StoreID, "快遞")
	pickup := f.newOption(t, s.StoreID, "超商")
	tw := postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000010"}

	small := f.profileInput(t, s.StoreID, "一般", true, twoOptionZone("台灣", 60, 150, express.ID))
	small.HandlingDays = 2
	def, err := f.module.CreateShippingProfile(ctx, small)
	must(t, err)
	large := f.profileInput(t, s.StoreID, "大件", false, twoOptionZone("台灣", 300, 450, express.ID))
	large.HandlingDays = 6
	big, err := f.module.CreateShippingProfile(ctx, large)
	must(t, err)
	q, err := f.module.QuoteStoreShippingFee(ctx, s.StoreID, []ShippingQuoteLine{
		{Quantity: 1, Subtotal: 100},
		{ShippingProfileID: &big.ID, Quantity: 1, Subtotal: 900},
	}, tw)
	must(t, err)
	if len(q.Options) != 2 || q.HandlingDays != 6 {
		t.Fatalf("共同選項依 option_id 合併、處理天數取最大：%+v", q)
	}
	if q.Options[0].OptionID != std || q.Options[0].Fee != 360 || q.Options[1].OptionID != express.ID || q.Options[1].Fee != 600 || q.Options[1].Name != "快遞" {
		t.Fatalf("options = %+v", q.Options)
	}
	if p := q.Options[1].Profiles; len(p) != 2 || p[0].ProfileID != def.ID || p[0].HandlingDays != 2 || p[1].ProfileID != big.ID || p[1].HandlingDays != 6 {
		t.Fatalf("各設定檔的明細：%+v", p)
	}

	pickupZone := twZone("台灣", 80)
	pickupZone.Rates[0].OptionID = pickup.ID
	third := f.profileInput(t, s.StoreID, "超商專用", false, pickupZone)
	only, err := f.module.CreateShippingProfile(ctx, third)
	must(t, err)
	q, err = f.module.QuoteStoreShippingFee(ctx, s.StoreID, []ShippingQuoteLine{
		{Quantity: 1, Subtotal: 100},
		{ShippingProfileID: &only.ID, Quantity: 1, Subtotal: 100},
	}, tw)
	must(t, err)
	if len(q.Options) != 1 || !q.Options[0].Combined || q.Options[0].Handle != CombinedOptionHandle || !q.Options[0].OptionID.IsZero() || q.Options[0].Fee != 140 {
		t.Fatalf("沒有共同選項：各設定檔最便宜者加總 60 + 80：%+v", q.Options)
	}
}
