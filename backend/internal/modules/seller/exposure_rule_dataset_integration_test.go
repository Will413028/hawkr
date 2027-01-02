//go:build integration

package seller_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type exposureCase struct {
	name        string
	storeID     ids.StoreID
	missing     []Requirement
	exposableAt map[time.Duration]bool
}

func TestExposureRuleAgreesBetweenSQLAndGoOnADataset(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	base := f.now
	us := time.Microsecond
	timedEnds := 48 * time.Hour
	notice := 720 * time.Hour
	times := []time.Duration{0, timedEnds - us, timedEnds, notice - us, notice}
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := f.db.Conn(ctx).Exec(ctx, sql, args...)
		must(t, err)
	}
	always := func(v bool) map[time.Duration]bool {
		out := map[time.Duration]bool{}
		for _, d := range times {
			out[d] = v
		}
		return out
	}
	var cases []exposureCase
	add := func(name string, storeID ids.StoreID, missing []Requirement, exposableAt map[time.Duration]bool) {
		if exposableAt == nil {
			exposableAt = always(len(missing) == 0)
		}
		cases = append(cases, exposureCase{name: name, storeID: storeID, missing: missing, exposableAt: exposableAt})
	}
	exposable := func() (ids.AccountID, ids.StoreID) {
		accountID, s := f.exposable(t)
		return accountID, s.StoreID
	}
	kyc := func(storeID ids.StoreID, sql string) {
		exec("UPDATE seller.kyc_applications SET "+sql+" WHERE store_id = $1 AND status <> 'CANCELLED'", storeID)
	}

	_, id := exposable()
	add("全部條件都滿足", id, nil, nil)

	_, id = exposable()
	must(t, f.db.InTx(ctx, func(ctx context.Context) error { return f.module.BeginDeletion(ctx, id) }))
	add("等待刪除", id, []Requirement{RequirementNotClosing}, nil)

	accountID, id := exposable()
	_, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	add("已關閉", id, []Requirement{RequirementActive}, nil)

	accountID, id = exposable()
	_, err = sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	exec(`UPDATE seller.stores SET retired_at = $2, pii_purged_at = $2, store_name = NULL, description = NULL, contact_phone = NULL, contact_name = NULL,
		contact_mobile = NULL, support_email = NULL, region_code = NULL, postal_code = NULL, administrative_area = NULL, locality = NULL, address_line1 = NULL, address_line2 = NULL, prize = NULL, website_url = NULL,
		logo_key = NULL, logo_asset_id = NULL, cover_key = NULL, cover_asset_id = NULL WHERE store_id = $1`, id, base)
	add("已關閉且個資已清理", id, []Requirement{RequirementActive, RequirementStoreName, RequirementLogo, RequirementAddress}, nil)

	_, id = exposable()
	exec("UPDATE seller.stores SET logo_key = NULL, logo_asset_id = NULL WHERE store_id = $1", id)
	add("沒有 logo", id, []Requirement{RequirementLogo}, nil)

	_, id = exposable()
	exec("UPDATE seller.stores SET region_code = NULL, postal_code = NULL, administrative_area = NULL, locality = NULL, address_line1 = NULL, address_line2 = NULL WHERE store_id = $1", id)
	add("沒有鄉鎮市區代碼", id, []Requirement{RequirementAddress}, nil)

	for _, st := range []struct{ name, set string }{
		{"KYC 申請改回草稿", "status = 'DRAFT', decided_at = NULL"},
		{"KYC 申請待審", "status = 'SUBMITTED', decided_at = NULL"},
		{"KYC 申請被退回", "status = 'REJECTED'"},
		{"KYC 申請已取消", "status = 'CANCELLED', decided_at = NULL"},
	} {
		_, id = exposable()
		kyc(id, st.set)
		add(st.name, id, []Requirement{RequirementOnboardingComplete}, nil)
	}

	accountID, s := f.open(t)
	f.logoed(t, accountID, s)
	add("沒有 KYC 申請", s.StoreID, []Requirement{RequirementOnboardingComplete}, nil)

	_, id = exposable()
	exec("DELETE FROM seller.payout_capabilities WHERE store_id = $1", id)
	add("KYC 已核准但沒有收款帳戶的閘門副本", id, []Requirement{RequirementOnboardingComplete}, nil)

	_, id = exposable()
	exec("UPDATE seller.payout_capabilities SET transfers_active = false WHERE store_id = $1", id)
	add("收款帳戶的轉帳能力未啟用", id, []Requirement{RequirementOnboardingComplete}, nil)

	measured := make([]ids.StoreID, 5)
	for i := range measured {
		_, measured[i] = exposable()
	}
	id = measured[0]
	ends := base.Add(timedEnds)
	f.violate(t, id, &ends)
	add("有固定期間的停權", id, []Requirement{RequirementNotSuspended}, map[time.Duration]bool{
		0: false, timedEnds - us: false, timedEnds: true, notice - us: true, notice: true,
	})

	id = measured[1]
	f.riskSuspend(t, id)
	add("開放式 RISK 停權", id, []Requirement{RequirementNotSuspended}, nil)

	id = measured[2]
	_, err = f.lift(ctx, f.riskSuspend(t, id))
	must(t, err)
	f.now = base
	add("解除的 RISK 停權（結束在 base+1µs）", id, []Requirement{RequirementNotSuspended}, map[time.Duration]bool{
		0: false, timedEnds - us: true, timedEnds: true, notice - us: true, notice: true,
	})

	id = measured[3]
	add("警告", id, nil, nil)

	id = measured[4]
	f.terminate(t, id, GroundNotice)
	add("預告終止", id, nil, map[time.Duration]bool{0: true, timedEnds - us: true, timedEnds: true, notice - us: true, notice: false})

	storeIDs := make([]ids.StoreID, len(cases))
	for i, c := range cases {
		storeIDs[i] = c.storeID
	}
	q := store.New(f.db.Conn(ctx))
	for _, d := range times {
		at := base.Add(d)
		f.now = at
		rows, err := f.db.Conn(ctx).Query(ctx, "SELECT store_id FROM seller.pub_exposable_stores($1) WHERE store_id = ANY($2)", at, storeIDs)
		must(t, err)
		var fromSQL []ids.StoreID
		for rows.Next() {
			var sid ids.StoreID
			must(t, rows.Scan(&sid))
			fromSQL = append(fromSQL, sid)
		}
		must(t, rows.Err())
		fromModule := f.exposed(t, storeIDs...)
		for _, c := range cases {
			want := c.exposableAt[d]
			cur, err := f.module.Store(ctx, c.storeID)
			must(t, err)
			var listing CapabilityStatus
			for _, st := range CapabilitiesOf(cur) {
				if st.Capability == CapPublicListing {
					listing = st
				}
			}
			sql, viaModule := slices.Contains(fromSQL, c.storeID), slices.Contains(fromModule, c.storeID)
			if sql != want || viaModule != want || listing.Active != want {
				t.Errorf("%s @+%v：pub_exposable_stores=%v、ExposableStores=%v、PUBLIC_LISTING=%v（缺 %v），人工標註 %v",
					c.name, d, sql, viaModule, listing.Active, listing.Missing, want)
			}
			if d == 0 && !slices.Equal(listing.Missing, c.missing) {
				t.Errorf("%s：缺項 %v，人工標註 %v", c.name, listing.Missing, c.missing)
			}
		}
	}

	applications, err := q.CurrentKYCStatuses(ctx, ids.UUIDs(storeIDs))
	must(t, err)
	approvedApplication := map[ids.StoreID]bool{}
	for _, a := range applications {
		approvedApplication[a.StoreID] = model.KYCStatus(a.Status) == model.KYCStatusApproved
	}
	transfers := map[ids.StoreID]bool{}
	rows, err := f.db.Conn(ctx).Query(ctx, "SELECT store_id, transfers_active FROM seller.payout_capabilities WHERE store_id = ANY($1)", storeIDs)
	must(t, err)
	for rows.Next() {
		var id ids.StoreID
		var active bool
		must(t, rows.Scan(&id, &active))
		transfers[id] = active
	}
	must(t, rows.Err())
	rows.Close()
	flags, err := q.StoreRequirementFlags(ctx, ids.UUIDs(storeIDs))
	must(t, err)
	if len(flags) != len(storeIDs) {
		t.Fatalf("條件列 %d 筆，店家 %d 家", len(flags), len(storeIDs))
	}
	viewComplete := map[ids.StoreID]bool{}
	completeRows, err := f.db.Conn(ctx).Query(ctx, "SELECT store_id, onboarding_complete FROM seller.store_requirement_flags WHERE store_id = ANY($1)", storeIDs)
	must(t, err)
	for completeRows.Next() {
		var id ids.StoreID
		var complete bool
		must(t, completeRows.Scan(&id, &complete))
		viewComplete[id] = complete
	}
	must(t, completeRows.Err())
	completeRows.Close()
	complete := 0
	for _, fl := range flags {
		wantKYC, wantTransfers := approvedApplication[fl.StoreID], transfers[fl.StoreID]
		if fl.KycApproved != wantKYC || fl.TransfersActive != wantTransfers {
			t.Errorf("店家 %s：kyc_approved=%v、transfers_active=%v，申請核准=%v、轉帳能力=%v", fl.StoreID, fl.KycApproved, fl.TransfersActive, wantKYC, wantTransfers)
		}
		want := wantKYC && wantTransfers
		if viewComplete[fl.StoreID] != want {
			t.Errorf("店家 %s：onboarding_complete=%v，申請核准=%v、轉帳能力=%v", fl.StoreID, viewComplete[fl.StoreID], wantKYC, wantTransfers)
		}
		if want {
			complete++
		}
	}
	if complete == 0 || complete == len(flags) {
		t.Fatalf("資料集要同時有完成與沒有完成開通的店家：完成 %d／%d", complete, len(flags))
	}
}

