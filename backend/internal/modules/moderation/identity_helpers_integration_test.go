//go:build integration

package moderation

import (
	"context"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (f *fixture) hitAccounts(t *testing.T, measureID uuid.UUID, exceptAccount ids.AccountID, at time.Time) []ids.AccountID {
	t.Helper()
	return sellerfixture.HitAccounts(t, f.db, measureID, exceptAccount, at)
}

func (f *fixture) identityBlocked(t *testing.T, taxID string) bool {
	t.Helper()
	accountID, _ := f.open(t)
	return sellerfixture.IdentityBlocked(t, f.seller, accountID, taxID)
}

func (f *fixture) fingerprintRows(t *testing.T, storeID ids.StoreID) int64 {
	t.Helper()
	return sellerfixture.FingerprintRows(t, f.db, storeID)
}

func (f *fixture) copyTaxHashes(t *testing.T, fromStore, toStore ids.StoreID) {
	t.Helper()
	sellerfixture.CopyTaxHashes(t, f.db, fromStore, toStore, f.now)
}

func (f *fixture) firstFingerprintAfter(t *testing.T, storeID ids.StoreID, after time.Time) time.Time {
	t.Helper()
	var at time.Time
	must(t, f.db.Conn(context.Background()).QueryRow(context.Background(),
		"SELECT min(created_at) FROM seller.account_identity_hashes WHERE source_store_id = $1 AND field = 'BANK_FINGERPRINT' AND created_at > $2", storeID, after).Scan(&at))
	return at
}

func (f *fixture) gainedIdentities(t *testing.T, sanction func(storeID ids.StoreID) Measure) (m Measure, accountO ids.AccountID, accountR ids.AccountID) {
	t.Helper()
	_, storeS, subS := f.submittedCompany(t, taxIDOne)
	must(t, approve(f, subS))
	f.setPayment(t, storeS.StoreID, enabledSnapshot)
	accountO, _ = f.approvedWithFingerprints(t, fpShared)
	accountR, storeR := f.open(t)
	f.savedDraft(t, companyDraft(accountR, taxIDTwo))
	f.tick(time.Hour)
	m = sanction(storeS.StoreID)
	f.tick(time.Hour)
	snap := enabledSnapshot
	snap.BankFingerprints = []string{fpShared}
	f.setPayment(t, storeS.StoreID, snap)
	f.copyTaxHashes(t, storeR.StoreID, storeS.StoreID)
	f.tick(time.Hour)
	return m, accountO, accountR
}

func (f *fixture) restrictionMismatches(t *testing.T) int64 {
	t.Helper()
	return f.countRows(t, `SELECT count(*) FROM moderation.measures m
		FULL JOIN seller.restrictions r ON r.source_id = m.id::text
		WHERE (m.kind IN ('SUSPENSION', 'TERMINATION') OR m.id IS NULL)
		  AND (r.id IS NULL OR m.id IS NULL OR r.starts_at IS DISTINCT FROM m.starts_at
		       OR r.ends_at IS DISTINCT FROM m.ends_at OR r.lifted_at IS DISTINCT FROM m.revoked_at)`)
}

func (f *fixture) restrictionsInForce(t *testing.T, accountID ids.AccountID) int64 {
	t.Helper()
	return f.countRows(t, "SELECT count(*) FROM seller.effective_restrictions($2::timestamptz) WHERE account_id = $1", accountID, f.now)
}

func (f *fixture) linkedAccountIDs(t *testing.T, measureID uuid.UUID) []ids.AccountID {
	t.Helper()
	var out []ids.AccountID
	for _, l := range f.measureOf(t, measureID).LinkedAccounts {
		out = append(out, l.AccountID)
	}
	slices.SortFunc(out, ids.AccountID.Compare)
	return out
}
