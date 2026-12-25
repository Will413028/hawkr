//go:build integration

package seller_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

var (
	storeKept = []string{
		"store_id", "store_code", "account_id", "status", "version", "logo_key", "logo_asset_id", "cover_key", "cover_asset_id",
		"onboarding_completed", "currency", "created_at", "updated_at", "public_updated_at", "pii_purged_at", "current_closed_at", "retired_at",
	}
	kycKept = []string{
		"application_id", "store_id", "status", "version", "seller_type", "product_type",
		"submitted_at", "submission_seq", "decided_at", "created_at", "updated_at", "pii_purged_at",
	}
)

func (f *fixture) loadedStore(t *testing.T, company bool) (int64, Store) {
	t.Helper()
	ctx := context.Background()
	accountID, s := f.open(t)
	_, err := f.module.UpdateProfile(ctx, UpdateProfileInput{
		StoreID: s.StoreID, ExpectedVersion: s.Version, Description: ptr("自家種的蔬果"), ContactPhone: ptr("0229010572"),
		Address: &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"光復路一段 1 號", "三樓"}}, Prize: ptr("優良農民"), WebsiteURL: ptr("https://farm.example.invalid"),
	}, nil)
	must(t, err)
	draft := kycDraft(accountID)
	draft.WebsiteURL = ptr("https://farm.example.invalid")
	if company {
		draft = companyDraft(accountID, taxIDOne)
		draft.WebsiteURL = ptr("https://farm.example.invalid")
		draft.CompanyPhone, draft.CompanyAddress = ptr("0229010572"), &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"中山路 2 號", "五樓"}}
		draft.CompanyRegisterDate = ptr("2015-03-04")
		tokens, _ := f.stageDocs(t, accountID, 1)
		draft.CompanyDocuments = &[]KYCDocumentRef{{StagedToken: tokens[0]}}
	}
	d := f.savedDraft(t, draft)
	sub, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: d.Version})
	must(t, err)
	must(t, approve(f, sub))
	return accountID, s
}

func (f *fixture) row(t *testing.T, table, key string, id any) map[string]any {
	t.Helper()
	var raw []byte
	must(t, f.db.Conn(context.Background()).QueryRow(context.Background(),
		fmt.Sprintf("SELECT to_jsonb(t) FROM seller.%s t WHERE %s = $1 ORDER BY 1 LIMIT 1", table, key), id).Scan(&raw))
	var out map[string]any
	must(t, json.Unmarshal(raw, &out))
	return out
}

func nonNull(row map[string]any, kept []string) []string {
	var out []string
	for column, v := range row {
		if v != nil && !slices.Contains(kept, column) {
			out = append(out, column)
		}
	}
	slices.Sort(out)
	return out
}

func (f *fixture) applicationID(t *testing.T, storeID int64) string {
	t.Helper()
	var id string
	must(t, f.db.Conn(context.Background()).QueryRow(context.Background(), "SELECT application_id::text FROM seller.kyc_applications WHERE store_id=$1", storeID).Scan(&id))
	return id
}

func (f *fixture) purged(t *testing.T, storeID int64) bool {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM seller.stores WHERE store_id=$1 AND pii_purged_at IS NOT NULL", storeID) == 1
}

func (f *fixture) retired(t *testing.T, storeID int64) bool {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM seller.stores WHERE store_id=$1 AND retired_at IS NOT NULL", storeID) == 1
}

