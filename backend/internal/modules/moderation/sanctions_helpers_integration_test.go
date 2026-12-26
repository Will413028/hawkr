//go:build integration

package moderation

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/seal"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

const (
	taxIDOne      = sellerfixture.TaxIDOne
	taxIDTwo      = sellerfixture.TaxIDTwo
	fpShared      = sellerfixture.FingerprintShared
	fpOther       = sellerfixture.FingerprintOther
	closureRowSQL = sellerfixture.ClosureRowSQL
)

var enabledSnapshot = sellerfixture.EnabledSnapshot

func kycDraft(accountID int64) seller.KYCDraftInput { return sellerfixture.KYCDraft(accountID) }

func companyDraft(accountID int64, taxID string) seller.KYCDraftInput {
	return sellerfixture.CompanyDraft(accountID, taxID)
}

func (f *fixture) savedDraft(t *testing.T, in seller.KYCDraftInput) seller.KYCApplication {
	t.Helper()
	return sellerfixture.SaveDraft(t, f.seller, in)
}

func (f *fixture) submitted(t *testing.T) (int64, seller.Store, seller.KYCApplication) {
	t.Helper()
	accountID, s := f.open(t)
	return accountID, s, sellerfixture.Submit(t, f.seller, kycDraft(accountID))
}

func (f *fixture) submittedCompany(t *testing.T, taxID string) (int64, seller.Store, seller.KYCApplication) {
	t.Helper()
	accountID, s := f.open(t)
	return accountID, s, sellerfixture.Submit(t, f.seller, companyDraft(accountID, taxID))
}

func approve(f *fixture, a seller.KYCApplication) error { return sellerfixture.Approve(f.seller, a) }

func anIssue() []seller.KYCIssue { return sellerfixture.AnIssue() }

func (f *fixture) reject(t *testing.T, a seller.KYCApplication, issues ...seller.KYCIssue) seller.KYCAdminApplication {
	t.Helper()
	rej, err := sellerfixture.Reject(f.seller, a, issues...)
	must(t, err)
	return rej
}

func (f *fixture) setPayment(t *testing.T, storeID int64, s payment.Snapshot) {
	t.Helper()
	sellerfixture.SetPayment(t, f.payments, f.paymentFake, storeID, s)
}

func (f *fixture) approvedWithFingerprints(t *testing.T, fingerprints ...string) (int64, seller.Store) {
	t.Helper()
	accountID, s, sub := f.submitted(t)
	must(t, approve(f, sub))
	snap := enabledSnapshot
	snap.BankFingerprints = fingerprints
	f.setPayment(t, s.StoreID, snap)
	return accountID, s
}

func (f *fixture) exposable(t *testing.T) (int64, seller.Store) {
	t.Helper()
	accountID, s, sub := f.submitted(t)
	must(t, approve(f, sub))
	f.setPayment(t, s.StoreID, enabledSnapshot)
	cur, err := f.seller.Store(context.Background(), s.StoreID)
	must(t, err)
	logo, _ := f.stagePublic(t, media.Uploader{ID: accountID})
	s, err = f.seller.UpdateProfile(context.Background(), seller.UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: cur.Version, LogoToken: logo, UploaderID: accountID}, nil)
	must(t, err)
	return accountID, s
}

func (f *fixture) exposed(t *testing.T, ids ...int64) []int64 {
	t.Helper()
	return sellerfixture.Exposed(t, f.seller, ids...)
}

func (f *fixture) firstFingerprintAt(t *testing.T, storeID int64) time.Time {
	t.Helper()
	var at time.Time
	must(t, f.db.Conn(context.Background()).QueryRow(context.Background(),
		"SELECT min(created_at) FROM seller.account_identity_hashes WHERE source_store_id = $1 AND field = 'BANK_FINGERPRINT'", storeID).Scan(&at))
	return at
}

func (f *fixture) row(t *testing.T, table, key string, id any) map[string]any {
	t.Helper()
	var out map[string]any
	must(t, json.Unmarshal(sellerfixture.Row(t, f.db, table, key, id), &out))
	return out
}

func (f *fixture) purged(t *testing.T, storeID int64) bool {
	t.Helper()
	return sellerfixture.Purged(t, f.db, storeID)
}

func (f *fixture) retired(t *testing.T, storeID int64) bool {
	t.Helper()
	return sellerfixture.Retired(t, f.db, storeID)
}

func rotatedMAC(t *testing.T) *seal.MAC {
	t.Helper()
	mac, err := sellerfixture.RotatedMAC()
	must(t, err)
	return mac
}

func fileData(t *testing.T, c seller.FileContent) []byte {
	t.Helper()
	return sellerfixture.FileData(t, c)
}

func wantViolation(t *testing.T, name string, err error, constraint string) {
	t.Helper()
	sellerfixture.WantViolation(t, name, err, constraint)
}

func wantKind(t *testing.T, err error, kind apperr.Kind) {
	t.Helper()
	sellerfixture.WantKind(t, err, kind)
}

func day(y int, m time.Month, d int) time.Time { return sellerfixture.Day(y, m, d) }

type closureRow struct {
	by, measureID *string
}

func (f *fixture) closureOf(t *testing.T, storeID int64) closureRow {
	t.Helper()
	var r closureRow
	ctx := context.Background()
	must(t, f.db.Conn(ctx).QueryRow(ctx, closureRowSQL+" AND c.reopened_at IS NULL GROUP BY c.store_id, c.closed_at", storeID).Scan(&r.by, &r.measureID))
	return r
}

func (f *fixture) ownerClose(ctx context.Context, accountID, storeID int64) error {
	if _, err := f.seller.CloseCurrent(ctx, accountID); err != nil {
		return err
	}
	return f.db.InTx(ctx, func(ctx context.Context) error {
		_, err := f.seller.CloseIfClosing(ctx, storeID)
		return err
	})
}
