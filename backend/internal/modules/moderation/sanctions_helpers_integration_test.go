//go:build integration

package moderation

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"errors"
	"strings"
	"sync"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/seal"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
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

func kycDraft(accountID ids.AccountID) seller.KYCDraftInput { return sellerfixture.KYCDraft(accountID) }

func companyDraft(accountID ids.AccountID, taxID string) seller.KYCDraftInput {
	return sellerfixture.CompanyDraft(accountID, taxID)
}

func (f *fixture) savedDraft(t *testing.T, in seller.KYCDraftInput) seller.KYCApplication {
	t.Helper()
	return sellerfixture.SaveDraft(t, f.seller, in)
}

func (f *fixture) submitted(t *testing.T) (ids.AccountID, seller.Store, seller.KYCApplication) {
	t.Helper()
	accountID, s := f.open(t)
	return accountID, s, sellerfixture.Submit(t, f.seller, kycDraft(accountID))
}

func (f *fixture) submittedCompany(t *testing.T, taxID string) (ids.AccountID, seller.Store, seller.KYCApplication) {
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

func (f *fixture) setPayment(t *testing.T, storeID ids.StoreID, s payment.Snapshot) {
	t.Helper()
	sellerfixture.SetPayment(t, f.payments, f.paymentFake, storeID, s)
}

func (f *fixture) approvedWithFingerprints(t *testing.T, fingerprints ...string) (ids.AccountID, seller.Store) {
	t.Helper()
	accountID, s, sub := f.submitted(t)
	must(t, approve(f, sub))
	snap := enabledSnapshot
	snap.BankFingerprints = fingerprints
	f.setPayment(t, s.StoreID, snap)
	return accountID, s
}

func (f *fixture) exposable(t *testing.T) (ids.AccountID, seller.Store) {
	t.Helper()
	accountID, s, sub := f.submitted(t)
	must(t, approve(f, sub))
	f.setPayment(t, s.StoreID, enabledSnapshot)
	cur, err := f.seller.Store(context.Background(), s.StoreID)
	must(t, err)
	logo, _ := f.stagePublic(t, media.Uploader{AccountID: accountID})
	s, err = f.seller.UpdateProfile(context.Background(), seller.UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: cur.Version, LogoToken: logo, UploaderID: accountID}, nil)
	must(t, err)
	return accountID, s
}

func (f *fixture) exposed(t *testing.T, list ...ids.StoreID) []ids.StoreID {
	t.Helper()
	return sellerfixture.Exposed(t, f.seller, list...)
}

func (f *fixture) firstFingerprintAt(t *testing.T, storeID ids.StoreID) time.Time {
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

func (f *fixture) purged(t *testing.T, storeID ids.StoreID) bool {
	t.Helper()
	return sellerfixture.Purged(t, f.db, storeID)
}

func (f *fixture) retired(t *testing.T, storeID ids.StoreID) bool {
	t.Helper()
	return sellerfixture.Retired(t, f.db, storeID)
}

func rotatedMAC(t *testing.T) *seal.MAC {
	t.Helper()
	mac, err := sellerfixture.RotatedMAC()
	must(t, err)
	return mac
}

func fileData(t *testing.T, c FileContent) []byte {
	t.Helper()
	return sellerfixture.FileData(t, seller.FileContent(c))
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

func (f *fixture) closureOf(t *testing.T, storeID ids.StoreID) closureRow {
	t.Helper()
	var r closureRow
	ctx := context.Background()
	must(t, f.db.Conn(ctx).QueryRow(ctx, closureRowSQL+" AND c.reopened_at IS NULL GROUP BY c.store_id, c.closed_at", storeID).Scan(&r.by, &r.measureID))
	return r
}

func (f *fixture) ownerClose(ctx context.Context, accountID ids.AccountID, storeID ids.StoreID) error {
	if _, err := f.seller.CloseCurrent(ctx, accountID); err != nil {
		return err
	}
	return f.db.InTx(ctx, func(ctx context.Context) error {
		_, err := f.seller.CloseIfClosing(ctx, storeID)
		return err
	})
}

func (f *fixture) violate(t *testing.T, storeID ids.StoreID, severity Severity, kind MeasureKind, endsAt *time.Time) Measure {
	t.Helper()
	r, err := f.module.CreateMeasure(context.Background(), CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(7), StoreID: storeID, Kind: kind, Statement: "商品頁宣稱有機但沒有認證", Note: "內部紀錄", EndsAt: endsAt,
		Violation: &ViolationBasis{Finding: &NewFinding{Category: policy.MisleadingInfo, Severity: severity}},
	})
	must(t, err)
	return r.Measure
}

func (f *fixture) riskSuspend(t *testing.T, storeID ids.StoreID) Measure {
	t.Helper()
	review := f.now.Add(7 * 24 * time.Hour)
	r, err := f.module.CreateMeasure(context.Background(), CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(7), StoreID: storeID, Kind: MeasureSuspension, Statement: "疑似詐欺", Note: "內部紀錄", ReviewBy: &review,
		Risk: &RiskBasis{Ground: seller.RiskFraud},
	})
	must(t, err)
	return r.Measure
}