func TestPurgeClearsEveryPersonalColumn(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	type stint struct {
		account int64
		store   Store
		app     string
		company bool
		docs    []uuid.UUID
	}
	var stints []stint
	for _, company := range []bool{false, true} {
		account, s := f.loadedStore(t, company)
		st := stint{account: account, store: s, app: f.applicationID(t, s.StoreID), company: company}
		st.docs = append(st.docs, f.documentAssets(t, st.app)...)
		stints = append(stints, st)
	}
	for _, st := range stints {
		store := f.row(t, "stores", "store_id", st.store.StoreID)
		for _, c := range []string{"store_name", "description", "contact_phone", "contact_name", "contact_mobile", "support_email", "region_code", "postal_code", "administrative_area", "locality", "address_line1", "address_line2", "prize", "website_url"} {
			if store[c] == nil {
				t.Fatalf("測試沒有填 stores.%s", c)
			}
		}
		app := f.row(t, "kyc_applications", "application_id", st.app)
		if app["website_url"] == nil || st.company && (app["company_name"] == nil || app["tax_id"] == nil) {
			t.Fatalf("KYC 沒有填滿：%v", nonNull(app, kycKept))
		}
		wantDocs := int64(0)
		if st.company {
			wantDocs = 1
		}
		if f.count(t, "SELECT count(*) FROM seller.kyc_documents WHERE application_id=$1::uuid", st.app) != wantDocs {
			t.Fatal("公司文件的數量不對")
		}
		for _, id := range st.docs {
			f.wantAsset(t, id, "ACTIVE")
		}
		_, err := sellerfixture.Close(ctx, f.db, f.module, st.account)
		must(t, err)
	}
	f.now = f.now.Add(retention.Period(retention.StoreClosure) + time.Second)
	n, err := f.module.PurgePII(ctx)
	must(t, err)
	if n != 2 {
		t.Fatalf("purged=%d", n)
	}
	for _, st := range stints {
		if cols := nonNull(f.row(t, "stores", "store_id", st.store.StoreID), storeKept); len(cols) != 0 {
			t.Errorf("stores 沒清：%v", cols)
		}
		if cols := nonNull(f.row(t, "kyc_applications", "application_id", st.app), kycKept); len(cols) != 0 {
			t.Errorf("kyc_applications 沒清：%v", cols)
		}
		if f.count(t, "SELECT count(*) FROM seller.kyc_documents WHERE application_id=$1::uuid", st.app) != 0 {
			t.Error("公司文件列沒刪")
		}
		if f.count(t, "SELECT count(*) FROM seller.kyc_reviews WHERE application_id=$1::uuid", st.app) < 2 {
			t.Error("審核紀錄被清掉")
		}
	}
	for _, st := range stints {
		for _, id := range st.docs {
			f.wantAsset(t, id, "DELETING")
		}
	}
	got, err := f.module.Store(ctx, stints[0].store.StoreID)
	must(t, err)
	if got.Status != Closed || got.StoreName != "" || got.Description != nil || got.ContactPhone != nil || got.Address != nil {
		t.Fatalf("store=%+v", got)
	}
}

