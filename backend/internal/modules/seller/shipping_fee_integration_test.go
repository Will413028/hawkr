//go:build integration

package seller_test

import (
	"context"
	"regexp"
	"strconv"
	"testing"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func fee(v int64) *int64 { return &v }

func TestShippingFeeSettingsRoundTrip(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.exposable(t)

	if got, err := f.module.ShippingFee(ctx, s.StoreID); apperr.KindOf(err) != apperr.KindNotFound || got != nil {
		t.Fatalf("尚未設定要回 not_found：%+v %v", got, err)
	}
	if configured, err := f.module.ShippingFeeConfigured(ctx, s.StoreID); err != nil || configured {
		t.Fatalf("尚未設定：configured=%v err=%v", configured, err)
	}
	created, err := f.module.SaveShippingFee(ctx, SaveShippingFeeInput{StoreID: s.StoreID, Rule: ShippingFeeRule{FlatFee: 0, HandlingDays: 3}})
	must(t, err)
	if configured, err := f.module.ShippingFeeConfigured(ctx, s.StoreID); err != nil || !configured {
		t.Fatalf("已設定：configured=%v err=%v", configured, err)
	}
	if created.Version != 1 || created.Rule.FlatFee != 0 || created.Rule.FreeShippingThreshold != nil || created.Rule.HandlingDays != 3 {
		t.Fatalf("created=%+v", created)
	}
	var nullThreshold bool
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT free_shipping_threshold IS NULL FROM seller.shipping_fee_settings WHERE store_id = $1", s.StoreID).Scan(&nullThreshold))
	if !nullThreshold {
		t.Fatal("沒有免運門檻要存成 NULL")
	}

	updated, err := f.module.SaveShippingFee(ctx, SaveShippingFeeInput{
		StoreID: s.StoreID, ExpectedVersion: created.Version, Rule: ShippingFeeRule{FlatFee: 60, FreeShippingThreshold: fee(500), HandlingDays: 7},
	})
	must(t, err)
	if updated.Version != 2 {
		t.Fatalf("updated=%+v", updated)
	}
	got, err := f.module.ShippingFee(ctx, s.StoreID)
	must(t, err)
	if got == nil || got.Rule.FlatFee != 60 || got.Rule.FreeShippingThreshold == nil || *got.Rule.FreeShippingThreshold != 500 || got.Rule.HandlingDays != 7 || got.Version != 2 {
		t.Fatalf("got=%+v", got)
	}

	same, err := f.module.SaveShippingFee(ctx, SaveShippingFeeInput{StoreID: s.StoreID, ExpectedVersion: 2, Rule: got.Rule})
	must(t, err)
	if same.Version != 2 {
		t.Fatalf("內容相同版本不變：%+v", same)
	}
	cleared, err := f.module.SaveShippingFee(ctx, SaveShippingFeeInput{StoreID: s.StoreID, ExpectedVersion: 2, Rule: ShippingFeeRule{FlatFee: 60, HandlingDays: 7}})
	must(t, err)
	if cleared.Version != 3 || cleared.Rule.FreeShippingThreshold != nil {
		t.Fatalf("cleared=%+v", cleared)
	}
}

func TestShippingFeeSaveVersionRulesAndValidation(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.exposable(t)
	rule := ShippingFeeRule{FlatFee: 60, HandlingDays: 3}

	if _, err := f.module.SaveShippingFee(ctx, SaveShippingFeeInput{StoreID: s.StoreID, ExpectedVersion: 1, Rule: rule}); apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("沒有設定卻帶版本：%v", err)
	}
	_, err := f.module.SaveShippingFee(ctx, SaveShippingFeeInput{StoreID: s.StoreID, Rule: rule})
	must(t, err)
	ae := apperrOf(t, errOf(f.module.SaveShippingFee(ctx, SaveShippingFeeInput{StoreID: s.StoreID, Rule: rule})))
	if ae.Kind() != apperr.KindAlreadyExists || ae.Reason != apperr.ReasonVersionConflict {
		t.Fatalf("重複建立：%+v", ae)
	}
	ae = apperrOf(t, errOf(f.module.SaveShippingFee(ctx, SaveShippingFeeInput{StoreID: s.StoreID, ExpectedVersion: 9, Rule: ShippingFeeRule{FlatFee: 70, HandlingDays: 3}})))
	if ae.Kind() != apperr.KindVersionConflict || ae.Reason != apperr.ReasonVersionConflict {
		t.Fatalf("過期的版本：%+v", ae)
	}

	for name, bad := range map[string]ShippingFeeRule{
		"運費為負": {FlatFee: -1, HandlingDays: 3}, "門檻 0": {FlatFee: 60, FreeShippingThreshold: fee(0), HandlingDays: 3},
		"零運費有門檻": {FlatFee: 0, FreeShippingThreshold: fee(500), HandlingDays: 3},
		"處理天數 0": {FlatFee: 60, HandlingDays: 0}, "處理天數 8": {FlatFee: 60, HandlingDays: 8},
	} {
		if _, err := f.module.SaveShippingFee(ctx, SaveShippingFeeInput{StoreID: s.StoreID, ExpectedVersion: 1, Rule: bad}); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：%v", name, err)
		}
	}
	got, err := f.module.ShippingFee(ctx, s.StoreID)
	must(t, err)
	if got == nil || got.Rule.FlatFee != 60 || got.Version != 1 {
		t.Fatalf("不合法的輸入不能寫入：%+v", got)
	}
}

