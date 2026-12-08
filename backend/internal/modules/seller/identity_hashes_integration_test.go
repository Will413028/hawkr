//go:build integration

package seller_test

import (
	"context"
	"encoding/base64"
	"testing"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/seal"
)

func rotatedMAC(t *testing.T) *seal.MAC {
	t.Helper()
	b64 := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	mac, err := seal.ParseMAC("rot2:" + b64("rotated-kyc-hash-hmac-key-0000002") + "," + "test1:" + b64("test-kyc-hash-hmac-key-000000001"))
	must(t, err)
	return mac
}

func (f *fixture) identityHashRows(t *testing.T, field string) map[string]string {
	t.Helper()
	ctx := context.Background()
	rows, err := f.db.Conn(ctx).Query(ctx, `SELECT key_id, encode(hash, 'hex') FROM seller.account_identity_hashes WHERE field = $1`, field)
	must(t, err)
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var key, hash string
		must(t, rows.Scan(&key, &hash))
		out[key] = hash
	}
	must(t, rows.Err())
	return out
}

func hex(b []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 0, len(b)*2)
	for _, c := range b {
		out = append(out, digits[c>>4], digits[c&0xf])
	}
	return string(out)
}

func TestIdentityHashesFollowTheApplication(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _ := f.open(t)
	draft := f.savedDraft(t, companyDraft(accountID, taxIDOne))
	if got := f.identityHashRows(t, "TAX_ID"); len(got) != 1 || got["test1"] == "" {
		t.Fatalf("輪替前只有舊金鑰的列：%v", got)
	}
	mac := rotatedMAC(t)
	f.module = f.newModuleWithKeys(t, f.jobs, mac)
	edited, err := f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: accountID, ExpectedVersion: draft.Version, TaxID: ptr(taxIDTwo)})
	must(t, err)
	want := map[string]string{}
	for _, h := range mac.SumAll(model.IdentityInput(model.IdentityTaxID, taxIDTwo)) {
		want[h.KeyID] = hex(h.Sum)
	}
	got := f.identityHashRows(t, "TAX_ID")
	if len(got) != 2 || got["rot2"] != want["rot2"] || got["test1"] != want["test1"] {
		t.Fatalf("編輯後每把金鑰各一列、都是新值的 hash：%v want %v", got, want)
	}
	_, err = f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: accountID, ExpectedVersion: edited.Version, TaxID: ptr("")})
	must(t, err)
	if got := f.identityHashRows(t, "TAX_ID"); len(got) != 0 {
		t.Fatalf("清空欄位之後沒有列：%v", got)
	}
}

func TestRehashFillsTheKeysAddedByARotation(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, sA, _ := f.submittedCompany(t, taxIDOne)
	accountB, _, _ := f.submittedCompany(t, taxIDOne)
	mac := rotatedMAC(t)
	f.module = f.newModuleWithKeys(t, f.jobs, mac)
	if n := f.count(t, "SELECT count(*) FROM seller.account_identity_hashes WHERE key_id = 'rot2'"); n != 0 {
		t.Fatalf("輪替後既有申請還沒有新金鑰的列：%d", n)
	}
	n, err := f.module.RehashKYCIdentities(ctx)
	must(t, err)
	if n != 2 {
		t.Fatalf("補算 2 筆申請：%d", n)
	}
	want := ""
	for _, h := range mac.SumAll(model.IdentityInput(model.IdentityTaxID, taxIDOne)) {
		if h.KeyID == "rot2" {
			want = hex(h.Sum)
		}
	}
	if got := f.identityHashRows(t, "TAX_ID"); got["rot2"] != want {
		t.Fatalf("補算的 hash 要等於以新金鑰直接算的：%s want %s", got["rot2"], want)
	}
	if total := f.count(t, "SELECT count(*) FROM seller.account_identity_hashes WHERE field = 'TAX_ID'"); total != 4 {
		t.Fatalf("兩個 stint × 兩把金鑰 = 4 列：%d", total)
	}
	if again, err := f.module.RehashKYCIdentities(ctx); err != nil || again != 0 {
		t.Fatalf("補完之後再跑什麼都不做：%d %v", again, err)
	}
	source := f.terminate(t, sA.StoreID, GroundFraud)
	linked := f.measureOf(t, source.ID).LinkedAccounts
	if len(linked) != 1 || linked[0].AccountID != accountB || linked[0].Matched != LinkedUBN {
		t.Fatalf("補算之後仍列出同統編的帳號：%+v", linked)
	}
}

func TestRehashCoversEveryTaxIDOfTheSameStore(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s, _ := f.submittedCompany(t, taxIDOne)
	_, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO seller.kyc_applications (application_id, store_id, status, submission_seq, seller_type, company_name, tax_id, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'CANCELLED', 0, 'COMPANY', '測試公司', $2, $3, $3)`, s.StoreID, taxIDTwo, f.now)
	must(t, err)
	mac := rotatedMAC(t)
	f.module = f.newModuleWithKeys(t, f.jobs, mac)
	if _, err := f.module.RehashKYCIdentities(ctx); err != nil {
		t.Fatal(err)
	}
	for _, taxID := range []string{taxIDOne, taxIDTwo} {
		var n int
		must(t, f.db.Conn(ctx).QueryRow(ctx, `SELECT count(*) FROM seller.account_identity_hashes WHERE source_store_id = $1 AND field = 'TAX_ID' AND key_id = 'rot2' AND hash = $2`,
			s.StoreID, sumFor(mac, "rot2", taxID)).Scan(&n))
		if n != 1 {
			t.Fatalf("統編 %s 要有 rot2 的 hash：%d", taxID, n)
		}
	}
}

func seal2(mac *seal.MAC, taxID string) []seal.Hash {
	return mac.SumAll(model.IdentityInput(model.IdentityTaxID, taxID))
}

func sumFor(mac *seal.MAC, keyID, taxID string) []byte {
	for _, h := range seal2(mac, taxID) {
		if h.KeyID == keyID {
			return h.Sum
		}
	}
	return nil
}