func TestPurgeOnlyTouchesStintsClosedForMoreThanTheStoreRetention(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, openStore := f.loadedStore(t, false)
	oldAccount, oldStore := f.loadedStore(t, false)
	_, err := sellerfixture.Close(ctx, f.db, f.module, oldAccount)
	must(t, err)
	closedAt := f.now
	midAccount, midStore := f.loadedStore(t, false)
	f.now = closedAt.Add(11 * 24 * time.Hour)
	_, err = sellerfixture.Close(ctx, f.db, f.module, midAccount)
	must(t, err)
	recentAccount, recentStore := f.loadedStore(t, false)
	f.now = closedAt.Add(retention.Period(retention.StoreClosure) - 24*time.Hour)
	_, err = sellerfixture.Close(ctx, f.db, f.module, recentAccount)
	must(t, err)

	f.now = closedAt.Add(retention.Period(retention.StoreClosure) - time.Second)
	if n, err := f.module.PurgePII(ctx); err != nil || n != 0 {
		t.Fatalf("保留期前一秒不該清：n=%d err=%v", n, err)
	}
	f.now = closedAt.Add(retention.Period(retention.StoreClosure))
	if n, err := f.module.PurgePII(ctx); err != nil || n != 0 {
		t.Fatalf("剛好保留期不該清：n=%d err=%v", n, err)
	}
	f.now = f.now.Add(time.Second)
	n, err := f.module.PurgePII(ctx)
	must(t, err)
	if n != 1 || !f.purged(t, oldStore.StoreID) {
		t.Fatalf("n=%d", n)
	}
	for name, id := range map[string]int64{"營業中": openStore.StoreID, "關閉 11 天": midStore.StoreID, "關閉 1 天": recentStore.StoreID} {
		if f.purged(t, id) {
			t.Errorf("%s的店被清了", name)
		}
		if f.row(t, "stores", "store_id", id)["store_name"] == nil || f.row(t, "kyc_applications", "store_id", id)["website_url"] == nil ||
			f.row(t, "stores", "store_id", id)["contact_name"] == nil || f.row(t, "stores", "store_id", id)["support_email"] == nil {
			t.Errorf("%s的店個資被動到", name)
		}
	}
	for name, q := range map[string]string{
		"營業中":     fmt.Sprintf("UPDATE seller.stores SET pii_purged_at=$1, store_name=NULL, description=NULL, contact_phone=NULL, contact_name=NULL, contact_mobile=NULL, support_email=NULL, region_code=NULL, postal_code=NULL, administrative_area=NULL, locality=NULL, address_line1=NULL, address_line2=NULL, prize=NULL, website_url=NULL WHERE store_id=%d", openStore.StoreID),
		"沒有清聯絡資料": fmt.Sprintf("UPDATE seller.stores SET status='CLOSED', pii_purged_at=$1, store_name=NULL, description=NULL, contact_phone=NULL, region_code=NULL, postal_code=NULL, administrative_area=NULL, locality=NULL, address_line1=NULL, address_line2=NULL, prize=NULL, website_url=NULL WHERE store_id=%d", recentStore.StoreID),
		"沒有清欄位":   fmt.Sprintf("UPDATE seller.stores SET pii_purged_at=$1, store_name=NULL WHERE store_id=%d", recentStore.StoreID),
	} {
		if _, err := f.db.Conn(ctx).Exec(ctx, q, f.now); err == nil {
			t.Errorf("資料庫接受了不合規的清理：%s", name)
		}
	}
	if _, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.kyc_applications SET pii_purged_at=$1 WHERE store_id=$2", f.now, openStore.StoreID); err == nil {
		t.Error("KYC 標記清理卻沒有清欄位")
	}
}

func TestSanctionSnapshotSurvivesThePurgeOfItsSourceKYC(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	account, s := f.loadedStore(t, true)
	sanction := f.suspend(t, s.StoreID)
	before := f.count(t, "SELECT count(*) FROM seller.measure_identities")
	if before == 0 {
		t.Fatal("沒有快照")
	}
	_, err := sellerfixture.Close(ctx, f.db, f.module, account)
	must(t, err)
	f.now = f.now.Add(retention.Period(retention.StoreClosure) + time.Second)
	if n, err := f.module.PurgePII(ctx); err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if f.row(t, "kyc_applications", "store_id", s.StoreID)["tax_id"] != nil {
		t.Fatal("KYC 的統編沒清")
	}
	if after := f.count(t, "SELECT count(*) FROM seller.measure_identities"); after != before {
		t.Fatalf("快照被清理動到：%d → %d", before, after)
	}
	other, _ := f.open(t)
	d := f.savedDraft(t, companyDraft(other, taxIDOne))
	if _, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: other, ExpectedVersion: d.Version}); err == nil {
		t.Fatal("清理之後同一個統編不該通過認證")
	}
	_, err = f.lift(ctx, sanction)
	must(t, err)
	if n := f.count(t, "SELECT count(*) FROM seller.measure_identities"); n != 0 {
		t.Fatalf("解除之後快照還在：%d", n)
	}
}

