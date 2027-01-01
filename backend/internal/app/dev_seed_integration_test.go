//go:build integration

package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/assembly"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/paymenttest"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/config"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/orderfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

var devSeedObjects = mediatest.NewMemoryStore().ObjectStore()

func devSeed(ctx context.Context, args []string, out io.Writer) error {
	return runDevSeed(ctx, args, out, func(media.StoreConfig) (*media.ObjectStore, error) { return devSeedObjects, nil })
}

func setSellerEnv(t *testing.T) {
	t.Helper()
	setMediaEnv(t, "dev1:ZGV2LW9ubHktbWVkaWEta2VrLTAwMDAwMDAwMDAwMDA=")
	t.Setenv("KYC_HASH_KEYS", "test1:dGVzdC1reWMtaGFzaC1obWFjLWtleS0wMDAwMDAwMDE=")
}

func devSeedEnv(t *testing.T) *db.DB {
	t.Helper()
	ctx := context.Background()
	url := migratedURL(t)
	t.Setenv("DATABASE_URL", url)
	setSellerEnv(t)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "dev-auth.pem")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HAWKR_DEV", "1")
	t.Setenv("DEV_AUTH_KEY_FILE", path)
	d, err := db.Open(ctx, db.Config{URL: url, MaxConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	for id, email := range map[uuid.UUID]string{devSeedSellerAccountA: "seller1@hawkr.test", devSeedSellerAccountB: "seller2@hawkr.test"} {
		if _, err := d.Pool().Exec(ctx, `INSERT INTO identity.accounts (id, email) VALUES ($1, $2)`, id, email); err != nil {
			t.Fatal(err)
		}
	}
	identityModule := identity.New(identity.Deps{NewID: uuid.NewV7, Logger: slog.New(slog.DiscardHandler), Preservation: preservation.New(preservation.Deps{DB: d, Now: time.Now}), Jobs: jobs.NewDiscard(), DB: d, Events: events.NewBus(), Now: time.Now})
	for _, id := range []uuid.UUID{devSeedSellerAccountA, devSeedSellerAccountB} {
		if err := identityModule.GrantRole(ctx, identity.GrantRoleInput{AccountID: id, Role: identity.RoleSeller}); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

func count(t *testing.T, d *db.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := d.Pool().QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func requestPendingDeletion(t *testing.T, d *db.DB, accountID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	bus := events.NewBus()
	r := newRealModules(t, d, bus)
	if err := r.buyers.OnAccountCreated(ctx, identity.AccountCreated{AccountID: accountID, Name: "測試帳號"}); err != nil {
		t.Fatal(err)
	}
	profile, err := r.buyers.Profile(ctx, accountID)
	if err != nil {
		t.Fatal(err)
	}
	var storeID int64
	if err := d.Pool().QueryRow(ctx, `SELECT COALESCE(max(store_id), 1) FROM seller.stores WHERE account_id = $1`, accountID).Scan(&storeID); err != nil {
		t.Fatal(err)
	}
	if _, err := orderfixture.Insert(ctx, d, orderfixture.Order{BuyerID: profile.BuyerID, StoreID: storeID, Payable: 100, Status: "PAID", CompletedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	deletion := r.modules.Offboarding
	state, err := deletion.Request(ctx, offboarding.RequestInput{AccountID: accountID, Requester: offboarding.AccountOwner})
	if err != nil || state != offboarding.PendingOrders {
		t.Fatalf("刪帳申請 state=%s err=%v，預期等待未完成訂單", state, err)
	}
}

func recordSeedProductView(t *testing.T, d *db.DB, storeID int64) {
	t.Helper()
	ctx := context.Background()
	var categoryID uuid.UUID
	if err := d.Pool().QueryRow(ctx, `SELECT id FROM catalog.categories WHERE parent_id IS NOT NULL ORDER BY id LIMIT 1`).Scan(&categoryID); err != nil {
		t.Fatal(err)
	}
	bus := events.NewBus()
	events.Subscribe(bus, func(context.Context, catalog.ProductCreated) error { return nil })
	r := newRealModules(t, d, bus)
	product, err := r.catalog.CreateProduct(ctx, storeID, media.Uploader{AccountID: devSeedSellerAccountA}, catalog.ProductInput{
		Title: "瀏覽測試商品", CategoryID: categoryID, Skus: []catalog.SkuInput{{Currency: "TWD", Price: 100}}, Gallery: []catalog.Image{{Token: stagedImage(t, r.media, devSeedSellerAccountA)}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Pool().Exec(ctx, `INSERT INTO catalog.product_views (store_id, view_day, product_id, viewer_key) VALUES ($1, current_date, $2, sha256('seed'))`, storeID, product.ID); err != nil {
		t.Fatal(err)
	}
}

func updateSeedProfile(t *testing.T, d *db.DB, storeID int64, name, locality, prize string) {
	t.Helper()
	module, err := sellerfixture.NewModule(d, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	store, err := module.Store(context.Background(), storeID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := module.UpdateProfile(context.Background(), seller.UpdateProfileInput{
		StoreID: storeID, ExpectedVersion: store.Version, StoreName: &name, Address: &postaladdr.Address{RegionCode: "TW", AdministrativeArea: locality[:5], Locality: locality, Lines: []string{"改過的路一號"}}, Prize: &prize,
	}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestDevSeedWritesStoresThatTheModuleServesAsExposable(t *testing.T) {
	ctx := context.Background()
	d := devSeedEnv(t)
	var out bytes.Buffer
	if err := devSeed(ctx, nil, &out); err != nil {
		t.Fatalf("dev-seed：%v", err)
	}
	module, closeFn, err := openSellerCommand(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer closeFn()
	fixture := devSeedStores()
	ids := make([]int64, len(fixture))
	for i, s := range fixture {
		ids[i] = s.StoreID
	}
	got, err := module.ExposableStores(ctx, ids)
	if err != nil {
		t.Fatal(err)
	}
	exposable := map[int64]bool{}
	for _, e := range got {
		exposable[e.StoreID] = true
	}
	for _, s := range fixture {
		if !exposable[s.StoreID] {
			t.Errorf("種子帳號名下的店家 %d 不在可曝光的集合裡（%v）", s.StoreID, got)
		}
		var fees int
		if err := d.Pool().QueryRow(ctx, `SELECT count(*) FROM shipping.shipping_profiles WHERE store_id = $1 AND is_default`, s.StoreID).Scan(&fees); err != nil {
			t.Fatal(err)
		}
		if fees != 1 {
			t.Errorf("店 %d 種子後預設運送設定檔 %d 個，want 1（R6：上架要求已設定運費）", s.StoreID, fees)
		}
		var provider, paymentStatus string
		var transfers, copied bool
		if err := d.Pool().QueryRow(ctx, `SELECT provider, status, transfers_active FROM payment.accounts WHERE store_id = $1`, s.StoreID).Scan(&provider, &paymentStatus, &transfers); err != nil {
			t.Fatal(err)
		}
		if provider != "fake" || paymentStatus != "ENABLED" || !transfers {
			t.Errorf("店 %d 的收款帳戶 = (%s, %s, transfers_active %v)，want (fake, ENABLED, true)", s.StoreID, provider, paymentStatus, transfers)
		}
		if err := d.Pool().QueryRow(ctx, `SELECT transfers_active FROM seller.payout_capabilities WHERE store_id = $1`, s.StoreID).Scan(&copied); err != nil || !copied {
			t.Errorf("店 %d 的閘門副本 = %v（%v），want true", s.StoreID, copied, err)
		}
	}
	if err := module.CheckKYCKeys(ctx); err != nil {
		t.Fatalf("CheckKYCKeys：%v", err)
	}
	if n := count(t, d, `SELECT count(*) FROM seller.stores WHERE store_id = ANY($1)`, ids); n != len(fixture) {
		t.Errorf("seller.stores 有 %d 家種子店家，want %d", n, len(fixture))
	}
	var next int64
	if err := d.Pool().QueryRow(ctx, `SELECT nextval(pg_get_serial_sequence('seller.stores', 'store_id'))`).Scan(&next); err != nil {
		t.Fatal(err)
	}
	if next <= 9999 {
		t.Errorf("IDENTITY 序號 = %d，want 推到固定 ID 之後（> 9999）", next)
	}
}

func TestDevSeedPaymentAccountsAreCreatedWithTheOwnersContactEmail(t *testing.T) {
	ctx := context.Background()
	d := devSeedEnv(t)
	var out bytes.Buffer
	if err := devSeed(ctx, nil, &out); err != nil {
		t.Fatalf("dev-seed：%v", err)
	}
	if _, err := d.Pool().Exec(ctx, `DELETE FROM payment.accounts`); err != nil {
		t.Fatal(err)
	}
	c, err := openSeller(ctx, requireDevEnvironment, media.OpenStore)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	fake := paymenttest.NewFake()
	fake.AutoActive = true
	ids := []int64{devSeedStoreA, devSeedStoreB}
	if err := seedPaymentAccounts(ctx, c, paymenttest.Provider(fake), ids, &out); err != nil {
		t.Fatal(err)
	}
	got := fake.ConfigureEmails()
	slices.Sort(got)
	if want := []string{"seller1@hawkr.test", "seller2@hawkr.test"}; !slices.Equal(got, want) {
		t.Fatalf("建立收款帳戶送給 provider 的信箱=%v，want %v", got, want)
	}
}

func TestDevSeedPaymentAccountsFailsWhenAnOwnerHasNoContactEmail(t *testing.T) {
	ctx := context.Background()
	d := devSeedEnv(t)
	var out bytes.Buffer
	if err := devSeed(ctx, nil, &out); err != nil {
		t.Fatalf("dev-seed：%v", err)
	}
	if _, err := d.Pool().Exec(ctx, `DELETE FROM payment.accounts`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Pool().Exec(ctx, `UPDATE identity.accounts SET email = NULL, self_entered_email = NULL WHERE id = (SELECT account_id FROM seller.stores WHERE store_id = $1)`, devSeedStoreA); err != nil {
		t.Fatal(err)
	}
	c, err := openSeller(ctx, requireDevEnvironment, media.OpenStore)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	fake := paymenttest.NewFake()
	fake.AutoActive = true
	err = seedPaymentAccounts(ctx, c, paymenttest.Provider(fake), []int64{devSeedStoreA}, &out)
	if err == nil || !strings.Contains(err.Error(), fmt.Sprint(devSeedStoreA)) {
		t.Fatalf("err=%v，want 指名店家 %d 的錯誤", err, devSeedStoreA)
	}
}

func TestDevSeedPaymentAccountsKeepsAnotherProvidersRowWithoutExternalID(t *testing.T) {
	ctx := context.Background()
	d := devSeedEnv(t)
	var out bytes.Buffer
	if err := devSeed(ctx, nil, &out); err != nil {
		t.Fatalf("dev-seed：%v", err)
	}
	if _, err := d.Pool().Exec(ctx, `UPDATE payment.accounts SET provider = 'stripe', external_account_id = NULL, create_completed_at = NULL, status = 'NOT_CREATED', transfers_active = false, payouts_active = false, fetched_at = NULL, status_reason = NULL, first_activated_at = NULL, requirements_deadline = NULL WHERE store_id = $1`, devSeedStoreA); err != nil {
		t.Fatal(err)
	}
	c, err := openSeller(ctx, requireDevEnvironment, media.OpenStore)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	fake := paymenttest.NewFake()
	fake.AutoActive = true
	out.Reset()
	if err := seedPaymentAccounts(ctx, c, paymenttest.Provider(fake), []int64{devSeedStoreA}, &out); err != nil {
		t.Fatalf("別的 provider 的列不該讓種子失敗：%v", err)
	}
	if !strings.Contains(out.String(), "提醒") {
		t.Fatalf("沒有提醒：%q", out.String())
	}
}

func TestDevSeedWritesTheAgreementAcceptancesTheInvariantRequires(t *testing.T) {
	ctx := context.Background()
	d := devSeedEnv(t)
	want := append(seller.CurrentApplyAcceptances(), seller.CurrentKYCAcceptances()...)
	for range 2 {
		if err := devSeed(ctx, nil, new(bytes.Buffer)); err != nil {
			t.Fatalf("dev-seed：%v", err)
		}
		for _, st := range devSeedStores() {
			if n := count(t, d, `SELECT count(*) FROM seller.agreement_acceptances WHERE store_id = $1`, st.StoreID); n != len(want) {
				t.Fatalf("store %d 有 %d 筆同意紀錄，want %d", st.StoreID, n, len(want))
			}
			for _, a := range want {
				k, cur := a.Kind, a
				if n := count(t, d, `SELECT count(*) FROM seller.agreement_acceptances WHERE store_id = $1 AND kind = $2 AND version = $3 AND account_id = $4`, st.StoreID, string(k), cur.Version, st.AccountID); n != 1 {
					t.Fatalf("store %d 的 %s 紀錄 %d 筆，want 1", st.StoreID, k, n)
				}
			}
		}
	}
}

func TestDevSeedRerunLeavesNoOrphanedViewRows(t *testing.T) {
	ctx := context.Background()
	d := devSeedEnv(t)
	if err := devSeed(ctx, nil, new(bytes.Buffer)); err != nil {
		t.Fatalf("dev-seed：%v", err)
	}
	storeID := devSeedStores()[0].StoreID
	recordSeedProductView(t, d, storeID)
	if err := devSeed(ctx, nil, new(bytes.Buffer)); err != nil {
		t.Fatalf("第二次 dev-seed：%v", err)
	}
	if n := count(t, d, `SELECT count(*) FROM catalog.product_views v WHERE NOT EXISTS (SELECT 1 FROM seller.stores s WHERE s.store_id = v.store_id)`); n != 0 {
		t.Fatalf("有 %d 列商品瀏覽的店家不存在", n)
	}
	if n := count(t, d, `SELECT count(*) FROM seller.stores`); n != len(devSeedStores()) {
		t.Fatalf("seller.stores 有 %d 列，want %d", n, len(devSeedStores()))
	}
}

func newAccount(t *testing.T, d *db.DB, id uuid.UUID) {
	t.Helper()
	if _, err := d.Pool().Exec(context.Background(), `INSERT INTO identity.accounts (id) VALUES ($1)`, id); err != nil {
		t.Fatal(err)
	}
}

func openStore(t *testing.T, accountID uuid.UUID, name string) int64 {
	t.Helper()
	c, err := openSeller(context.Background(), nil, media.OpenStore)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := sellerfixture.CreateBuyer(context.Background(), c.DB, accountID); err != nil {
		t.Fatal(err)
	}
	st, err := c.Seller.Apply(context.Background(), seller.ApplyInput{AcceptedAgreements: seller.CurrentApplyAcceptances(), AccountID: accountID, StoreName: name, ContactPhone: "0912345678", Address: &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"測試路一號"}}})
	if err != nil {
		t.Fatal(err)
	}
	return st.StoreID
}

func rowJSON(t *testing.T, d *db.DB, query string, args ...any) string {
	t.Helper()
	var s string
	if err := d.Pool().QueryRow(context.Background(), query, args...).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestDevSeedRerunRestoresSeedStoresAndLeavesOtherStoresUntouched(t *testing.T) {
	ctx := context.Background()
	d := devSeedEnv(t)
	fixture := devSeedStores()
	ids := []int64{fixture[0].StoreID, fixture[1].StoreID}
	if err := devSeed(ctx, nil, new(bytes.Buffer)); err != nil {
		t.Fatalf("dev-seed：%v", err)
	}
	newAccount(t, d, idfixture.Account(50001))
	userStore := openStore(t, idfixture.Account(50001), "使用者的店")
	insertRiskSuspension(t, d, ids[0], true)
	updateSeedProfile(t, d, ids[1], "被改過", "63000050", "獎")
	userBefore := rowJSON(t, d, `SELECT to_jsonb(s)::text FROM seller.stores s WHERE store_id = $1`, userStore)
	roleBefore := rowJSON(t, d, `SELECT to_jsonb(r)::text FROM identity.account_roles r WHERE account_id = '00000000-0000-7000-800a-00000000c351'`)
	var seqBefore int64
	if err := d.Pool().QueryRow(ctx, `SELECT last_value FROM pg_sequences WHERE schemaname = 'seller' AND sequencename = 'stores_store_id_seq'`).Scan(&seqBefore); err != nil {
		t.Fatal(err)
	}

	if err := devSeed(ctx, nil, new(bytes.Buffer)); err != nil {
		t.Fatalf("重跑 dev-seed：%v", err)
	}

	module, closeFn, err := openSellerCommand(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer closeFn()
	got, err := module.ExposableStores(ctx, ids)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Errorf("重跑之後可曝光的種子店家 = %v，want 兩家都可曝光", got)
	}
	for _, s := range fixture {
		var name, status string
		if err := d.Pool().QueryRow(ctx, `SELECT store_name, status FROM seller.stores WHERE store_id = $1`, s.StoreID).Scan(&name, &status); err != nil {
			t.Fatal(err)
		}
		if name != s.Name || status != "ACTIVE" {
			t.Errorf("店 %d = (%s, %s)，want fixture (%s, ACTIVE)", s.StoreID, name, status, s.Name)
		}
	}
	if n := count(t, d, `SELECT count(*) FROM seller.stores WHERE store_id = $1 AND (prize IS NOT NULL OR locality <> '67000180')`, ids[0]) + count(t, d, `SELECT count(*) FROM seller.stores WHERE store_id = $1 AND (prize IS NOT NULL OR locality <> '10016010')`, ids[1]); n != 0 {
		t.Errorf("種子店家的欄位沒有回到 fixture（%d 家）", n)
	}
	if n := count(t, d, `SELECT count(*) FROM moderation.measures WHERE store_id = ANY($1)`, ids) + count(t, d, `SELECT count(*) FROM seller.stores WHERE store_id = ANY($1) AND suspension_id IS NOT NULL`, ids); n != 0 {
		t.Errorf("種子店家的停權沒有清掉（%d 列）", n)
	}
	if now := rowJSON(t, d, `SELECT to_jsonb(s)::text FROM seller.stores s WHERE store_id = $1`, userStore); now != userBefore {
		t.Errorf("使用者的店被改動：\n之前 %s\n之後 %s", userBefore, now)
	}
	if now := rowJSON(t, d, `SELECT to_jsonb(r)::text FROM identity.account_roles r WHERE account_id = '00000000-0000-7000-800a-00000000c351'`); now != roleBefore {
		t.Errorf("使用者的 SELLER 角色被改動：%s → %s", roleBefore, now)
	}
	if n := count(t, d, `SELECT count(*) FROM seller.stores`); n != 3 {
		t.Errorf("seller.stores 有 %d 列，want 2 家種子加 1 家使用者的店", n)
	}
	var seqAfter, next int64
	if err := d.Pool().QueryRow(ctx, `SELECT last_value FROM pg_sequences WHERE schemaname = 'seller' AND sequencename = 'stores_store_id_seq'`).Scan(&seqAfter); err != nil {
		t.Fatal(err)
	}
	if seqAfter < seqBefore {
		t.Errorf("IDENTITY 序號倒退：%d → %d", seqBefore, seqAfter)
	}
	if err := d.Pool().QueryRow(ctx, `SELECT nextval(pg_get_serial_sequence('seller.stores', 'store_id'))`).Scan(&next); err != nil {
		t.Fatal(err)
	}
	if next <= userStore || next <= 9999 {
		t.Errorf("下一個 store_id = %d，會重用 %d 或落在固定 ID 之內", next, userStore)
	}
}

func TestDevSeedCheckRefusesSeedAccountsThatOwnOtherStores(t *testing.T) {
	ctx := context.Background()
	d := devSeedEnv(t)
	if err := devSeed(ctx, []string{"-check"}, new(bytes.Buffer)); err != nil {
		t.Fatalf("乾淨的資料庫上前提檢查應該成立：%v", err)
	}
	other := openStore(t, devSeedSellerAccountA, "種子帳號的店")
	if err := devSeed(ctx, nil, new(bytes.Buffer)); err == nil {
		t.Fatal("種子帳號名下有種子以外的店家時 dev-seed 不該寫入")
	}
	err := devSeed(ctx, []string{"-check"}, new(bytes.Buffer))
	if err == nil {
		t.Fatal("前提檢查應該失敗")
	}
	for _, want := range []string{"店家 " + strconv.FormatInt(other, 10), "帳號 " + devSeedSellerAccountA.String(), "重建本機資料庫", "不帶 -account"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("錯誤訊息缺少 %q：%v", want, err)
		}
	}
	if n := count(t, d, `SELECT count(*) FROM seller.stores`); n != 1 {
		t.Errorf("seller.stores 有 %d 列，want 只剩使用者的 1 家（沒有寫入、沒有刪除）", n)
	}
	if n := count(t, d, `SELECT count(*) FROM identity.account_roles WHERE account_id = '019a0000-0000-7000-8000-000000000009' AND role = 'SELLER'`); n != 1 {
		t.Errorf("SELLER 角色被動過")
	}
	newAccount(t, d, devSeedBuyerAccountA)
	buyerStore := openStore(t, devSeedBuyerAccountA, "買家帳號的店")
	if err := devSeed(ctx, []string{"-check"}, new(bytes.Buffer)); err == nil || !strings.Contains(err.Error(), "店家 "+strconv.FormatInt(buyerStore, 10)) {
		t.Fatalf("種子買家帳號名下的店家應該被擋下：%v", err)
	}
	closeSeedStore(t, d, buyerStore)
	newAccount(t, d, idfixture.Account(60000))
	if err := sellerfixture.CreateBuyer(ctx, d, idfixture.Account(60000)); err != nil {
		t.Fatal(err)
	}
	module, err := sellerfixture.NewModule(d, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	occupier, err := module.Apply(ctx, seller.ApplyInput{
		AcceptedAgreements: seller.CurrentApplyAcceptances(), AccountID: idfixture.Account(60000), StoreName: "佔用種子店碼", ContactPhone: "0912345678", Address: &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"測試路一號"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, d, `UPDATE seller.stores SET store_code = 9 WHERE store_id = $1`, occupier.StoreID)
	if err := devSeed(ctx, []string{"-check"}, new(bytes.Buffer)); err == nil || !strings.Contains(err.Error(), "store_code 9") {
		t.Fatalf("佔用種子 store_code 的店家應該被擋下：%v", err)
	}
}

func TestDevSeedRefusesASeedStoreOwnedByAnotherAccount(t *testing.T) {
	ctx := context.Background()
	d := devSeedEnv(t)
	seedOK(t)
	newAccount(t, d, idfixture.Account(60010))
	var storeID int64
	mustExec(t, d, `ALTER TABLE seller.stores DISABLE TRIGGER stores_account_immutable`)
	if err := d.Pool().QueryRow(ctx, `UPDATE seller.stores SET account_id = '00000000-0000-7000-800a-00000000ea6a' WHERE store_id = (SELECT min(store_id) FROM seller.stores) RETURNING store_id`).Scan(&storeID); err != nil {
		t.Fatal(err)
	}
	mustExec(t, d, `ALTER TABLE seller.stores ENABLE TRIGGER stores_account_immutable`)
	err := devSeed(ctx, nil, new(bytes.Buffer))
	if err == nil || !strings.Contains(err.Error(), "種子店家 "+strconv.FormatInt(storeID, 10)+"：資料庫裡屬於帳號 "+idfixture.Account(60010).String()) || !strings.Contains(err.Error(), "重建本機資料庫") {
		t.Fatalf("種子店家屬於別的帳號時應該拒絕：%v", err)
	}
	if n := count(t, d, `SELECT count(*) FROM seller.stores WHERE store_id = $1 AND account_id = '00000000-0000-7000-800a-00000000ea6a'`, storeID); n != 1 {
		t.Error("種子改了店家的擁有者")
	}
}

func TestDevSeedLeavesStoresOfNonSeedAccountsUntouched(t *testing.T) {
	ctx := context.Background()
	d := devSeedEnv(t)
	newAccount(t, d, idfixture.Account(3002))
	other := openStore(t, idfixture.Account(3002), "開店的買家")
	if err := devSeed(ctx, []string{"-check"}, new(bytes.Buffer)); err != nil {
		t.Fatalf("非種子帳號的店家不該擋前提檢查：%v", err)
	}
	before := rowJSON(t, d, `SELECT to_jsonb(s)::text FROM seller.stores s WHERE store_id = $1`, other)
	seedOK(t)
	seedOK(t)
	if now := rowJSON(t, d, `SELECT to_jsonb(s)::text FROM seller.stores s WHERE store_id = $1`, other); now != before {
		t.Errorf("非種子店家被改動：\n之前 %s\n之後 %s", before, now)
	}
	if n := count(t, d, `SELECT count(*) FROM identity.account_roles WHERE account_id = '00000000-0000-7000-800a-000000000bba' AND role = 'SELLER'`); n != 1 {
		t.Errorf("非種子帳號的 SELLER 角色被動過")
	}
}

func seedOK(t *testing.T) {
	t.Helper()
	if err := devSeed(context.Background(), nil, new(bytes.Buffer)); err != nil {
		t.Fatalf("dev-seed：%v", err)
	}
}

func mustExec(t *testing.T, d *db.DB, query string, args ...any) {
	t.Helper()
	if _, err := d.Pool().Exec(context.Background(), query, args...); err != nil {
		t.Fatalf("%s：%v", query, err)
	}
}

func insertRiskSuspension(t *testing.T, d *db.DB, storeID int64, revoked bool) {
	t.Helper()
	reviewBy := time.Now().Add(7 * 24 * time.Hour)
	created, err := moderationAt(t, d, time.Now).CreateMeasure(context.Background(), moderation.CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(1), StoreID: storeID, Kind: moderation.MeasureSuspension, Statement: "s", Note: "n", ReviewBy: &reviewBy,
		Risk: &moderation.RiskBasis{Ground: seller.RiskFraud},
	})
	if err != nil {
		t.Fatal(err)
	}
	if revoked {
		if _, err := moderationAt(t, d, time.Now).RevokeMeasure(context.Background(), moderation.RevokeMeasureInput{Action: "test",
			MeasureID: created.Measure.ID, AdminID: idfixture.Admin(1), ExpectedVersion: created.Measure.Version, Reason: moderation.RevokeAdminCorrection,
		}); err != nil {
			t.Fatal(err)
		}
	}
}

func insertExpiredRiskSuspension(t *testing.T, d *db.DB, storeID int64) {
	t.Helper()
	startedAt := time.Now().UTC().Add(-48 * time.Hour)
	endsAt := startedAt.Add(24 * time.Hour)
	if _, err := moderationAt(t, d, func() time.Time { return startedAt }).CreateMeasure(context.Background(), moderation.CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(1), StoreID: storeID, Kind: moderation.MeasureSuspension, Statement: "s", Note: "n", EndsAt: &endsAt,
		Violation: &moderation.ViolationBasis{Finding: &moderation.NewFinding{Category: policy.Fraud, Severity: moderation.SeverityLow}},
	}); err != nil {
		t.Fatal(err)
	}
}

func insertTermination(t *testing.T, d *db.DB, storeID int64) {
	t.Helper()
	if _, err := moderationAt(t, d, time.Now).CreateMeasure(context.Background(), moderation.CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(1), StoreID: storeID, Kind: moderation.MeasureTermination, Statement: "s", Note: "n",
		Termination: &moderation.TerminationBasis{Ground: seller.GroundCeasedBusiness},
	}); err != nil {
		t.Fatal(err)
	}
}

func stagedEvidence(t *testing.T, d *db.DB, accountID uuid.UUID) string {
	t.Helper()
	evidence := "%PDF-1.4\ndev seed evidence"
	staged, err := assembly.New(testResources(t, d, events.NewBus())).Media.PutSecure(t.Context(), media.Uploader{AccountID: accountID}, strings.NewReader(evidence), int64(len(evidence)))
	if err != nil {
		t.Fatal(err)
	}
	return staged.Token
}

func insertViolationMeasure(t *testing.T, d *db.DB, storeID int64, kind string, withAppeal bool) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var endsAt *time.Time
	if kind == string(moderation.MeasureSuspension) {
		ends := time.Now().Add(24 * time.Hour)
		endsAt = &ends
	}
	created, err := moderationAt(t, d, time.Now).CreateMeasure(ctx, moderation.CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(1), StoreID: storeID, Kind: moderation.MeasureKind(kind), Statement: "s", Note: "n", EndsAt: endsAt,
		Violation: &moderation.ViolationBasis{Finding: &moderation.NewFinding{Category: policy.Fraud, Severity: moderation.SeverityLow}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if withAppeal {
		module, err := sellerfixture.NewModule(d, time.Now)
		if err != nil {
			t.Fatal(err)
		}
		store, err := module.Store(ctx, storeID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := moderationAt(t, d, time.Now).SubmitAppeal(ctx, moderation.SubmitAppealInput{
			AccountID: store.AccountID, MeasureID: created.Measure.ID, ExpectedVersion: created.Measure.SellerVersion(),
			Reason: "r", EvidenceTokens: []string{stagedEvidence(t, d, store.AccountID)},
		}); err != nil {
			t.Fatal(err)
		}
	}
	return created.Measure.ID
}

func TestDevSeedRefusesLifecycleStateItWouldHaveToRevert(t *testing.T) {
	ctx := context.Background()
	ids := []int64{devSeedStores()[0].StoreID, devSeedStores()[1].StoreID}
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, d *db.DB)
		want  []string
	}{
		{"風險停權措施", func(t *testing.T, d *db.DB) {
			insertRiskSuspension(t, d, ids[0], false)
		}, []string{"種子帳號 " + devSeedSellerAccountA.String(), "生效中的停權措施（RISK）", "EndMeasure"}},
		{"依據認定的停權措施", func(t *testing.T, d *db.DB) {
			measureID := insertViolationMeasure(t, d, ids[1], "SUSPENSION", false)
			if n := count(t, d, `SELECT count(*) FROM moderation.measures WHERE id = $1 AND status = 'ENFORCED' AND kind = 'SUSPENSION'`, measureID); n != 1 {
				t.Fatalf("建立的停權措施 %s 不存在或未生效：%d 列", measureID, n)
			}
		}, []string{"種子帳號 " + devSeedSellerAccountB.String(), "生效中的停權措施（VIOLATION）", "RevokeMeasure"}},
		{"生效中的終止合作", func(t *testing.T, d *db.DB) {
			insertTermination(t, d, ids[0])
		}, []string{"種子帳號 " + devSeedSellerAccountA.String(), "生效中的終止合作措施", "RevokeMeasure"}},
		{"進行中的停權期間", func(t *testing.T, d *db.DB) {
			insertExpiredRiskSuspension(t, d, ids[0])
		}, []string{"種子帳號名下的店家 1009", "進行中的停權期間"}},
		{"等待刪除", func(t *testing.T, d *db.DB) {
			requestPendingDeletion(t, d, devSeedSellerAccountB)
		}, []string{"種子帳號名下的店家 1004", "店家狀態 CLOSING", "重建本機資料庫"}},
		{"已關閉", func(t *testing.T, d *db.DB) {
			closeSeedStore(t, d, ids[0])
		}, []string{"種子帳號名下的店家 1009", "店家狀態 CLOSED"}},
		{"進行中的刪帳申請", func(t *testing.T, d *db.DB) {
			requestPendingDeletion(t, d, devSeedSellerAccountB)
		}, []string{"帳號 [" + devSeedSellerAccountB.String() + "]", "刪帳申請"}},
		{"種子買家帳號有進行中的刪帳申請", func(t *testing.T, d *db.DB) {
			newAccount(t, d, devSeedBuyerAccountA)
			requestPendingDeletion(t, d, devSeedBuyerAccountA)
		}, []string{"帳號 [" + devSeedBuyerAccountA.String() + "]", "刪帳申請"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := devSeedEnv(t)
			seedOK(t)
			tc.setup(t, d)
			before := rowJSON(t, d, `SELECT jsonb_agg(to_jsonb(s) ORDER BY store_id)::text FROM seller.stores s`)
			for _, args := range [][]string{{"-check"}, nil} {
				err := devSeed(ctx, args, new(bytes.Buffer))
				if err == nil {
					t.Fatalf("dev-seed %v 應該拒絕", args)
				}
				for _, w := range tc.want {
					if !strings.Contains(err.Error(), w) {
						t.Errorf("dev-seed %v 的錯誤缺少 %q：%v", args, w, err)
					}
				}
			}
			if now := rowJSON(t, d, `SELECT jsonb_agg(to_jsonb(s) ORDER BY store_id)::text FROM seller.stores s`); now != before {
				t.Errorf("被拒絕之後店家列被改動：\n之前 %s\n之後 %s", before, now)
			}
		})
	}
}

func TestDevSeedRefusesSanctionOnAnotherStintOfASeedAccount(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name    string
		expired bool
		want    string
	}{
		{"停權", false, "生效中的停權措施（RISK）"},
		{"停權期間", true, "進行中的停權期間"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := devSeedEnv(t)
			old := openStore(t, devSeedSellerAccountA, "舊任期")
			if tc.expired {
				insertExpiredRiskSuspension(t, d, old)
			} else {
				insertRiskSuspension(t, d, old, false)
			}
			closeSeedStore(t, d, old)
			for _, args := range [][]string{{"-check"}, nil} {
				err := devSeed(ctx, args, new(bytes.Buffer))
				if err == nil {
					t.Fatalf("dev-seed %v 應該拒絕", args)
				}
				who := "種子帳號名下的店家 " + strconv.FormatInt(old, 10)
				if !tc.expired {
					who = "種子帳號 " + devSeedSellerAccountA.String()
				}
				for _, w := range []string{who, tc.want} {
					if !strings.Contains(err.Error(), w) {
						t.Errorf("dev-seed %v 的錯誤缺少 %q：%v", args, w, err)
					}
				}
			}
		})
	}
}

func closeSeedStore(t *testing.T, d *db.DB, storeID int64) {
	t.Helper()
	module, err := sellerfixture.NewModule(d, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	store, err := module.Store(context.Background(), storeID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sellerfixture.Close(context.Background(), d, module, store.AccountID); err != nil {
		t.Fatal(err)
	}
}

func TestDevSeedCheckAllowsAClosedStoreOfASeedAccount(t *testing.T) {
	ctx := context.Background()
	d := devSeedEnv(t)
	closed := openStore(t, devSeedSellerAccountA, "開過又關掉的店")
	closeSeedStore(t, d, closed)
	if err := devSeed(ctx, []string{"-check"}, new(bytes.Buffer)); err != nil {
		t.Fatalf("已關閉的非種子店家不該擋前提檢查：%v", err)
	}
	before := rowJSON(t, d, `SELECT to_jsonb(s)::text FROM seller.stores s WHERE store_id = $1`, closed)
	seedOK(t)
	if now := rowJSON(t, d, `SELECT to_jsonb(s)::text FROM seller.stores s WHERE store_id = $1`, closed); now != before {
		t.Errorf("已關閉的店家被改動：\n之前 %s\n之後 %s", before, now)
	}
}

func storeRevalidations(t *testing.T, d *db.DB, storeID int64) int {
	t.Helper()
	return count(t, d, `SELECT count(*) FROM river.river_job WHERE kind = 'revalidate' AND args->'tags' ? $1`, "seller:"+strconv.FormatInt(storeID, 10))
}

func TestDevSeedRevalidatesTheStoreWhenItRestoresTheProfile(t *testing.T) {
	d := devSeedEnv(t)
	seedOK(t)
	a, b := devSeedStores()[0].StoreID, devSeedStores()[1].StoreID
	if storeRevalidations(t, d, a) == 0 {
		t.Fatalf("第一次寫入就要排 revalidate；river_job 的 kind 或 args 欄位名變了？\n%s", rowJSON(t, d, `SELECT coalesce(jsonb_agg(DISTINCT kind)::text, '[]') FROM river.river_job`))
	}
	baseA, baseB := storeRevalidations(t, d, a), storeRevalidations(t, d, b)
	seedOK(t)
	plainA, plainB := storeRevalidations(t, d, a)-baseA, storeRevalidations(t, d, b)-baseB
	baseA, baseB = baseA+plainA, baseB+plainB
	updateSeedProfile(t, d, a, "被改過", "63000010", "獎")
	seedOK(t)
	if got := storeRevalidations(t, d, a) - baseA; got != plainA+1 {
		t.Errorf("還原 profile 要比沒變的重跑多排一次 revalidate：1009 增加 %d，沒變的重跑增加 %d", got, plainA)
	}
	if got := storeRevalidations(t, d, b) - baseB; got != plainB {
		t.Errorf("沒被改的 1004 不該多排 revalidate：增加 %d，沒變的重跑增加 %d", got, plainB)
	}
}

func TestDevSeedDeletesTheEvidenceRowsItOwns(t *testing.T) {
	d := devSeedEnv(t)
	if err := runAccountSeed(t, d); err != nil {
		t.Fatal(err)
	}
	seedOK(t)
	id := devSeedStores()[0].StoreID
	app := rowJSON(t, d, `SELECT application_id::text FROM seller.kyc_applications WHERE store_id = $1`, id)
	mustExec(t, d, `INSERT INTO seller.kyc_documents (application_id, position, asset_id, object_key) VALUES ($1, 0, '00000000-0000-7000-8000-0000000000c2', 'secure/k1')`, app)
	measureID := insertViolationMeasure(t, d, id, "WARNING", true)
	if n := count(t, d, `SELECT count(*) FROM moderation.measure_request_evidence e JOIN moderation.measure_requests r ON r.id = e.request_id WHERE r.measure_id = $1`, measureID); n < 1 {
		t.Fatalf("措施 %s 沒有申訴佐證：%d 列", measureID, n)
	}
	const kycEvidenceAssetID = "00000000-0000-7000-8000-0000000000c2"
	if n := count(t, d, `SELECT count(*) FROM seller.kyc_documents WHERE asset_id = $1`, kycEvidenceAssetID); n < 1 {
		t.Fatalf("KYC 證件沒有待刪列：%d 列", n)
	}
	const seededReports = `SELECT (SELECT count(*) FROM moderation.reports r JOIN moderation.cases c ON c.id = r.case_id WHERE c.target_kind IN ('PRODUCT', 'STORE')) * 100
		+ (SELECT count(*) FROM moderation.submission_evidence) * 10 + (SELECT count(*) FROM moderation.case_inquiries)`
	if n := count(t, d, seededReports); n != 221 {
		t.Fatalf("種子要有商品與店家檢舉各一筆、附件兩個、詢問一則（221）：%d", n)
	}
	if n := count(t, d, `SELECT count(*) FROM moderation.measure_request_evidence`); n < 1 {
		t.Fatalf("申訴沒有佐證列：%d 列", n)
	}
	seedOK(t)
	if n := count(t, d, `SELECT (SELECT count(*) FROM seller.kyc_documents WHERE asset_id = $1)
		+ (SELECT count(*) FROM moderation.measure_request_evidence)`, kycEvidenceAssetID); n != 0 {
		t.Errorf("種子的證件與佐證列沒有刪乾淨：%d 列", n)
	}
	if n := count(t, d, seededReports); n != 221 {
		t.Errorf("重跑種子後檢舉、附件與詢問要維持同樣的筆數（221）：%d", n)
	}
	if n := count(t, d, `SELECT count(*) FROM catalog.products WHERE title = '檢舉種子商品'`); n != 1 {
		t.Errorf("重跑種子不能重複建立商品：%d", n)
	}
}

func TestDevSeedRefusesAnEnvironmentThatIsNotLocalDevelopment(t *testing.T) {
	ctx := context.Background()
	for name, setup := range map[string]func(t *testing.T){
		"沒有 HAWKR_DEV":   func(t *testing.T) { t.Setenv("HAWKR_DEV", "") },
		"HAWKR_DEV=true": func(t *testing.T) { t.Setenv("HAWKR_DEV", "true") },
		"DEV_AUTH_KEY_FILE 不是金鑰": func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "not-a-key")
			if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("DEV_AUTH_KEY_FILE", path)
		},
		"Cloudflare Access":       func(t *testing.T) { t.Setenv("CF_ACCESS_TEAM_DOMAIN", "example.cloudflareaccess.com") },
		"Cloudflare Access 的 AUD": func(t *testing.T) { t.Setenv("CF_ACCESS_ADMIN_AUD", "aud") },
	} {
		t.Run(name, func(t *testing.T) {
			d := devSeedEnv(t)
			setup(t)
			if err := devSeed(ctx, nil, new(bytes.Buffer)); err == nil {
				t.Fatal("非本機開發的環境不該能執行 dev-seed")
			}
			if n := count(t, d, `SELECT count(*) FROM seller.stores`); n != 0 {
				t.Fatalf("被拒絕之後仍寫了 %d 家店", n)
			}
		})
	}
}

func runAccountSeed(t *testing.T, d *db.DB) error {
	t.Helper()
	b, err := os.ReadFile("../../infra/seed-data/01-account.sql")
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.Pool().Exec(context.Background(), string(b))
	return err
}

func TestAccountSeedIsAnIdempotentUpsert(t *testing.T) {
	d := devSeedEnv(t)
	if err := runAccountSeed(t, d); err != nil {
		t.Fatal(err)
	}
	const snapshot = `SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY x.buyer_id), '[]')::text FROM (
		SELECT b.*, (SELECT jsonb_agg(to_jsonb(a) - 'address_id' ORDER BY a.locality, a.address_line1) FROM buyer.shipping_addresses a WHERE a.buyer_id = b.buyer_id) AS addresses
		FROM buyer.buyers b WHERE b.buyer_id IN (50009, 50004, 52001, 52002, 53001)) x`
	first := rowJSON(t, d, snapshot)
	if err := runAccountSeed(t, d); err != nil {
		t.Fatal(err)
	}
	if again := rowJSON(t, d, snapshot); again != first {
		t.Errorf("重跑改動了列：\n之前 %s\n之後 %s", first, again)
	}

	newAccount(t, d, idfixture.Account(2050))
	mustExec(t, d, `INSERT INTO buyer.buyers (buyer_id, account_id, display_name, created_at, updated_at) OVERRIDING SYSTEM VALUE VALUES (52050, '00000000-0000-7000-800a-000000000802', '使用者', now(), now())`)
	mustExec(t, d, `INSERT INTO buyer.shipping_addresses (address_id, buyer_id, receiver_name, receiver_phone, region_code, postal_code, administrative_area, locality, address_line1, is_default, created_at, updated_at) VALUES (uuidv7(), 52050, 'u', '0900000000', 'TW', '110', '63000', '63000020', '使用者路1號', true, now(), now())`)
	mustExec(t, d, `INSERT INTO buyer.shipping_addresses (address_id, buyer_id, receiver_name, receiver_phone, region_code, postal_code, administrative_area, locality, address_line1, is_default, created_at, updated_at) VALUES (uuidv7(), 52001, 'u', '0900000000', 'TW', '110', '63000', '63000020', '使用者路2號', false, now(), now())`)
	other := rowJSON(t, d, `SELECT jsonb_agg(to_jsonb(b))::text FROM buyer.buyers b WHERE buyer_id = 52050`)
	mustExec(t, d, `UPDATE buyer.buyers SET display_name = '改過', version = version + 1 WHERE buyer_id = 52001`)
	mustExec(t, d, `UPDATE buyer.shipping_addresses SET is_default = false, address_line1 = '改過的地址' WHERE address_id = '019a0000-0000-7000-8000-000005200101'`)
	mustExec(t, d, `DELETE FROM buyer.shipping_addresses WHERE address_id = '019a0000-0000-7000-8000-000005200102'`)
	var seqBefore int64
	if err := d.Pool().QueryRow(context.Background(), `SELECT last_value FROM pg_sequences WHERE sequencename = 'buyers_buyer_id_seq'`).Scan(&seqBefore); err != nil {
		t.Fatal(err)
	}
	mustExec(t, d, `SELECT setval(pg_get_serial_sequence('buyer.buyers', 'buyer_id'), $1)`, seqBefore+500)
	if err := runAccountSeed(t, d); err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `SELECT count(*) FROM buyer.buyers WHERE buyer_id = 52001 AND display_name = '王小明' AND version = 3`); n != 1 {
		t.Errorf("被改過的種子買家沒有收斂回 fixture 並加版本")
	}
	if n := count(t, d, `SELECT count(*) FROM buyer.shipping_addresses WHERE buyer_id = 52001 AND is_default AND address_line1 = '松仁路100號12樓'`); n != 1 {
		t.Errorf("種子預設地址沒有還原")
	}
	if n := count(t, d, `SELECT count(*) FROM buyer.shipping_addresses WHERE address_id = '019a0000-0000-7000-8000-000005200102' AND address_line1 = '南京東路三段50號8樓'`); n != 1 {
		t.Errorf("被刪的種子地址沒有補回")
	}
	if n := count(t, d, `SELECT count(*) FROM buyer.shipping_addresses WHERE address_line1 LIKE '使用者路%'`); n != 2 {
		t.Errorf("使用者建立的地址被刪或被改，剩 %d 筆", n)
	}
	if now := rowJSON(t, d, `SELECT jsonb_agg(to_jsonb(b))::text FROM buyer.buyers b WHERE buyer_id = 52050`); now != other {
		t.Errorf("種子以外的買家被改動：\n之前 %s\n之後 %s", other, now)
	}
	var seqAfter int64
	if err := d.Pool().QueryRow(context.Background(), `SELECT last_value FROM pg_sequences WHERE sequencename = 'buyers_buyer_id_seq'`).Scan(&seqAfter); err != nil {
		t.Fatal(err)
	}
	if seqAfter < seqBefore+500 {
		t.Errorf("序號倒退：%d → %d", seqBefore+500, seqAfter)
	}
}

func TestAccountSeedRefusesStateItWouldHaveToRevert(t *testing.T) {
	for _, tc := range []struct {
		name, setup, want string
	}{
		{"帳號等待刪除", `UPDATE identity.accounts SET deletion_pending_at = now() WHERE id = '019a0000-0000-7000-8000-000000002001'`, "種子帳號 019a0000-0000-7000-8000-000000002001"},
		{"買家等待刪除", `UPDATE buyer.buyers SET status = 'PENDING_DELETION' WHERE buyer_id = 52002`, "種子買家 52002"},
		{"沒有種子店家的帳號有 SELLER 角色", `INSERT INTO identity.account_roles (account_id, role) VALUES ('019a0000-0000-7000-8000-000000003001', 'SELLER')`, "種子帳號 019a0000-0000-7000-8000-000000003001"},
		{"買家 ID 對不上", `UPDATE buyer.buyers SET account_id = '00000000-0000-7000-800a-000000000bb7' WHERE buyer_id = 52001`, "52001"},
		{"種子以外的預設地址", `UPDATE buyer.shipping_addresses SET is_default = false WHERE address_id = '019a0000-0000-7000-8000-000005200101';
			INSERT INTO buyer.shipping_addresses (address_id, buyer_id, receiver_name, receiver_phone, region_code, postal_code, administrative_area, locality, address_line1, is_default, created_at, updated_at) VALUES (uuidv7(), 52001, 'u', '0900000000', 'TW', '110', '63000', '63000020', '使用者預設路1號', true, now(), now())`, "種子買家 52001 有不在 fixture 內的預設地址"},
		{"補回種子地址會超過上限", `DELETE FROM buyer.shipping_addresses WHERE address_id = '019a0000-0000-7000-8000-000005200102';
			INSERT INTO buyer.shipping_addresses (address_id, buyer_id, receiver_name, receiver_phone, region_code, postal_code, administrative_area, locality, address_line1, is_default, created_at, updated_at)
			SELECT uuidv7(), 52001, 'u', '0900000000', 'TW', '110', '63000', '63000020', '使用者路' || g, false, now(), now() FROM generate_series(1, 19) g`, "種子買家 52001（補回後 21 筆）"},
		{"種子地址 ID 被別的買家佔用", `UPDATE buyer.shipping_addresses SET buyer_id = 52002 WHERE address_id = '019a0000-0000-7000-8000-000005200102'`, "019a0000-0000-7000-8000-000005200102（買家52002）"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := devSeedEnv(t)
			if err := runAccountSeed(t, d); err != nil {
				t.Fatal(err)
			}
			if tc.name == "買家 ID 對不上" {
				mustExec(t, d, `INSERT INTO identity.accounts (id) VALUES ('00000000-0000-7000-800a-000000000bb7')`)
			}
			mustExec(t, d, tc.setup)
			const snapshot = `SELECT (SELECT coalesce(jsonb_agg(to_jsonb(a) ORDER BY id), '[]') FROM identity.accounts a)::text || (SELECT coalesce(jsonb_agg(to_jsonb(b) ORDER BY buyer_id), '[]') FROM buyer.buyers b)::text || (SELECT coalesce(jsonb_agg(to_jsonb(s) ORDER BY address_id), '[]') FROM buyer.shipping_addresses s)::text`
			before := rowJSON(t, d, snapshot)
			err := runAccountSeed(t, d)
			if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "重建本機資料庫") {
				t.Fatalf("應該中止並說明處理方式（含 %q）：%v", tc.want, err)
			}
			if now := rowJSON(t, d, snapshot); now != before {
				t.Errorf("中止之後有列被改動")
			}
		})
	}
}

func openSellerCommand(ctx context.Context, prepare func(*config.Env) error) (*seller.Module, func(), error) {
	c, err := openSeller(ctx, prepare, media.OpenStore)
	if err != nil {
		return nil, nil, err
	}
	return c.Seller, c.Close, nil
}
