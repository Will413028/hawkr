//go:build integration

package seller_test

import (
	"context"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

const (
	fpShared = "fp_shared_bank_0001"
	fpOther  = "fp_other_bank_0002"
)

func (f *fixture) approvedWithFingerprints(t *testing.T, fingerprints ...string) (int64, Store) {
	t.Helper()
	accountID, s, sub := f.submitted(t)
	must(t, approve(f, sub))
	snap := enabledSnapshot
	snap.BankFingerprints = fingerprints
	f.setPayment(t, s.StoreID, snap)
	return accountID, s
}

func (f *fixture) fingerprintRows(t *testing.T, storeID int64) int64 {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM seller.account_identity_hashes WHERE source_store_id = $1 AND field = 'BANK_FINGERPRINT'", storeID)
}

func TestSharedProviderBankFingerprintIsListedButNeverTerminates(t *testing.T) {
	t.Parallel()
	f := setup(t)
	accountS, sS := f.approvedWithFingerprints(t, fpShared)
	accountO, sO := f.approvedWithFingerprints(t, fpShared)
	accountN, _ := f.approvedWithFingerprints(t, fpOther)
	source := f.terminate(t, sS.StoreID, GroundFraud)
	byAccount := map[int64]LinkedAccount{}
	for _, l := range f.measureOf(t, source.ID).LinkedAccounts {
		byAccount[l.AccountID] = l
	}
	if len(byAccount) != 1 {
		t.Fatalf("只有共用 fingerprint 的 O 命中（N 的 fingerprint 不同）：%+v", byAccount)
	}
	if o := byAccount[accountO]; o.Matched != LinkedBankAccount || o.CanCreateLinkedTermination || o.TerminationEffect != nil || o.StoreID != sO.StoreID {
		t.Fatalf("fingerprint 命中只列出：%+v", o)
	}
	src := source.ID
	if _, err := f.createTermination(sO.StoreID, GroundLinkedAccount, func(in *CreateMeasureInput) { in.Termination.SourceMeasureID = &src }); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("只命中 fingerprint 不能建立關聯終止：%v", err)
	}
	for _, a := range []int64{accountO, accountN} {
		if n := f.count(t, "SELECT count(*) FROM seller.measures WHERE account_id = $1", a); n != 0 {
			t.Fatalf("命中不自動建立任何措施：帳號 %d 有 %d 筆", a, n)
		}
	}
	_ = accountS
}

func TestBankFingerprintRowsAreIdempotentKeptAndNeverPlaintext(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.module = f.newModuleWithKeys(t, f.jobs, rotatedMAC(t))
	_, s := f.approvedWithFingerprints(t, fpShared, fpOther)
	keys := f.count(t, "SELECT count(DISTINCT key_id) FROM seller.account_identity_hashes WHERE source_store_id = $1 AND field = 'BANK_FINGERPRINT'", s.StoreID)
	if keys != 2 {
		t.Fatalf("前提：金鑰環兩把金鑰：%d", keys)
	}
	if n := f.fingerprintRows(t, s.StoreID); n != keys*2 {
		t.Fatalf("2 個 fingerprint × %d 把金鑰：%d", keys, n)
	}
	f.setPayment(t, s.StoreID, payment.Snapshot{Transfers: payment.CapabilityActive, PayoutsActive: true, BankFingerprints: []string{fpShared, fpOther}})
	if n := f.fingerprintRows(t, s.StoreID); n != keys*2 {
		t.Fatalf("重複同步不增加列：%d", n)
	}
	f.setPayment(t, s.StoreID, enabledSnapshot)
	if n := f.fingerprintRows(t, s.StoreID); n != keys*2 {
		t.Fatalf("fingerprint 從快照消失，列仍保留：%d", n)
	}
	f.setPayment(t, s.StoreID, payment.Snapshot{Transfers: payment.CapabilityActive, PayoutsActive: true, BankFingerprints: []string{"fp_third_bank_0003"}})
	if n := f.fingerprintRows(t, s.StoreID); n != keys*3 {
		t.Fatalf("新的 fingerprint 另外加列：%d", n)
	}
	for _, fp := range []string{fpShared, fpOther, "fp_third_bank_0003"} {
		if n := f.count(t, "SELECT count(*) FROM seller.account_identity_hashes r WHERE r::text LIKE '%' || $1 || '%'", fp); n != 0 {
			t.Fatalf("account_identity_hashes 有 fingerprint 明文：%d", n)
		}
	}
}