func TestPurgeIsIdempotent(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	account, s := f.loadedStore(t, false)
	_, err := sellerfixture.Close(ctx, f.db, f.module, account)
	must(t, err)
	f.now = f.now.Add(retention.Period(retention.StoreClosure) + time.Second)
	if n, err := f.module.PurgePII(ctx); err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	stamp := f.row(t, "stores", "store_id", s.StoreID)["pii_purged_at"]
	f.now = f.now.Add(time.Hour)
	if n, err := f.module.PurgePII(ctx); err != nil || n != 0 {
		t.Fatalf("重跑：n=%d err=%v", n, err)
	}
	if f.row(t, "stores", "store_id", s.StoreID)["pii_purged_at"] != stamp {
		t.Fatal("重跑改了清理時間")
	}
}

func TestPurgeIsNotCappedAtOneBatch(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	closedAt := f.now.Add(-retention.Period(retention.StoreClosure) - 24*time.Hour)
	_, err := f.db.Conn(ctx).Exec(ctx, `
		WITH s AS (
			INSERT INTO seller.stores (store_code, account_id, status, store_name, currency, created_at, updated_at, current_closed_at)
			SELECT 1000 + g, 100000 + g, 'CLOSED', '店' || g, 'TWD', $1::timestamptz, $1::timestamptz, $1::timestamptz FROM generate_series(1, 250) g
			UNION ALL
			SELECT 5000 + g, 200000 + g, 'CLOSED', '新' || g, 'TWD', $2::timestamptz, $2::timestamptz, $2::timestamptz FROM generate_series(1, 3) g
			RETURNING store_id, created_at),
		c AS (INSERT INTO seller.store_closures (store_id, closed_at) SELECT store_id, created_at FROM s RETURNING store_id, closed_at)
		INSERT INTO seller.store_closure_reasons (store_id, closed_at, kind, source_id, requested_at, cancel_unshipped_orders)
		SELECT store_id, closed_at, 'ACCOUNT_OWNER', '00000000-0000-0000-0000-000000000000', closed_at, FALSE FROM c`,
		closedAt, f.now.Add(-24*time.Hour))
	must(t, err)
	n, err := f.module.PurgePII(ctx)
	must(t, err)
	if n != 250 {
		t.Fatalf("purged=%d", n)
	}
	if left := f.count(t, "SELECT count(*) FROM seller.stores WHERE status='CLOSED' AND pii_purged_at IS NULL"); left != 3 {
		t.Fatalf("沒清的=%d（應該只剩關閉 10 天的 3 間）", left)
	}
}

func TestPurgeAsksPaymentToForgetThePurgedStoreOnly(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	gone, goneStore := f.approvedStore(t)
	_, keptStore := f.approvedStore(t)
	for _, s := range []Store{goneStore, keptStore} {
		f.setPayment(t, s.StoreID, enabledSnapshot)
	}
	_, err := sellerfixture.Close(ctx, f.db, f.module, gone)
	must(t, err)
	f.now = f.now.Add(retention.Period(retention.StoreClosure) + time.Second)
	n, err := f.module.PurgePII(ctx)
	must(t, err)
	if n != 1 {
		t.Fatalf("purged=%d", n)
	}
	var forgotten []int64
	f.jobs.mu.Lock()
	for _, a := range f.jobs.args {
		if a.Kind() != "payment.account_purge" {
			continue
		}
		raw, err := json.Marshal(a)
		must(t, err)
		var v struct {
			StoreID int64 `json:"store_id"`
		}
		must(t, json.Unmarshal(raw, &v))
		forgotten = append(forgotten, v.StoreID)
	}
	f.jobs.mu.Unlock()
	if !slices.Equal(forgotten, []int64{goneStore.StoreID}) {
		t.Fatalf("排入刪除的店家=%v", forgotten)
	}
	for _, id := range forgotten {
		must(t, f.payments.PurgeAccount(ctx, id, false))
	}
	if _, err := f.payments.Account(ctx, goneStore.StoreID); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("清理之後帳戶列還在：%v", err)
	}
	f.paymentAccount(t, keptStore.StoreID)
}