func errOf[T any](_ T, err error) error { return err }

func TestShippingFeeChecksRejectInvalidRows(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, s := f.open(t)
	const insert = "INSERT INTO seller.shipping_fee_settings (store_id, flat_fee, free_shipping_threshold, handling_days, created_at, updated_at) VALUES ($1, $2, $3, $4, now(), now())"
	f.wantViolates(t, "處理天數 0", "shipping_fee_settings_handling_days_check", insert, s.StoreID, 60, nil, 0)
	f.wantViolates(t, "處理天數 8", "shipping_fee_settings_handling_days_check", insert, s.StoreID, 60, nil, 8)
	f.wantViolates(t, "運費為負", "shipping_fee_settings_flat_fee_check", insert, s.StoreID, -1, nil, 3)
	f.wantViolates(t, "門檻 0", "shipping_fee_settings_threshold_check", insert, s.StoreID, 60, 0, 3)
	f.wantViolates(t, "門檻為負", "shipping_fee_settings_threshold_check", insert, s.StoreID, 60, -5, 3)
	f.wantViolates(t, "零運費有門檻", "shipping_fee_settings_threshold_fee_check", insert, s.StoreID, 0, 500, 3)
}

func TestShippingFeeHandlingDaysCheckMatchesGo(t *testing.T) {
	t.Parallel()
	f := setup(t)
	var definition string
	must(t, f.db.Conn(context.Background()).QueryRow(context.Background(), `SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname = 'shipping_fee_settings_handling_days_check'`).Scan(&definition))
	match := regexp.MustCompile(`(?i)^CHECK\s*\(\s*\(\s*\(\s*handling_days\s*>=\s*([0-9]+)\s*\)\s+AND\s+\(\s*handling_days\s*<=\s*([0-9]+)\s*\)\s*\)\s*\)$`).FindStringSubmatch(definition)
	if len(match) != 3 {
		t.Fatalf("handling days check = %q, want one lower and upper bound", definition)
	}
	min, err := strconv.Atoi(match[1])
	if err != nil {
		t.Fatal(err)
	}
	max, err := strconv.Atoi(match[2])
	if err != nil {
		t.Fatal(err)
	}
	if min != int(model.MinHandlingDays) || max != int(model.MaxHandlingDays) {
		t.Fatalf("handling days check = %q, want bounds %d..%d", definition, model.MinHandlingDays, model.MaxHandlingDays)
	}
}

