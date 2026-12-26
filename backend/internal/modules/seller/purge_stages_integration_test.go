//go:build integration

package seller_test

import (
	"context"
	"testing"
	"time"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func TestRetirementAtThirtyDaysAndPersonalDataPurgeAtOneHundredEightyFourDays(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.exposable(t)
	_, err := f.db.Conn(ctx).Exec(ctx, `UPDATE seller.stores SET description='自家種的蔬果', prize='優良農民', website_url='https://farm.example.invalid' WHERE store_id=$1`, s.StoreID)
	must(t, err)
	_, err = f.db.Conn(ctx).Exec(ctx, `UPDATE seller.kyc_applications SET website_url='https://farm.example.invalid' WHERE store_id=$1`, s.StoreID)
	must(t, err)
	retired := record[StoreRetired](f)
	_, err = sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	closedAt := f.now

	f.now = closedAt.Add(StoreRetireAfter)
	if _, err := f.module.PurgePII(ctx); err != nil || f.retired(t, s.StoreID) || len(retired.all()) != 0 {
		t.Fatalf("剛好 30 天不退場：err=%v retired=%v", err, f.retired(t, s.StoreID))
	}
	f.now = closedAt.Add(StoreRetireAfter + time.Second)
	n, err := f.module.PurgePII(ctx)
	must(t, err)
	if n != 0 || !f.retired(t, s.StoreID) || f.purged(t, s.StoreID) {
		t.Fatalf("30 天後一秒退場、不清個資：n=%d retired=%v purged=%v", n, f.retired(t, s.StoreID), f.purged(t, s.StoreID))
	}
	row := f.row(t, "stores", "store_id", s.StoreID)
	for _, c := range []string{"description", "prize", "website_url", "logo_key", "logo_asset_id", "cover_key", "cover_asset_id"} {
		if row[c] != nil {
			t.Errorf("退場要清掉公開內容 %s：%v", c, row[c])
		}
	}
	for _, c := range []string{"store_name", "contact_phone", "contact_name", "contact_mobile", "support_email", "region_code", "postal_code", "administrative_area", "locality", "address_line1"} {
		if row[c] == nil {
			t.Errorf("退場不清註冊資料 %s", c)
		}
	}
	if f.row(t, "kyc_applications", "store_id", s.StoreID)["website_url"] == nil {
		t.Error("退場不清 KYC")
	}
	if events := retired.all(); len(events) != 1 || events[0].StoreID != s.StoreID || !events[0].OccurredAt.Equal(f.now) {
		t.Fatalf("退場發一次 StoreRetired：%+v", events)
	}

	f.now = closedAt.Add(retention.Period(retention.StoreClosure))
	if n, err := f.module.PurgePII(ctx); err != nil || n != 0 || f.purged(t, s.StoreID) {
		t.Fatalf("剛好 184 天不清個資：n=%d err=%v", n, err)
	}
	f.now = closedAt.Add(retention.Period(retention.StoreClosure) + time.Second)
	if n, err := f.module.PurgePII(ctx); err != nil || n != 1 || !f.purged(t, s.StoreID) {
		t.Fatalf("184 天後一秒清個資：n=%d err=%v", n, err)
	}
	row = f.row(t, "stores", "store_id", s.StoreID)
	for _, c := range []string{"store_name", "contact_phone", "contact_name", "contact_mobile", "support_email", "region_code", "postal_code", "administrative_area", "locality", "address_line1", "address_line2"} {
		if row[c] != nil {
			t.Errorf("第二段要清掉 %s", c)
		}
	}
	if f.row(t, "kyc_applications", "store_id", s.StoreID)["website_url"] != nil {
		t.Error("第二段要清 KYC")
	}
	if len(retired.all()) != 1 {
		t.Fatalf("StoreRetired 只在退場發一次：%d", len(retired.all()))
	}
}

func TestRetirementAndPurgeSchemaConstraints(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.exposable(t)
	_, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	for name, c := range map[string]struct{ constraint, sql string }{
		"退場沒有清說明":  {"stores_retired_check", "UPDATE seller.stores SET retired_at=now(), logo_key=NULL, logo_asset_id=NULL, cover_key=NULL, cover_asset_id=NULL, prize=NULL, website_url=NULL, description='x' WHERE store_id=$1"},
		"退場沒有釋放圖片": {"stores_closed_images_check", "UPDATE seller.stores SET retired_at=now(), description=NULL, prize=NULL, website_url=NULL WHERE store_id=$1"},
		"沒有退場就清個資": {"stores_pii_purged_check", "UPDATE seller.stores SET pii_purged_at=now(), store_name=NULL, contact_phone=NULL, contact_name=NULL, contact_mobile=NULL, support_email=NULL, region_code=NULL, postal_code=NULL, administrative_area=NULL, locality=NULL, address_line1=NULL, address_line2=NULL WHERE store_id=$1"},
	} {
		f.wantViolates(t, name, c.constraint, c.sql, s.StoreID)
	}
}

func TestARetiredStoreIsNeverReopened(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s, m := f.terminated(t, GroundCeasedBusiness)
	deadline := m.StartsAt.Add(4416 * time.Hour)
	f.now = deadline.Add(time.Second)
	_, err := f.module.PurgePII(ctx)
	must(t, err)
	if !f.retired(t, s.StoreID) {
		t.Fatal("申覆期限之後要退場")
	}
	f.revoke(t, m)
	if got := f.storeRow(t, s.StoreID); got.Status != Closed {
		t.Fatalf("已退場的店撤銷終止之後仍是關閉：%+v", got.Status)
	}
}
