//go:build integration

package seller_test

import (
	"context"
	"testing"
	"time"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/shipzone"
)

func profileInput(storeID int64, name string, isDefault bool, zones ...shipzone.Zone) SaveShippingProfileInput {
	return SaveShippingProfileInput{StoreID: storeID, Name: name, IsDefault: isDefault, Zones: zones}
}

func twZone(name string, amount int64, members ...shipzone.Member) shipzone.Zone {
	if len(members) == 0 {
		members = []shipzone.Member{{RegionCode: "TW"}}
	}
	return shipzone.Zone{
		Name: name, HandlingDays: 3, TransitDaysMin: 1, TransitDaysMax: 3, Members: members,
		Rate: shipzone.Rate{Kind: shipzone.RateFlat, Currency: "TWD", Amount: amount},
	}
}

func TestShippingProfileSaveReplacesTheWholeGroupAndBumpsTheVersion(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.exposable(t)
	if configured, err := f.module.ShippingFeeConfigured(ctx, s.StoreID); err != nil || configured {
		t.Fatalf("尚未設定：configured=%v err=%v", configured, err)
	}
	created, err := f.module.SaveShippingProfile(ctx, profileInput(s.StoreID, "一般", true, twZone("台灣", 60)))
	must(t, err)
	if created.Version != 1 || !created.IsDefault || len(created.Zones) != 1 || created.Zones[0].Rate.Amount != 60 {
		t.Fatalf("created = %+v", created)
	}
	if configured, err := f.module.ShippingFeeConfigured(ctx, s.StoreID); err != nil || !configured {
		t.Fatalf("有預設檔：configured=%v err=%v", configured, err)
	}
	in := profileInput(s.StoreID, "一般", true, twZone("本島", 70, shipzone.Member{RegionCode: "TW", AdministrativeArea: "63000"}), twZone("離島", 200, shipzone.Member{RegionCode: "TW", AdministrativeArea: "10016"}))
	in.ProfileID, in.ExpectedVersion = created.ID, created.Version
	updated, err := f.module.SaveShippingProfile(ctx, in)
	must(t, err)
	if updated.Version != 2 || len(updated.Zones) != 2 || updated.Zones[0].Name != "本島" || updated.Zones[1].Rate.Amount != 200 {
		t.Fatalf("updated = %+v", updated)
	}
	var zones int
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT count(*) FROM seller.shipping_zones WHERE profile_id = $1", created.ID).Scan(&zones))
	if zones != 2 {
		t.Fatalf("舊區域要整組換掉：%d", zones)
	}
	in.ExpectedVersion = updated.Version
	same, err := f.module.SaveShippingProfile(ctx, in)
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
	overlap := profileInput(s.StoreID, "一般", true, twZone("台灣", 60), twZone("離島", 200, shipzone.Member{RegionCode: "TW", AdministrativeArea: "10016"}))
	if _, err := f.module.SaveShippingProfile(ctx, overlap); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("成員重疊：%v", err)
	}
	var rows int
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT count(*) FROM seller.shipping_profiles WHERE store_id = $1", s.StoreID).Scan(&rows))
	if rows != 0 {
		t.Fatalf("驗證失敗不能留列：%d", rows)
	}
	created, err := f.module.SaveShippingProfile(ctx, profileInput(s.StoreID, "一般", true, twZone("台灣", 60)))
	must(t, err)
	stale := profileInput(s.StoreID, "一般", true, twZone("台灣", 80))
	stale.ProfileID, stale.ExpectedVersion = created.ID, created.Version+5
	if _, err := f.module.SaveShippingProfile(ctx, stale); apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("版本不符：%v", err)
	}
}

func TestShippingProfileKeepsExactlyOneDefault(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.exposable(t)
	if _, err := f.module.SaveShippingProfile(ctx, profileInput(s.StoreID, "第一個", false, twZone("台灣", 60))); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("第一個設定檔必須是預設：%v", err)
	}
	first, err := f.module.SaveShippingProfile(ctx, profileInput(s.StoreID, "一般", true, twZone("台灣", 60)))
	must(t, err)
	second, err := f.module.SaveShippingProfile(ctx, profileInput(s.StoreID, "大件", true, twZone("台灣", 300)))
	must(t, err)
	got, err := f.module.ShippingProfile(ctx, s.StoreID, first.ID)
	must(t, err)
	if got.IsDefault || got.Version != first.Version+1 || !second.IsDefault {
		t.Fatalf("新預設要取代舊預設：first=%+v second=%+v", got, second)
	}
	demote := profileInput(s.StoreID, "大件", false, twZone("台灣", 300))
	demote.ProfileID, demote.ExpectedVersion = second.ID, second.Version
	if _, err := f.module.SaveShippingProfile(ctx, demote); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("不能把預設檔改成非預設：%v", err)
	}
	if err := f.module.DeleteShippingProfile(ctx, s.StoreID, second.ID, second.Version); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("預設檔不能刪：%v", err)
	}
}

func TestShippingProfileDeleteReleasesProductsAndRemovesRows(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.exposable(t)
	_, err := f.module.SaveShippingProfile(ctx, profileInput(s.StoreID, "一般", true, twZone("台灣", 60)))
	must(t, err)
	extra, err := f.module.SaveShippingProfile(ctx, profileInput(s.StoreID, "大件", false, twZone("台灣", 300)))
	must(t, err)
	if err := f.module.DeleteShippingProfile(ctx, s.StoreID, extra.ID, extra.Version+1); apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("版本不符：%v", err)
	}
	must(t, f.module.DeleteShippingProfile(ctx, s.StoreID, extra.ID, extra.Version))
	var rows int
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT (SELECT count(*) FROM seller.shipping_profiles WHERE store_id = $1) + (SELECT count(*) FROM seller.shipping_zones WHERE profile_id = $2) + (SELECT count(*) FROM seller.shipping_rates r WHERE NOT EXISTS (SELECT 1 FROM seller.shipping_zones z WHERE z.zone_id = r.zone_id))", s.StoreID, extra.ID).Scan(&rows))
	if rows != 1 {
		t.Fatalf("只剩預設檔：%d", rows)
	}
}

