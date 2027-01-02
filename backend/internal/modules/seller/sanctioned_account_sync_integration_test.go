//go:build integration

package seller_test

import (
	"slices"
	"testing"
	"time"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (f *fixture) bankFingerprintRowsAfter(t *testing.T, storeID ids.StoreID, at time.Time) int64 {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM seller.account_identity_hashes WHERE source_store_id = $1 AND field = 'BANK_FINGERPRINT' AND created_at > $2", storeID, at)
}

func TestSuspendedAccountStillRecordsANewFingerprintOnSync(t *testing.T) {
	t.Parallel()
	f := setup(t)
	accountID, s := f.approvedWithFingerprints(t, fpShared)
	before := f.fingerprintRows(t, s.StoreID)
	f.tick(time.Hour)
	m := f.suspend(t, s.StoreID)
	f.tick(time.Hour)
	if !f.effectiveAt(t, accountID, f.now) {
		t.Fatalf("停權應已生效")
	}
	snap := enabledSnapshot
	snap.BankFingerprints = []string{fpShared, fpOther}
	f.setPayment(t, s.StoreID, snap)
	if got := f.bankFingerprintRowsAfter(t, s.StoreID, m.StartsAt); got == 0 {
		t.Fatalf("停權生效中同步新的 fingerprint 沒有寫入任何列")
	}
	if got, want := f.fingerprintRows(t, s.StoreID)-before, f.bankFingerprintRowsAfter(t, s.StoreID, m.StartsAt); got != want {
		t.Fatalf("新增的列=%d，處分之後寫入的列=%d，兩者應一致（舊列不變）", got, want)
	}
}

func TestTerminatedAccountStillRecordsANewFingerprintOnSync(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, s := f.approvedWithFingerprints(t, fpShared)
	before := f.fingerprintRows(t, s.StoreID)
	f.tick(time.Hour)
	m := f.terminate(t, s.StoreID, GroundFraud)
	f.tick(time.Hour)
	f.effect(t, m)
	if got := f.storeRow(t, s.StoreID); got.Status != Closed || got.Closure == nil || !slices.Contains(got.Closure.Reasons, ClosedByTermination) {
		t.Fatalf("終止之後要關店：%+v", got)
	}
	f.tick(time.Hour)
	snap := enabledSnapshot
	snap.BankFingerprints = []string{fpShared, fpOther}
	f.setPayment(t, s.StoreID, snap)
	if got := f.bankFingerprintRowsAfter(t, s.StoreID, m.StartsAt); got == 0 {
		t.Fatalf("終止生效之後同步新的 fingerprint 沒有寫入任何列")
	}
	if got, want := f.fingerprintRows(t, s.StoreID)-before, f.bankFingerprintRowsAfter(t, s.StoreID, m.StartsAt); got != want {
		t.Fatalf("新增的列=%d，處分之後寫入的列=%d，兩者應一致（舊列不變）", got, want)
	}
}