func TestShippingFeeHandlingDaysHasNoDatabaseDefault(t *testing.T) {
	t.Parallel()
	f := setup(t)
	var noDefault bool
	ctx := context.Background()
	must(t, f.db.Conn(ctx).QueryRow(ctx, `SELECT column_default IS NULL FROM information_schema.columns WHERE table_schema = 'seller' AND table_name = 'shipping_fee_settings' AND column_name = 'handling_days'`).Scan(&noDefault))
	if !noDefault {
		t.Fatal("handling_days must be supplied by the API")
	}
}

func TestSaveShippingFeeRequiresStorefrontWrite(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	rule := ShippingFeeRule{FlatFee: 60, HandlingDays: 3}
	_, unapproved := f.open(t)
	if _, err := f.module.SaveShippingFee(ctx, SaveShippingFeeInput{StoreID: unapproved.StoreID, Rule: rule}); err != nil {
		t.Fatalf("尚未完成收款開通仍可設定運費：%v", err)
	}
	_, suspended := f.exposable(t)
	f.suspend(t, suspended.StoreID)
	if _, err := f.module.SaveShippingFee(ctx, SaveShippingFeeInput{StoreID: suspended.StoreID, Rule: rule}); apperr.KindOf(err) != apperr.KindPermissionDenied {
		t.Fatalf("停權：%v", err)
	}
	accountID, pendingDeletion := f.open(t)
	f.beginDeletion(t, accountID, pendingDeletion.StoreID)
	if _, err := f.module.SaveShippingFee(ctx, SaveShippingFeeInput{StoreID: pendingDeletion.StoreID, Rule: rule}); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("等待刪除：%v", err)
	}
	if _, err := f.module.SaveShippingFee(ctx, SaveShippingFeeInput{StoreID: suspended.StoreID + 100000, Rule: rule}); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("店家不存在：%v", err)
	}
	var rows int64
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT count(*) FROM seller.shipping_fee_settings").Scan(&rows))
	if rows != 1 {
		t.Fatalf("只有可寫入的店家能留列：%d", rows)
	}
}

func TestSaveShippingFeeOnlyTouchesItsOwnStore(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, a := f.exposable(t)
	_, b := f.exposable(t)
	_, err := f.module.SaveShippingFee(ctx, SaveShippingFeeInput{StoreID: a.StoreID, Rule: ShippingFeeRule{FlatFee: 60, HandlingDays: 3}})
	must(t, err)
	if got, err := f.module.ShippingFee(ctx, b.StoreID); apperr.KindOf(err) != apperr.KindNotFound || got != nil {
		t.Fatalf("另一家店不能有設定：%+v %v", got, err)
	}
}

func TestQuoteStoreShippingFeeLoadsTheSettingsAndRefusesUnconfiguredStores(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.exposable(t)
	if _, err := f.module.QuoteStoreShippingFee(ctx, s.StoreID, 100); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("未設定的店家報價：%v", err)
	}
	_, err := f.module.SaveShippingFee(ctx, SaveShippingFeeInput{StoreID: s.StoreID, Rule: ShippingFeeRule{FlatFee: 60, FreeShippingThreshold: fee(500), HandlingDays: 3}})
	must(t, err)
	q, err := f.module.QuoteStoreShippingFee(ctx, s.StoreID, 499)
	must(t, err)
	if q.Fee != 60 || q.FreeShippingRemaining == nil || *q.FreeShippingRemaining != 1 {
		t.Fatalf("499：%+v", q)
	}
	q, err = f.module.QuoteStoreShippingFee(ctx, s.StoreID, 500)
	must(t, err)
	if q.Fee != 0 || q.FreeShippingRemaining == nil || *q.FreeShippingRemaining != 0 {
		t.Fatalf("500：%+v", q)
	}
}