func TestMeasureSnapshotCarriesTheBankFingerprintAsBankAccount(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, s := f.approvedWithFingerprints(t, fpShared)
	m := f.terminate(t, s.StoreID, GroundFraud)
	if n := f.count(t, "SELECT count(*) FROM seller.measure_identities mi JOIN seller.restrictions r ON r.id = mi.restriction_id WHERE r.source_id = $1::uuid::text AND mi.kind = 'BANK_ACCOUNT'", m.ID); n != 1 {
		t.Fatalf("快照要有 fingerprint 一列（BANK_ACCOUNT）：%d", n)
	}
	if n := f.count(t, "SELECT count(*) FROM seller.measure_identities r WHERE r::text LIKE '%' || $1 || '%'", fpShared); n != 0 {
		t.Fatalf("快照有 fingerprint 明文：%d", n)
	}
}

func TestBankFingerprintRowsExpireWithTheStint(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	account, s := f.approvedWithFingerprints(t, fpShared)
	_, err := sellerfixture.Close(ctx, f.db, f.module, account)
	must(t, err)
	closedAt := f.now
	f.now = closedAt.Add(retention.Period(retention.StoreClosure) + time.Second)
	if _, err := f.module.PurgePII(ctx); err != nil {
		t.Fatal(err)
	}
	f.now = closedAt.Add(retention.Period(retention.IdentityHash) - time.Hour)
	if _, err := f.module.PurgePII(ctx); err != nil {
		t.Fatal(err)
	}
	if f.fingerprintRows(t, s.StoreID) == 0 {
		t.Fatal("關店滿 5 年之前不刪")
	}
	f.now = closedAt.Add(retention.Period(retention.IdentityHash) + time.Hour)
	if _, err := f.module.PurgePII(ctx); err != nil {
		t.Fatal(err)
	}
	if n := f.fingerprintRows(t, s.StoreID); n != 0 {
		t.Fatalf("關店滿 5 年要刪：%d", n)
	}
}

func TestLinkedAccountLookupUsesTheFingerprintHashIndex(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, sS := f.approvedWithFingerprints(t, fpShared)
	accountO, _ := f.approvedWithFingerprints(t, fpShared)
	source := f.terminate(t, sS.StoreID, GroundFraud)
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		c := f.db.Conn(ctx)
		for _, sql := range []string{
			`INSERT INTO seller.stores (store_code, account_id, store_name, currency, created_at, updated_at)
				SELECT 2800000000 + g, 500000 + g, 'x', 'TWD', now(), now() FROM generate_series(1, 20000) g`,
			`INSERT INTO seller.account_identity_hashes (source_store_id, field, key_id, hash, account_id, created_at)
				SELECT s.store_id, 'BANK_FINGERPRINT', k, decode(md5(s.store_id::text || k) || md5(k || s.store_id::text), 'hex'), s.account_id, now()
				FROM seller.stores s, (VALUES ('test1'), ('rot2')) v(k) WHERE s.store_code > 2800000000`,
		} {
			if _, err := c.Exec(ctx, sql); err != nil {
				return err
			}
		}
		return nil
	}))
	for _, table := range []string{"stores", "account_identity_hashes", "measure_identities"} {
		_, err := f.db.Conn(ctx).Exec(ctx, "ANALYZE seller."+table)
		must(t, err)
	}
	rec := &recorder{inner: f.db.Conn(ctx)}
	hits, err := store.New(rec).LinkedAccountHits(ctx, store.LinkedAccountHitsParams{At: f.now, MeasureID: source.ID, ExceptAccountID: sS.AccountID})
	must(t, err)
	if len(hits) != 1 || hits[0].AccountID != accountO || hits[0].Field != "BANK_FINGERPRINT" {
		t.Fatalf("hits=%+v", hits)
	}
	plan := f.explain(t, rec)
	t.Logf("LinkedAccountHits：\n%s", plan)
	if !strings.Contains(plan, "Index Scan using account_identity_hashes_hash on account_identity_hashes") && !strings.Contains(plan, "Index Only Scan using account_identity_hashes_hash on account_identity_hashes") {
		t.Errorf("LinkedAccountHits 實際查詢要以 account_identity_hashes_hash 索引查找：\n%s", plan)
	}
	if strings.Contains(plan, "Seq Scan on account_identity_hashes") {
		t.Errorf("LinkedAccountHits 實際查詢不得掃描整張 account_identity_hashes：\n%s", plan)
	}
}