func TestShippingProfileWritesRequireStorefrontWriteAndStayInTheirStore(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	in := func(id int64) SaveShippingProfileInput { return profileInput(id, "一般", true, twZone("台灣", 60)) }
	_, unapproved := f.open(t)
	if _, err := f.module.SaveShippingProfile(ctx, in(unapproved.StoreID)); err != nil {
		t.Fatalf("尚未完成收款開通仍可設定運費：%v", err)
	}
	_, suspended := f.exposable(t)
	f.suspend(t, suspended.StoreID)
	if _, err := f.module.SaveShippingProfile(ctx, in(suspended.StoreID)); apperr.KindOf(err) != apperr.KindPermissionDenied {
		t.Fatalf("停權：%v", err)
	}
	accountID, pendingDeletion := f.open(t)
	f.beginDeletion(t, accountID, pendingDeletion.StoreID)
	if _, err := f.module.SaveShippingProfile(ctx, in(pendingDeletion.StoreID)); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("等待刪除：%v", err)
	}
	if _, err := f.module.SaveShippingProfile(ctx, in(suspended.StoreID+100000)); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("店家不存在：%v", err)
	}
	_, other := f.exposable(t)
	if profiles, err := f.module.ShippingProfiles(ctx, other.StoreID); err != nil || len(profiles) != 0 {
		t.Fatalf("另一家店不能有設定：%+v %v", profiles, err)
	}
	created, err := f.module.SaveShippingProfile(ctx, in(unapproved.StoreID))
	must(t, err)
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
	flat.Rate.FreeShippingThreshold = ptr(int64(500))
	def, err := f.module.SaveShippingProfile(ctx, profileInput(s.StoreID, "一般", true, flat))
	must(t, err)
	perItem := twZone("台灣", 300)
	perItem.Rate.Kind, perItem.Rate.AdditionalItemAmount = shipzone.RatePerItem, 100
	big, err := f.module.SaveShippingProfile(ctx, profileInput(s.StoreID, "大件", false, perItem))
	must(t, err)
	q, err := f.module.QuoteStoreShippingFee(ctx, s.StoreID, lines, tw)
	must(t, err)
	if q.Total != 60 || len(q.Profiles) != 1 || q.Profiles[0].ProfileID != def.ID || *q.Profiles[0].FreeShippingRemaining != 400 {
		t.Fatalf("只有預設檔：%+v", q)
	}
	q, err = f.module.QuoteStoreShippingFee(ctx, s.StoreID, []ShippingQuoteLine{
		{Quantity: 1, Subtotal: 500},
		{ShippingProfileID: &big.ID, Quantity: 3, Subtotal: 900},
	}, tw)
	must(t, err)
	if q.Total != 500 || len(q.Profiles) != 2 || q.Profiles[0].Fee != 0 || q.Profiles[1].Fee != 500 || q.Currency != "TWD" {
		t.Fatalf("多個設定檔各自計價相加：%+v", q)
	}
	_, err = f.module.QuoteStoreShippingFee(ctx, s.StoreID, lines, postaladdr.Address{RegionCode: "JP"})
	ae := apperrOf(t, err)
	if ae.Reason != apperr.ReasonDestinationNotServed {
		t.Fatalf("未涵蓋的目的地：%v", err)
	}
	_, other := f.exposable(t)
	if _, err := f.module.QuoteStoreShippingFee(ctx, other.StoreID, []ShippingQuoteLine{{ShippingProfileID: &def.ID, Quantity: 1, Subtotal: 1}}, tw); err == nil {
		t.Fatal("別家店的設定檔不能拿來報價")
	}
}

func TestShippingProfileDeleteWaitsForAProductWriteThatChecksTheProfile(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.exposable(t)
	_, err := f.module.SaveShippingProfile(ctx, profileInput(s.StoreID, "一般", true, twZone("台灣", 60)))
	must(t, err)
	extra, err := f.module.SaveShippingProfile(ctx, profileInput(s.StoreID, "大件", false, twZone("台灣", 300)))
	must(t, err)

	deleted := make(chan error, 1)
	var present bool
	must(t, f.db.InTx(ctx, func(txCtx context.Context) error {
		ok, err := f.module.ShippingProfileInStore(txCtx, s.StoreID, extra.ID)
		if err != nil {
			return err
		}
		present = ok
		go func() {
			deleted <- f.module.DeleteShippingProfile(ctx, s.StoreID, extra.ID, extra.Version)
		}()
		select {
		case err := <-deleted:
			t.Errorf("商品存檔還沒提交時刪除不該完成：%v", err)
			deleted <- err
		case <-time.After(750 * time.Millisecond):
		}
		return nil
	}))
	if !present {
		t.Fatal("檢查時設定檔存在")
	}
	select {
	case err := <-deleted:
		if err != nil {
			t.Fatalf("提交後刪除要完成：%v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("提交後刪除仍卡住")
	}
	if ok, err := f.module.ShippingProfileInStore(ctx, s.StoreID, extra.ID); err != nil || ok {
		t.Fatalf("刪除後設定檔不存在：ok=%v err=%v", ok, err)
	}
}
