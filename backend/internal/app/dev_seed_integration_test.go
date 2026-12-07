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
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/accountdeletion"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func setSellerEnv(t *testing.T) {
	t.Helper()
	setMediaEnv(t, "dev1:ZGV2LW9ubHktbWVkaWEta2VrLTAwMDAwMDAwMDAwMDA=")
	t.Setenv("ORDER_SERVICE_ADDR", "127.0.0.1:1")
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
	t.Setenv("DEV_AUTH_KEY_FILE", path)
	d, err := db.Open(ctx, db.Config{URL: url, MaxConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	for id, email := range map[int64]string{9: "seller1@hawkr.test", 4: "seller2@hawkr.test"} {
		if _, err := d.Pool().Exec(ctx, `INSERT INTO identity.accounts (id, email) OVERRIDING SYSTEM VALUE VALUES ($1, $2)`, id, email); err != nil {
			t.Fatal(err)
		}
	}
	identityModule := identity.New(identity.Deps{DB: d, Events: events.NewBus(), Now: time.Now})
	for _, id := range []int64{9, 4} {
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

type pendingDeletionOrders struct{}

func (pendingDeletionOrders) HasOpenOrders(context.Context, int64) (bool, error) { return true, nil }
func (pendingDeletionOrders) HasOpenStoreOrders(context.Context, int64) (bool, error) {
	return true, nil
}

func requestPendingDeletion(t *testing.T, d *db.DB, accountID int64) {
	t.Helper()
	ctx := context.Background()
	bus := events.NewBus()
	clock := time.Now
	identityModule := identity.New(identity.Deps{DB: d, Events: bus, Now: clock})
	buyerModule := buyer.New(buyer.Deps{DB: d, Events: bus, Media: media.NewFake(), Now: clock})
	if err := buyerModule.OnAccountCreated(ctx, identity.AccountCreated{AccountID: accountID, Name: "測試帳號"}); err != nil {
		t.Fatal(err)
	}
	sellerModule, err := sellerfixture.NewModule(d, clock)
	if err != nil {
		t.Fatal(err)
	}
	deletion := accountdeletion.New(accountdeletion.Deps{
		DB: d, Identity: identityModule, Buyer: buyerModule, Seller: sellerModule, Orders: pendingDeletionOrders{}, Now: clock,
	})
	state, err := deletion.Request(ctx, accountdeletion.RequestInput{AccountID: accountID, Requester: accountdeletion.AccountOwner})
	if err != nil || state != accountdeletion.PendingOrders {
		t.Fatalf("刪帳申請 state=%s err=%v，預期等待未完成訂單", state, err)
	}
}

type seedRestock struct{}

func (seedRestock) NotifyRestocked(context.Context, catalog.RestockedSKU) error { return nil }
func (seedRestock) PurgeSKUSubscriptions(context.Context, []uuid.UUID) error    { return nil }

func recordSeedProductView(t *testing.T, d *db.DB, storeID int64) {
	t.Helper()
	ctx := context.Background()
	var categoryID uuid.UUID
	if err := d.Pool().QueryRow(ctx, `SELECT id FROM catalog.categories WHERE parent_id IS NOT NULL ORDER BY id LIMIT 1`).Scan(&categoryID); err != nil {
		t.Fatal(err)
	}
	bus := events.NewBus()
	events.Subscribe(bus, func(context.Context, catalog.ProductCreated) error { return nil })
	products := catalog.New(catalog.Deps{
		DB: d, NewID: uuid.NewV7, Now: time.Now, Media: media.NewFake(), Events: bus, Restock: seedRestock{}, Jobs: discardJobs{},
		HasActiveMeasure: noCatalogSeller{}.hasActive, HasOpenMatchReview: noCatalogSeller{}.hasOpenReview,
	})
	product, err := products.CreateProduct(ctx, storeID, media.Uploader{ID: 9}, uuid.NewV7(), catalog.ProductInput{
		Title: "瀏覽測試商品", CategoryID: categoryID, Skus: []catalog.SkuInput{{Price: 100}}, Gallery: []catalog.Image{{Token: uuid.NewV7().String()}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	sellerModule, closeFn, err := openSellerCommand(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer closeFn()
	if err := sellerModule.RecordProductView(ctx, product.ID); err != nil {
		t.Fatal(err)
	}
	if n, err := sellerModule.RollupProductViews(ctx); err != nil || n != 1 {
		t.Fatalf("處理商品瀏覽 %d 筆：%v", n, err)
	}
}

func updateSeedProfile(t *testing.T, d *db.DB, storeID int64, name, townCode, prize string) {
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
		StoreID: storeID, ExpectedVersion: store.Version, StoreName: &name, TownCode: &townCode, Prize: &prize,
	}); err != nil {
		t.Fatal(err)
	}
}

// 種子的店家全部在 seller 模組的可曝光集合裡（模組自己的規則判斷，不是 SQL 重寫一份），資料庫參照的金鑰都在執行中的金鑰環裡。種子以 payment 的 fake 同步收款帳戶時，seller 的訂閱者在轉帳能力啟用時公告一次（version 1），全量重新公告之後是 version 2、可曝光。
func TestDevSeedWritesStoresThatTheModuleServesAsExposable(t *testing.T) {
	ctx := context.Background()
	d := devSeedEnv(t)
	var out bytes.Buffer
	if err := runDevSeed(ctx, nil, &out); err != nil {
		t.Fatalf("dev-seed：%v", err)
	}
	if err := runReannounceExposures(ctx, nil, &out); err != nil {
		t.Fatalf("reannounce-exposures：%v", err)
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
		var version int64
		var announced bool
		if err := d.Pool().QueryRow(ctx, `SELECT version, exposable FROM seller.store_exposures WHERE store_id = $1`, s.StoreID).Scan(&version, &announced); err != nil {
			t.Fatal(err)
		}
		if version != 2 || !announced {
			t.Errorf("店 %d 的公告列 = (version %d, exposable %v)，want (2, true)", s.StoreID, version, announced)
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

// 種子店家都有入駐同意的紀錄（開店的 SELLER_TERMS 與已核准的 KYC 要求的文件），版本是現行版本；重跑之後筆數相同，不重複。
// 種子建立的收款帳戶帶店家所屬帳號的聯絡信箱（建立當下向 identity 讀，種子不再傳假信箱）。
// mutation：種子回到傳固定的假信箱，或建立不讀擁有者的信箱 → provider 收到的不是帳號的信箱，失敗。
func TestDevSeedPaymentAccountsAreCreatedWithTheOwnersContactEmail(t *testing.T) {
	ctx := context.Background()
	d := devSeedEnv(t)
	var out bytes.Buffer
	if err := runDevSeed(ctx, nil, &out); err != nil {
		t.Fatalf("dev-seed：%v", err)
	}
	if _, err := d.Pool().Exec(ctx, `DELETE FROM payment.accounts`); err != nil {
		t.Fatal(err)
	}
	c, err := openSeller(ctx, requireDevEnvironment)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	fake := payment.NewFake()
	fake.AutoActive = true
	ids := []int64{devSeedStoreA, devSeedStoreB}
	if err := seedPaymentAccounts(ctx, c, fake, ids, &out); err != nil {
		t.Fatal(err)
	}
	got := fake.ConfigureEmails()
	slices.Sort(got)
	if want := []string{"seller1@hawkr.test", "seller2@hawkr.test"}; !slices.Equal(got, want) {
		t.Fatalf("建立收款帳戶送給 provider 的信箱=%v，want %v", got, want)
	}
}

// 種子店家所屬帳號沒有可用的聯絡信箱時，建立收款帳戶不會成功：種子要回錯誤並指名店家，不能印成功。
// mutation：種子不檢查建立出的外部帳戶 ID → 回 nil，失敗。
func TestDevSeedPaymentAccountsFailsWhenAnOwnerHasNoContactEmail(t *testing.T) {
	ctx := context.Background()
	d := devSeedEnv(t)
	var out bytes.Buffer
	if err := runDevSeed(ctx, nil, &out); err != nil {
		t.Fatalf("dev-seed：%v", err)
	}
	if _, err := d.Pool().Exec(ctx, `DELETE FROM payment.accounts`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Pool().Exec(ctx, `UPDATE identity.accounts SET email = NULL, self_entered_email = NULL WHERE id = (SELECT account_id FROM seller.stores WHERE store_id = $1)`, devSeedStoreA); err != nil {
		t.Fatal(err)
	}
	c, err := openSeller(ctx, requireDevEnvironment)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	fake := payment.NewFake()
	fake.AutoActive = true
	err = seedPaymentAccounts(ctx, c, fake, []int64{devSeedStoreA}, &out)
	if err == nil || !strings.Contains(err.Error(), fmt.Sprint(devSeedStoreA)) {
		t.Fatalf("err=%v，want 指名店家 %d 的錯誤", err, devSeedStoreA)
	}
}

// 種子店家的收款帳戶列屬於別的 provider 且還沒有外部 ID 時，fake 不碰它：種子印出提醒並繼續，不回「建立沒有完成」的錯誤。
// mutation：沒有外部 ID 的檢查放在 provider 的檢查之前 → 回錯誤，失敗（尚未本機執行，需要資料庫）。
func TestDevSeedPaymentAccountsKeepsAnotherProvidersRowWithoutExternalID(t *testing.T) {
	ctx := context.Background()
	d := devSeedEnv(t)
	var out bytes.Buffer
	if err := runDevSeed(ctx, nil, &out); err != nil {
		t.Fatalf("dev-seed：%v", err)
	}
	if _, err := d.Pool().Exec(ctx, `UPDATE payment.accounts SET provider = 'stripe', external_account_id = NULL, create_completed_at = NULL, status = 'NOT_CREATED', transfers_active = false, payouts_active = false, fetched_at = NULL, status_reason = NULL, first_activated_at = NULL, requirements_deadline = NULL WHERE store_id = $1`, devSeedStoreA); err != nil {
		t.Fatal(err)
	}
	c, err := openSeller(ctx, requireDevEnvironment)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	fake := payment.NewFake()
	fake.AutoActive = true
	out.Reset()
	if err := seedPaymentAccounts(ctx, c, fake, []int64{devSeedStoreA}, &out); err != nil {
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
		if err := runDevSeed(ctx, nil, new(bytes.Buffer)); err != nil {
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

// 重跑 dev-seed 重建同一組店家，連同它們的瀏覽彙總一起清掉：留著會讓 product_views_daily 的 FK 擋住刪除，或在 FK 之前留下孤兒。
func TestDevSeedRerunLeavesNoOrphanedViewRows(t *testing.T) {
	ctx := context.Background()
	d := devSeedEnv(t)
	if err := runDevSeed(ctx, nil, new(bytes.Buffer)); err != nil {
		t.Fatalf("dev-seed：%v", err)
	}
	storeID := devSeedStores()[0].StoreID
	recordSeedProductView(t, d, storeID)
	if err := runDevSeed(ctx, nil, new(bytes.Buffer)); err != nil {
		t.Fatalf("第二次 dev-seed：%v", err)
	}
	if n := count(t, d, `SELECT count(*) FROM seller.product_views_daily v WHERE NOT EXISTS (SELECT 1 FROM seller.stores s WHERE s.store_id = v.store_id)`); n != 0 {
		t.Fatalf("有 %d 列瀏覽彙總的店家不存在", n)
	}
	if n := count(t, d, `SELECT count(*) FROM seller.stores`); n != len(devSeedStores()) {
		t.Fatalf("seller.stores 有 %d 列，want %d", n, len(devSeedStores()))
	}
}

func newAccount(t *testing.T, d *db.DB, id int64) {
	t.Helper()
	if _, err := d.Pool().Exec(context.Background(), `INSERT INTO identity.accounts (id) OVERRIDING SYSTEM VALUE VALUES ($1)`, id); err != nil {
		t.Fatal(err)
	}
}

func openStore(t *testing.T, accountID int64, name string) int64 {
	t.Helper()
	c, err := openSeller(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	st, err := c.Seller.Apply(context.Background(), seller.ApplyInput{AcceptedAgreements: seller.CurrentApplyAcceptances(), AccountID: accountID, StoreName: name, ContactPhone: "0912345678", TownCode: "63000050", AddressDetail: "測試路一號"})
	if err != nil {
		t.Fatal(err)
	}
	return st.StoreID
}

func exposureVersions(t *testing.T, d *db.DB) map[int64]int64 {
	t.Helper()
	rows, err := d.Pool().Query(context.Background(), `SELECT store_id, version FROM seller.store_exposures`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[int64]int64{}
	for rows.Next() {
		var id, v int64
		if err := rows.Scan(&id, &v); err != nil {
			t.Fatal(err)
		}
		out[id] = v
	}
	return out
}

func rowJSON(t *testing.T, d *db.DB, query string, args ...any) string {
	t.Helper()
	var s string
	if err := d.Pool().QueryRow(context.Background(), query, args...).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// 重跑 dev-seed 是 idempotent 的 upsert：種子店家留下已解除的停權、改過資料之後回到 fixture 而且可曝光，公告版本只增不減（全量重新公告之後嚴格變大，在途的
// 舊事件版本較低，Java 才會正確丟棄）；種子以外的店家（帳號在種子區間之外，經開店路徑取得 SELLER）、它的公告列、SELLER 角色
// 原封不動；IDENTITY 序號不倒退。
func TestDevSeedRerunRestoresSeedStoresAndLeavesOtherStoresUntouched(t *testing.T) {
	ctx := context.Background()
	d := devSeedEnv(t)
	fixture := devSeedStores()
	ids := []int64{fixture[0].StoreID, fixture[1].StoreID}
	if err := runDevSeed(ctx, nil, new(bytes.Buffer)); err != nil {
		t.Fatalf("dev-seed：%v", err)
	}
	newAccount(t, d, 50001)
	userStore := openStore(t, 50001, "使用者的店")
	insertRiskSuspension(t, d, ids[0], true)
	updateSeedProfile(t, d, ids[1], "被改過", "63000050", "獎")
	if err := runReannounceExposures(ctx, nil, new(bytes.Buffer)); err != nil {
		t.Fatal(err)
	}
	before := exposureVersions(t, d)
	userBefore := rowJSON(t, d, `SELECT to_jsonb(s)::text FROM seller.stores s WHERE store_id = $1`, userStore)
	roleBefore := rowJSON(t, d, `SELECT to_jsonb(r)::text FROM identity.account_roles r WHERE account_id = 50001`)
	var seqBefore int64
	if err := d.Pool().QueryRow(ctx, `SELECT last_value FROM pg_sequences WHERE schemaname = 'seller' AND sequencename = 'stores_store_id_seq'`).Scan(&seqBefore); err != nil {
		t.Fatal(err)
	}

	if err := runDevSeed(ctx, nil, new(bytes.Buffer)); err != nil {
		t.Fatalf("重跑 dev-seed：%v", err)
	}
	if err := runReannounceExposures(ctx, nil, new(bytes.Buffer)); err != nil {
		t.Fatal(err)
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
	if n := count(t, d, `SELECT count(*) FROM seller.stores WHERE store_id = $1 AND (prize IS NOT NULL OR town_code <> '67000180')`, ids[0]) + count(t, d, `SELECT count(*) FROM seller.stores WHERE store_id = $1 AND (prize IS NOT NULL OR town_code <> '10016010')`, ids[1]); n != 0 {
		t.Errorf("種子店家的欄位沒有回到 fixture（%d 家）", n)
	}
	if n := count(t, d, `SELECT count(*) FROM seller.measures WHERE store_id = ANY($1)`, ids) + count(t, d, `SELECT count(*) FROM seller.suspension_periods WHERE store_id = ANY($1)`, ids); n != 0 {
		t.Errorf("種子店家的停權沒有清掉（%d 列）", n)
	}
	after := exposureVersions(t, d)
	for _, id := range ids {
		if after[id] <= before[id] {
			t.Errorf("店 %d 的公告版本 %d，want 嚴格大於重跑前的 %d", id, after[id], before[id])
		}
	}
	if got, want := after[userStore], before[userStore]+1; got != want {
		t.Errorf("使用者的店的公告版本 = %d，want %d（只有全量重新公告加一）", got, want)
	}
	if now := rowJSON(t, d, `SELECT to_jsonb(s)::text FROM seller.stores s WHERE store_id = $1`, userStore); now != userBefore {
		t.Errorf("使用者的店被改動：\n之前 %s\n之後 %s", userBefore, now)
	}
	if now := rowJSON(t, d, `SELECT to_jsonb(r)::text FROM identity.account_roles r WHERE account_id = 50001`); now != roleBefore {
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

// 種子帳號（這裡是 9）名下有種子以外的未關閉店家時，前提檢查失敗並說明處理方式，dev-seed 本身也拒絕；兩者都不寫、不刪任何資料
// （不自動刪店：種子店家寫入會撞上一帳號一家店）。
func TestDevSeedCheckRefusesSeedAccountsThatOwnOtherStores(t *testing.T) {
	ctx := context.Background()
	d := devSeedEnv(t)
	if err := runDevSeed(ctx, []string{"-check"}, new(bytes.Buffer)); err != nil {
		t.Fatalf("乾淨的資料庫上前提檢查應該成立：%v", err)
	}
	other := openStore(t, 9, "種子帳號的店")
	if err := runDevSeed(ctx, nil, new(bytes.Buffer)); err == nil {
		t.Fatal("種子帳號名下有種子以外的店家時 dev-seed 不該寫入")
	}
	err := runDevSeed(ctx, []string{"-check"}, new(bytes.Buffer))
	if err == nil {
		t.Fatal("前提檢查應該失敗")
	}
	for _, want := range []string{"店家 " + strconv.FormatInt(other, 10), "帳號 9", "重建本機資料庫", "不帶 -account"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("錯誤訊息缺少 %q：%v", want, err)
		}
	}
	if n := count(t, d, `SELECT count(*) FROM seller.stores`); n != 1 {
		t.Errorf("seller.stores 有 %d 列，want 只剩使用者的 1 家（沒有寫入、沒有刪除）", n)
	}
	if n := count(t, d, `SELECT count(*) FROM identity.account_roles WHERE account_id = 9 AND role = 'SELLER'`); n != 1 {
		t.Errorf("SELLER 角色被動過")
	}
	newAccount(t, d, 2001)
	buyerStore := openStore(t, 2001, "買家帳號的店")
	if err := runDevSeed(ctx, []string{"-check"}, new(bytes.Buffer)); err == nil || !strings.Contains(err.Error(), "店家 "+strconv.FormatInt(buyerStore, 10)) {
		t.Fatalf("種子買家帳號名下的店家應該被擋下：%v", err)
	}
	closeSeedStore(t, d, buyerStore)
	newAccount(t, d, 60000)
	module, err := sellerfixture.NewModuleWithStoreCode(d, time.Now, func(time.Time) (int64, error) { return 9, nil })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := module.Apply(ctx, seller.ApplyInput{
		AcceptedAgreements: seller.CurrentApplyAcceptances(), AccountID: 60000, StoreName: "佔用種子店碼", ContactPhone: "0912345678", TownCode: "63000050", AddressDetail: "測試路一號",
	}); err != nil {
		t.Fatal(err)
	}
	if err := runDevSeed(ctx, []string{"-check"}, new(bytes.Buffer)); err == nil || !strings.Contains(err.Error(), "store_code 9") {
		t.Fatalf("佔用種子 store_code 的店家應該被擋下：%v", err)
	}
}

// 種子只寫固定 ID 的帳號：保留區間內種子以外的帳號（這裡是 3002）擁有的未關閉店家不擋前提檢查，種子照常執行、那家店原封不動。
func TestDevSeedLeavesStoresOfNonSeedAccountsUntouched(t *testing.T) {
	ctx := context.Background()
	d := devSeedEnv(t)
	newAccount(t, d, 3002)
	other := openStore(t, 3002, "開店的買家")
	if err := runDevSeed(ctx, []string{"-check"}, new(bytes.Buffer)); err != nil {
		t.Fatalf("非種子帳號的店家不該擋前提檢查：%v", err)
	}
	before := rowJSON(t, d, `SELECT to_jsonb(s)::text FROM seller.stores s WHERE store_id = $1`, other)
	seedOK(t)
	seedOK(t)
	if now := rowJSON(t, d, `SELECT to_jsonb(s)::text FROM seller.stores s WHERE store_id = $1`, other); now != before {
		t.Errorf("非種子店家被改動：\n之前 %s\n之後 %s", before, now)
	}
	if n := count(t, d, `SELECT count(*) FROM identity.account_roles WHERE account_id = 3002 AND role = 'SELLER'`); n != 1 {
		t.Errorf("非種子帳號的 SELLER 角色被動過")
	}
}

func seedOK(t *testing.T) {
	t.Helper()
	if err := runDevSeed(context.Background(), nil, new(bytes.Buffer)); err != nil {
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
	module, err := sellerfixture.NewModule(d, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	reviewBy := time.Now().Add(7 * 24 * time.Hour)
	created, err := module.CreateMeasure(context.Background(), seller.CreateMeasureInput{
		AdminID: 1, StoreID: storeID, Kind: seller.MeasureSuspension, StatementToSeller: "s", Note: "n", ReviewBy: &reviewBy,
		Risk: &seller.RiskBasis{Ground: seller.RiskFraud},
	})
	if err != nil {
		t.Fatal(err)
	}
	if revoked {
		if _, err := module.RevokeMeasure(context.Background(), seller.RevokeMeasureInput{
			MeasureID: created.Measure.ID, AdminID: 1, ExpectedVersion: created.Measure.Version, Reason: seller.RevokeAdminCorrection,
		}); err != nil {
			t.Fatal(err)
		}
	}
}

func insertExpiredRiskSuspension(t *testing.T, d *db.DB, storeID int64) {
	t.Helper()
	startedAt := time.Now().UTC().Add(-48 * time.Hour)
	endsAt := startedAt.Add(24 * time.Hour)
	module, err := sellerfixture.NewModule(d, func() time.Time { return startedAt })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := module.CreateMeasure(context.Background(), seller.CreateMeasureInput{
		AdminID: 1, StoreID: storeID, Kind: seller.MeasureSuspension, StatementToSeller: "s", Note: "n", EndsAt: &endsAt,
		Violation: &seller.ViolationBasis{Finding: &seller.NewFinding{Category: policy.Fraud, Severity: seller.SeverityLow}},
	}); err != nil {
		t.Fatal(err)
	}
}

func insertTermination(t *testing.T, d *db.DB, storeID int64) {
	t.Helper()
	module, err := sellerfixture.NewModule(d, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := module.CreateMeasure(context.Background(), seller.CreateMeasureInput{
		AdminID: 1, StoreID: storeID, Kind: seller.MeasureTermination, StatementToSeller: "s", Note: "n",
		Termination: &seller.TerminationBasis{Ground: seller.GroundCeasedBusiness},
	}); err != nil {
		t.Fatal(err)
	}
}

func insertViolationMeasure(t *testing.T, d *db.DB, storeID int64, kind string, withAppeal bool) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	module, err := sellerfixture.NewModule(d, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	var endsAt *time.Time
	if kind == string(seller.MeasureSuspension) {
		ends := time.Now().Add(24 * time.Hour)
		endsAt = &ends
	}
	created, err := module.CreateMeasure(ctx, seller.CreateMeasureInput{
		AdminID: 1, StoreID: storeID, Kind: seller.MeasureKind(kind), StatementToSeller: "s", Note: "n", EndsAt: endsAt,
		Violation: &seller.ViolationBasis{Finding: &seller.NewFinding{Category: policy.Fraud, Severity: seller.SeverityLow}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if withAppeal {
		store, err := module.Store(ctx, storeID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := module.SubmitAppeal(ctx, seller.SubmitAppealInput{
			AccountID: store.AccountID, MeasureID: created.Measure.ID, ExpectedVersion: created.Measure.SellerVersion(),
			Reason: "r", EvidenceTokens: []string{"dev-seed-appeal-evidence"},
		}); err != nil {
			t.Fatal(err)
		}
	}
	return created.Measure.ID
}

// 種子不悄悄還原有下游消費者的生命週期狀態：停權與處分、到期後還沒結束的停權期間、等待刪除、關閉、進行中的刪帳申請，前提檢查與寫入都拒絕、不寫任何資料
// （店家列原封不動），錯誤訊息說明怎麼處理。mutation：拿掉 lifecycleStatesSQL 的停權那一段，「生效中的停權」這一列測試失敗。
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
		}, []string{"種子帳號 9", "生效中的停權措施（RISK）", "EndMeasure"}},
		{"依據認定的停權措施", func(t *testing.T, d *db.DB) {
			measureID := insertViolationMeasure(t, d, ids[1], "SUSPENSION", false)
			if n := count(t, d, `SELECT count(*) FROM seller.measures WHERE id = $1 AND status = 'ENFORCED' AND kind = 'SUSPENSION'`, measureID); n != 1 {
				t.Fatalf("建立的停權措施 %s 不存在或未生效：%d 列", measureID, n)
			}
		}, []string{"種子帳號 4", "生效中的停權措施（VIOLATION）", "RevokeMeasure"}},
		{"生效中的終止合作", func(t *testing.T, d *db.DB) {
			insertTermination(t, d, ids[0])
		}, []string{"種子帳號 9", "生效中的終止合作措施", "RevokeMeasure"}},
		{"進行中的停權期間", func(t *testing.T, d *db.DB) {
			insertExpiredRiskSuspension(t, d, ids[0])
		}, []string{"種子帳號名下的店家 1009", "進行中的停權期間"}},
		{"等待刪除", func(t *testing.T, d *db.DB) {
			requestPendingDeletion(t, d, 4)
		}, []string{"種子帳號名下的店家 1004", "店家狀態 PENDING_DELETION", "重建本機資料庫"}},
		{"已關閉", func(t *testing.T, d *db.DB) {
			closeSeedStore(t, d, ids[0])
		}, []string{"種子帳號名下的店家 1009", "店家狀態 CLOSED"}},
		{"進行中的刪帳申請", func(t *testing.T, d *db.DB) {
			requestPendingDeletion(t, d, 4)
		}, []string{"帳號 [4]", "刪帳申請"}},
		{"種子買家帳號有進行中的刪帳申請", func(t *testing.T, d *db.DB) {
			newAccount(t, d, 2001)
			requestPendingDeletion(t, d, 2001)
		}, []string{"帳號 [2001]", "刪帳申請"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := devSeedEnv(t)
			seedOK(t)
			tc.setup(t, d)
			before := rowJSON(t, d, `SELECT jsonb_agg(to_jsonb(s) ORDER BY store_id)::text FROM seller.stores s`)
			for _, args := range [][]string{{"-check"}, nil} {
				err := runDevSeed(ctx, args, new(bytes.Buffer))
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

// 處分是帳號層級的：種子帳號在別的（已關閉）任期上有生效中的停權與期間，種子也拒絕（否則會替被停權的帳號新開任期）。
// mutation：把 lifecycleStatesSQL 兩段的 `OR ... account_id = ANY($3)` 拿掉，兩個子測試失敗。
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
			old := openStore(t, 9, "舊任期")
			if tc.expired {
				insertExpiredRiskSuspension(t, d, old)
			} else {
				insertRiskSuspension(t, d, old, false)
			}
			closeSeedStore(t, d, old)
			for _, args := range [][]string{{"-check"}, nil} {
				err := runDevSeed(ctx, args, new(bytes.Buffer))
				if err == nil {
					t.Fatalf("dev-seed %v 應該拒絕", args)
				}
				who := "種子帳號名下的店家 " + strconv.FormatInt(old, 10)
				if !tc.expired {
					who = "種子帳號 9"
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
	if _, err := module.CloseCurrent(context.Background(), store.AccountID); err != nil {
		t.Fatal(err)
	}
}

// 種子帳號名下的「已關閉」非種子店家不擋前提檢查（角色已移除，種子動不到它）；種子照常執行、已關閉的店家原封不動。
func TestDevSeedCheckAllowsAClosedStoreOfASeedAccount(t *testing.T) {
	ctx := context.Background()
	d := devSeedEnv(t)
	closed := openStore(t, 9, "開過又關掉的店")
	closeSeedStore(t, d, closed)
	if err := runDevSeed(ctx, []string{"-check"}, new(bytes.Buffer)); err != nil {
		t.Fatalf("已關閉的非種子店家不該擋前提檢查：%v", err)
	}
	before := rowJSON(t, d, `SELECT to_jsonb(s)::text FROM seller.stores s WHERE store_id = $1`, closed)
	seedOK(t)
	if now := rowJSON(t, d, `SELECT to_jsonb(s)::text FROM seller.stores s WHERE store_id = $1`, closed); now != before {
		t.Errorf("已關閉的店家被改動：\n之前 %s\n之後 %s", before, now)
	}
}

func profileChangedEvents(t *testing.T, d *db.DB, storeID int64) int {
	t.Helper()
	return count(t, d, `SELECT count(*) FROM river.river_job WHERE kind = 'legacy.seller_store_profile_changed' AND args->>'store_id' = $1`, strconv.FormatInt(storeID, 10))
}

// 種子還原 profile 時發 StoreProfileChanged（與模組自己寫 profile 同一個事件，經 relay 變成給舊服務的 seller.profile.changed）；profile 沒變的重跑不發。
// mutation：不發事件，第二段的 +1 測試失敗。
func TestDevSeedPublishesTheProfileChangedEventWhenItRestoresTheProfile(t *testing.T) {
	d := devSeedEnv(t)
	seedOK(t)
	a, b := devSeedStores()[0].StoreID, devSeedStores()[1].StoreID
	if profileChangedEvents(t, d, a) == 0 {
		t.Fatalf("第一次寫入（新建的列）也要發事件；river_job 的 kind 或 args 欄位名變了？\n%s", rowJSON(t, d, `SELECT coalesce(jsonb_agg(DISTINCT kind)::text, '[]') FROM river.river_job`))
	}
	baseA, baseB := profileChangedEvents(t, d, a), profileChangedEvents(t, d, b)
	seedOK(t)
	if got := profileChangedEvents(t, d, a); got != baseA {
		t.Errorf("profile 沒變的重跑不該發事件：1009 的事件 %d → %d", baseA, got)
	}
	updateSeedProfile(t, d, a, "被改過", "63000010", "獎")
	seedOK(t)
	if got := profileChangedEvents(t, d, a); got != baseA+1 {
		t.Errorf("還原 profile 要發一個 StoreProfileChanged：1009 的事件 %d → %d，want %d", baseA, got, baseA+1)
	}
	if got := profileChangedEvents(t, d, b); got != baseB {
		t.Errorf("沒被改的 1004 不該有事件：%d → %d", baseB, got)
	}
}

// 種子刪掉的 KYC 證件，它的 media 資產在同一個 transaction 內 MarkDeleted（media 對不存在的資產不動作）；通報與申訴的佐證沒有刪除路徑，
// 資產不 MarkDeleted。業務列照樣被刪。
func TestDevSeedDeletesTheEvidenceRowsItOwns(t *testing.T) {
	d := devSeedEnv(t)
	seedOK(t)
	if err := runReannounceExposures(context.Background(), nil, new(bytes.Buffer)); err != nil {
		t.Fatal(err)
	}
	id := devSeedStores()[0].StoreID
	app := rowJSON(t, d, `SELECT application_id::text FROM seller.kyc_applications WHERE store_id = $1`, id)
	mustExec(t, d, `INSERT INTO seller.kyc_documents (application_id, position, asset_id, object_key) VALUES ($1, 0, '00000000-0000-7000-8000-0000000000c2', 'secure/k1')`, app)
	module, err := sellerfixture.NewModule(d, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := module.SubmitReport(context.Background(), seller.SubmitReportInput{
		StoreID: id, ReporterBuyerID: 7, AccountID: 4, Category: policy.Fraud, Description: "d", EvidenceTokens: []string{"dev-seed-report-evidence"},
	}); err != nil {
		t.Fatal(err)
	}
	measureID := insertViolationMeasure(t, d, id, "WARNING", true)
	if n := count(t, d, `SELECT count(*) FROM seller.measure_request_evidence e JOIN seller.measure_requests r ON r.id = e.request_id WHERE r.measure_id = $1`, measureID); n < 1 {
		t.Fatalf("措施 %s 沒有申訴佐證：%d 列", measureID, n)
	}
	const kycEvidenceAssetID = "00000000-0000-7000-8000-0000000000c2"
	if n := count(t, d, `SELECT count(*) FROM seller.kyc_documents WHERE asset_id = $1`, kycEvidenceAssetID); n < 1 {
		t.Fatalf("KYC 證件沒有待刪列：%d 列", n)
	}
	if n := count(t, d, `SELECT count(*) FROM seller.report_evidence`); n < 1 {
		t.Fatalf("通報沒有佐證列：%d 列", n)
	}
	if n := count(t, d, `SELECT count(*) FROM seller.measure_request_evidence`); n < 1 {
		t.Fatalf("申訴沒有佐證列：%d 列", n)
	}
	seedOK(t)
	if n := count(t, d, `SELECT (SELECT count(*) FROM seller.kyc_documents WHERE asset_id = $1)
		+ (SELECT count(*) FROM seller.report_evidence) + (SELECT count(*) FROM seller.measure_request_evidence)`, kycEvidenceAssetID); n != 0 {
		t.Errorf("種子的證件與佐證列沒有刪乾淨：%d 列", n)
	}
}

// dev-seed 只在本機開發的環境執行：沒有 DEV_AUTH_KEY_FILE，或同時設了 Cloudflare Access，都不寫任何資料。
func TestDevSeedRefusesAnEnvironmentThatIsNotLocalDevelopment(t *testing.T) {
	ctx := context.Background()
	for name, setup := range map[string]func(t *testing.T){
		"沒有 DEV_AUTH_KEY_FILE": func(t *testing.T) { t.Setenv("DEV_AUTH_KEY_FILE", "") },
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
			if err := runDevSeed(ctx, nil, new(bytes.Buffer)); err == nil {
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

// 01-account.sql 是冪等 upsert：重跑結果相同、版本不變；被改動的種子買家個資收斂回 fixture 且版本加一；種子以外的帳號、買家與地址原封不動；序號不倒退。
func TestAccountSeedIsAnIdempotentUpsert(t *testing.T) {
	d := devSeedEnv(t)
	if err := runAccountSeed(t, d); err != nil {
		t.Fatal(err)
	}
	const snapshot = `SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY x.buyer_id), '[]')::text FROM (
		SELECT b.*, (SELECT jsonb_agg(to_jsonb(a) - 'address_id' ORDER BY a.town_code, a.address_detail) FROM buyer.shipping_addresses a WHERE a.buyer_id = b.buyer_id) AS addresses
		FROM buyer.buyers b WHERE b.buyer_id IN (50009, 50004, 52001, 52002, 53001)) x`
	first := rowJSON(t, d, snapshot)
	if err := runAccountSeed(t, d); err != nil {
		t.Fatal(err)
	}
	if again := rowJSON(t, d, snapshot); again != first {
		t.Errorf("重跑改動了列：\n之前 %s\n之後 %s", first, again)
	}

	newAccount(t, d, 2050)
	mustExec(t, d, `INSERT INTO buyer.buyers (buyer_id, account_id, display_name, created_at, updated_at) OVERRIDING SYSTEM VALUE VALUES (52050, 2050, '使用者', now(), now())`)
	mustExec(t, d, `INSERT INTO buyer.shipping_addresses (buyer_id, receiver_name, receiver_phone, town_code, address_detail, is_default, created_at, updated_at) VALUES (52050, 'u', '0900000000', '63000020', '使用者路1號', true, now(), now())`)
	mustExec(t, d, `INSERT INTO buyer.shipping_addresses (buyer_id, receiver_name, receiver_phone, town_code, address_detail, is_default, created_at, updated_at) VALUES (52001, 'u', '0900000000', '63000020', '使用者路2號', false, now(), now())`)
	other := rowJSON(t, d, `SELECT jsonb_agg(to_jsonb(b))::text FROM buyer.buyers b WHERE buyer_id = 52050`)
	mustExec(t, d, `UPDATE buyer.buyers SET display_name = '改過', version = version + 1 WHERE buyer_id = 52001`)
	mustExec(t, d, `UPDATE buyer.shipping_addresses SET is_default = false, address_detail = '改過的地址' WHERE address_id = 5200101`)
	mustExec(t, d, `DELETE FROM buyer.shipping_addresses WHERE address_id = 5200102`)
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
	if n := count(t, d, `SELECT count(*) FROM buyer.shipping_addresses WHERE buyer_id = 52001 AND is_default AND address_detail = '松仁路100號12樓'`); n != 1 {
		t.Errorf("種子預設地址沒有還原")
	}
	if n := count(t, d, `SELECT count(*) FROM buyer.shipping_addresses WHERE address_id = 5200102 AND address_detail = '南京東路三段50號8樓'`); n != 1 {
		t.Errorf("被刪的種子地址沒有補回")
	}
	if n := count(t, d, `SELECT count(*) FROM buyer.shipping_addresses WHERE address_detail LIKE '使用者路%'`); n != 2 {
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

// 01 遇到有下游消費者的生命週期狀態或與 fixture 對不上的資料就整個中止，不寫任何列。
func TestAccountSeedRefusesStateItWouldHaveToRevert(t *testing.T) {
	for _, tc := range []struct {
		name, setup, want string
	}{
		{"帳號等待刪除", `UPDATE identity.accounts SET deletion_pending_at = now() WHERE id = 2001`, "種子帳號 2001"},
		{"買家等待刪除", `UPDATE buyer.buyers SET status = 'PENDING_DELETION' WHERE buyer_id = 52002`, "種子買家 52002"},
		{"沒有種子店家的帳號有 SELLER 角色", `INSERT INTO identity.account_roles (account_id, role) VALUES (3001, 'SELLER')`, "種子帳號 3001"},
		{"買家 ID 對不上", `UPDATE buyer.buyers SET account_id = 2999 WHERE buyer_id = 52001`, "52001"},
		{"種子以外的預設地址", `UPDATE buyer.shipping_addresses SET is_default = false WHERE address_id = 5200101;
			INSERT INTO buyer.shipping_addresses (buyer_id, receiver_name, receiver_phone, town_code, address_detail, is_default, created_at, updated_at) VALUES (52001, 'u', '0900000000', '63000020', '使用者預設路1號', true, now(), now())`, "種子買家 52001 有不在 fixture 內的預設地址"},
		{"補回種子地址會超過上限", `DELETE FROM buyer.shipping_addresses WHERE address_id = 5200102;
			INSERT INTO buyer.shipping_addresses (buyer_id, receiver_name, receiver_phone, town_code, address_detail, is_default, created_at, updated_at)
			SELECT 52001, 'u', '0900000000', '63000020', '使用者路' || g, false, now(), now() FROM generate_series(1, 19) g`, "種子買家 52001（補回後 21 筆）"},
		{"種子地址 ID 被別的買家佔用", `UPDATE buyer.shipping_addresses SET buyer_id = 52002 WHERE address_id = 5200102`, "5200102（買家52002）"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := devSeedEnv(t)
			if err := runAccountSeed(t, d); err != nil {
				t.Fatal(err)
			}
			if tc.name == "買家 ID 對不上" {
				mustExec(t, d, `INSERT INTO identity.accounts (id) OVERRIDING SYSTEM VALUE VALUES (2999)`)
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