func (f *fixture) endRisk(t *testing.T, m Measure) Measure {
	t.Helper()
	f.afterCreation(m)
	ended, err := f.module.EndMeasure(context.Background(), EndMeasureInput{Action: "test", MeasureID: m.ID, AdminID: idfixture.Admin(9), ExpectedVersion: m.Version})
	must(t, err)
	return ended
}

func (f *fixture) afterCreation(m Measure) {
	if !f.now.After(m.CreatedAt) {
		f.now = m.CreatedAt.Add(time.Microsecond)
	}
}

func (f *fixture) measureOf(t *testing.T, id ids.MeasureID) Measure {
	t.Helper()
	m, err := f.module.Measure(context.Background(), id)
	must(t, err)
	return m
}

func (f *fixture) suspend(t *testing.T, storeID ids.StoreID) Measure {
	return f.riskSuspend(t, storeID)
}

func (f *fixture) lift(ctx context.Context, m Measure) (Measure, error) {
	current, err := f.module.Measure(ctx, m.ID)
	if err != nil {
		return Measure{}, err
	}
	f.afterCreation(current)
	return f.module.EndMeasure(ctx, EndMeasureInput{Action: "test", MeasureID: m.ID, AdminID: idfixture.Admin(7), ExpectedVersion: current.Version})
}

func (f *fixture) isSuspended(t *testing.T, storeID ids.StoreID) bool {
	t.Helper()
	s, err := f.seller.Store(context.Background(), storeID)
	must(t, err)
	return s.Suspended()
}

func (f *fixture) wantViolates(t *testing.T, name, constraint, sql string, args ...any) {
	t.Helper()
	sellerfixture.WantViolates(t, f.db, name, constraint, sql, args...)
}

func invalidFields(t *testing.T, err error) []string {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindInvalidInput {
		t.Fatalf("要是 invalid_argument：%v", err)
	}
	var out []string
	for _, v := range ae.FieldViolations() {
		out = append(out, v.Field)
	}
	return out
}

func wantBlocked(t *testing.T, err error, sentence string) {
	t.Helper()
	wantKind(t, err, apperr.KindFailedPrecondition)
	if !strings.Contains(errsentence.Of(err), sentence) {
		t.Fatalf("訊息要是 %q：%v（%q）", sentence, err, errsentence.Of(err))
	}
}

func (f *fixture) everExposed(t *testing.T, storeID ids.StoreID) {
	t.Helper()
	_, err := f.db.Conn(context.Background()).Exec(context.Background(),
		"UPDATE seller.stores SET first_exposed_at = COALESCE(first_exposed_at, $2) WHERE store_id = $1", storeID, f.now)
	must(t, err)
}

func isDeadlock(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "40P01") || strings.Contains(err.Error(), "deadlock"))
}

func race(a, b func() error) (error, error) {
	var ea, eb error
	var wg sync.WaitGroup
	start := make(chan struct{})
	wg.Go(func() { <-start; ea = a() })
	wg.Go(func() { <-start; eb = b() })
	close(start)
	wg.Wait()
	return ea, eb
}

func (f *fixture) warningFrom(storeID ids.StoreID) CreateMeasureInput {
	return CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(7), StoreID: storeID, Kind: MeasureWarning, Statement: "y", Note: "x",
		Violation: &ViolationBasis{Finding: &NewFinding{Category: policy.Fraud, Severity: SeverityLow}},
	}
}

func storeReportWith(reporterBuyerID ids.BuyerID, storeID ids.StoreID, tokens ...string) SubmitInput {
	return SubmitInput{
		RequestID: new(uuid.New()), ReporterBuyerID: reporterBuyerID, Target: Target{Kind: TargetStore, StoreID: storeID},
		Category: policy.Fraud, Description: "附圖", EvidenceTokens: tokens,
	}
}