func TestMeasureIdentityMatchesUsesTheHashIndexes(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, sS := f.approvedWithFingerprints(t, fpShared)
	f.terminate(t, sS.StoreID, GroundFraud)
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		c := f.db.Conn(ctx)
		for _, sql := range []string{
			`INSERT INTO seller.stores (store_code, account_id, store_name, currency, created_at, updated_at)
				SELECT 2800000000 + g, 500000 + g, 'x', 'TWD', now(), now() FROM generate_series(1, 20000) g`,
			`INSERT INTO seller.account_identity_hashes (source_store_id, field, key_id, hash, account_id, created_at)
				SELECT s.store_id, 'BANK_FINGERPRINT', k, decode(md5(s.store_id::text || k) || md5(k || s.store_id::text), 'hex'), s.account_id, now()
				FROM seller.stores s, (VALUES ('test1'), ('rot2')) v(k) WHERE s.store_code > 2800000000`,
		} {
			if _, err := c.Exec(ctx, sql); err != nil {
				return err
			}
		}
		return nil
	}))
	f.seedHistory(t, 3000, 0, 6000, 6000, 0, 0)
	_, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO seller.measure_identities (restriction_id, kind, key_id, hash)
		SELECT r.id, k.kind, 'test1', decode(md5(m.id::text || k.kind) || md5(k.kind || m.id::text), 'hex')
		FROM seller.measures m JOIN seller.restrictions r ON r.source_id = m.id::text, (VALUES ('TAX_ID'), ('BANK_ACCOUNT')) k(kind) WHERE m.created_by_admin_id = 1`)
	must(t, err)
	for _, table := range []string{"stores", "account_identity_hashes", "measures", "restrictions", "measure_identities"} {
		_, err := f.db.Conn(ctx).Exec(ctx, "ANALYZE seller."+table)
		must(t, err)
	}
	rec := &recorder{inner: f.db.Conn(ctx)}
	_, err = store.New(rec).MeasureIdentityMatches(ctx, store.MeasureIdentityMatchesParams{At: f.now, Hashes: [][]byte{[]byte("no-such-hash")}, AccountID: 0})
	must(t, err)
	plan := f.explain(t, rec)
	t.Logf("MeasureIdentityMatches：\n%s", plan)
	for _, table := range []string{"account_identity_hashes", "measure_identities"} {
		if strings.Contains(plan, "Seq Scan on "+table) {
			t.Errorf("不得掃描整張 %s：\n%s", table, plan)
		}
	}
	if !regexp.MustCompile(`Index (Only )?Scan using measure_identities_hash on measure_identities`).MatchString(plan) {
		t.Errorf("快照那一段要以 measure_identities_hash 索引查找：\n%s", plan)
	}
	for _, scan := range []string{"Seq Scan on measures", "Bitmap Heap Scan on measures", "Seq Scan on restrictions", "restrictions_active_open", "restrictions_active_timed"} {
		if strings.Contains(plan, scan) {
			t.Errorf("措施只能由命中的 hash 驅動探測，不得先掃生效中的措施（%s）：\n%s", scan, plan)
		}
	}
}