func TestStoreNameCheckRejectsEveryUnicodeSpaceAtEitherEnd(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	insert := `INSERT INTO seller.stores (store_id, store_code, account_id, store_name, currency, created_at, updated_at) VALUES (uuidv7(), $1, uuidv7(), $2, 'TWD', $3, $3)`
	code := int64(3100000000)
	var spaces []rune
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if unicode.IsSpace(r) {
			spaces = append(spaces, r)
		}
	}
	if len(spaces) < 25 {
		t.Fatalf("unicode.IsSpace 只有 %d 個碼位", len(spaces))
	}
	for _, r := range spaces {
		for _, name := range []string{string(r), string(r) + "店", "店" + string(r)} {
			if strings.TrimSpace(name) == name {
				t.Fatalf("%q：Go 的 TrimSpace 不清它，測試前提不成立", name)
			}
			code++
			f.wantViolates(t, fmt.Sprintf("店名 %+q", name), "stores_store_name_check", insert, code, name, f.now)
		}
	}
	accepted := []string{}
	for _, r := range spaces {
		accepted = append(accepted, "店"+string(r)+"名")
	}
	for _, r := range []rune{0x200B, 0x180E, 0xFEFF, 0x2060, 0x0008, 0x000E, 0x001F, 0x00A1, 0x3001} {
		accepted = append(accepted, string(r))
	}
	for _, name := range accepted {
		if strings.TrimSpace(name) != name || name == "" {
			t.Fatalf("%q：Go 的 TrimSpace 會清它，測試前提不成立", name)
		}
		code++
		if _, err := f.db.Conn(ctx).Exec(ctx, insert, code, name, f.now); err != nil {
			t.Errorf("店名 %+q：寫入端會接受，DB 也要接受：%v", name, err)
		}
	}
}
