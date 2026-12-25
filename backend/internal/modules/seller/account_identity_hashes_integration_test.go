//go:build integration

package seller_test

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/seal"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func TestIdentityHashesOutliveThePIIPurgeAndFeedLaterSnapshots(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	account, s := f.loadedStore(t, true)
	if n := f.count(t, "SELECT count(*) FROM seller.account_identity_hashes WHERE source_store_id = $1 AND account_id = $2 AND field = 'TAX_ID'", s.StoreID, account); n != 1 {
		t.Fatalf("統編一把金鑰一列：%d", n)
	}
	_, err := sellerfixture.Close(ctx, f.db, f.module, account)
	must(t, err)
	f.now = f.now.Add(retention.Period(retention.StoreClosure) + time.Second)
	if n, err := f.module.PurgePII(ctx); err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if n := f.count(t, "SELECT count(*) FROM seller.account_identity_hashes WHERE source_store_id = $1", s.StoreID); n != 1 {
		t.Fatalf("防詐保存的 hash 不隨個資清理刪除：%d", n)
	}
	m := f.terminate(t, s.StoreID, GroundFraud)
	if n := f.count(t, "SELECT count(*) FROM seller.measure_identities mi JOIN seller.restrictions r ON r.id = mi.restriction_id WHERE r.source_id = $1::uuid::text AND mi.kind = 'TAX_ID'", m.ID); n != 1 {
		t.Fatalf("快照要含已清理的舊 stint 的統編：%d", n)
	}
	other, _ := f.open(t)
	d := f.savedDraft(t, companyDraft(other, taxIDOne))
	if _, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: other, ExpectedVersion: d.Version}); err == nil {
		t.Fatal("同一個統編不該通過認證")
	}
}

func TestIdentityHashesExpireFiveYearsAfterTheStintCloses(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	account, closed := f.loadedStore(t, true)
	f.submittedCompany(t, taxIDTwo)
	openStore := func() int64 {
		return f.count(t, "SELECT count(*) FROM seller.account_identity_hashes a JOIN seller.stores s ON s.store_id = a.source_store_id WHERE s.status = 'ACTIVE'")
	}
	if openStore() == 0 {
		t.Fatal("營業中的店也要有防詐保存的列")
	}
	_, err := sellerfixture.Close(ctx, f.db, f.module, account)
	must(t, err)
	closedAt := f.now
	rows := func() int64 {
		return f.count(t, "SELECT count(*) FROM seller.account_identity_hashes WHERE source_store_id = $1", closed.StoreID)
	}
	f.now = closedAt.Add(retention.Period(retention.StoreClosure) + time.Second)
	if _, err := f.module.PurgePII(ctx); err != nil {
		t.Fatal(err)
	}
	f.now = closedAt.Add(retention.Period(retention.IdentityHash) - time.Hour)
	if _, err := f.module.PurgePII(ctx); err != nil {
		t.Fatal(err)
	}
	if rows() != 1 {
		t.Fatalf("關店滿 5 年之前不刪：%d", rows())
	}
	f.now = closedAt.Add(retention.Period(retention.IdentityHash) + time.Hour)
	if _, err := f.module.PurgePII(ctx); err != nil {
		t.Fatal(err)
	}
	if rows() != 0 {
		t.Fatalf("關店滿 5 年要刪：%d", rows())
	}
	if openStore() == 0 {
		t.Fatal("營業中的 stint 的列不能被刪")
	}
}

func TestAccountIdentityHashesFollowDraftEdits(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _ := f.open(t)
	draft := f.savedDraft(t, companyDraft(accountID, taxIDOne))
	rows := func() int64 {
		return f.count(t, "SELECT count(*) FROM seller.account_identity_hashes WHERE account_id = $1 AND field = 'TAX_ID'", accountID)
	}
	if rows() != 1 {
		t.Fatalf("寫入時一列：%d", rows())
	}
	before := f.identityHashRows(t, "TAX_ID")
	edited, err := f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: accountID, ExpectedVersion: draft.Version, TaxID: ptr(taxIDTwo)})
	must(t, err)
	after := f.identityHashRows(t, "TAX_ID")
	if rows() != 1 || len(after) != 1 || after["test1"] == before["test1"] {
		t.Fatalf("舊值的列要被修剪，只剩新值的一列：before=%v after=%v", before, after)
	}
	_, err = f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: accountID, ExpectedVersion: edited.Version, TaxID: ptr("")})
	must(t, err)
	if rows() != 0 {
		t.Fatalf("清空欄位之後沒有列：%d", rows())
	}
}

func TestStartupKeyCheckCoversTheAccountIdentityHashes(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	account, _ := f.loadedStore(t, true)
	_, err := sellerfixture.Close(ctx, f.db, f.module, account)
	must(t, err)
	f.now = f.now.Add(retention.Period(retention.StoreClosure) + time.Second)
	if n, err := f.module.PurgePII(ctx); err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if n := f.count(t, "SELECT count(*) FROM seller.measure_identities"); n != 0 {
		t.Fatalf("前提：只剩防詐保存參照金鑰：%d", n)
	}
	if err := f.module.CheckKYCKeys(ctx); err != nil {
		t.Fatalf("同一組金鑰：%v", err)
	}
	newMAC, err := seal.ParseMAC("rot2:" + base64.StdEncoding.EncodeToString([]byte("rotated-kyc-hash-hmac-key-0000002")))
	must(t, err)
	err = f.newModuleWithKeys(t, f.jobs, newMAC).CheckKYCKeys(ctx)
	if err == nil || !strings.Contains(err.Error(), "HASH:test1") {
		t.Fatalf("防詐保存參照的舊 HMAC 金鑰被拿掉時要失敗：%v", err)
	}
}
