//go:build integration

package moderation

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

const oneDay = 24 * time.Hour

func (f *fixture) riskMeasure(t *testing.T, storeID ids.StoreID, ends *time.Time) Measure {
	t.Helper()
	review := f.now.Add(7 * oneDay)
	r, err := f.module.CreateMeasure(context.Background(), CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(7), StoreID: storeID, Kind: MeasureSuspension, Statement: "疑似詐欺，請依通知補正", Note: "內部紀錄", ReviewBy: &review,
		EndsAt: ends, Risk: &RiskBasis{Ground: seller.RiskFraud},
	})
	must(t, err)
	return r.Measure
}

func (f *fixture) remediable(t *testing.T) (ids.AccountID, seller.Store, Measure) {
	t.Helper()
	accountID, s := f.open(t)
	return accountID, s, f.riskMeasure(t, s.StoreID, nil)
}

func (f *fixture) sellerView(t *testing.T, accountID ids.AccountID, id ids.MeasureID) Measure {
	t.Helper()
	m, err := f.module.AccountMeasure(context.Background(), accountID, id)
	must(t, err)
	return m
}

func (f *fixture) remediationInput(t *testing.T, accountID ids.AccountID, id ids.MeasureID, reason string, names ...string) RequestRemediationInput {
	t.Helper()
	return RequestRemediationInput{
		AccountID: accountID, MeasureID: id, ExpectedVersion: f.sellerView(t, accountID, id).SellerVersion(), Reason: reason,
		EvidenceTokens: f.evidence(t, media.Uploader{AccountID: accountID}, names...),
	}
}

func (f *fixture) remediate(t *testing.T, accountID ids.AccountID, id ids.MeasureID, reason string, names ...string) Measure {
	t.Helper()
	_, err := f.module.RequestRemediation(context.Background(), f.remediationInput(t, accountID, id, reason, names...))
	must(t, err)
	return f.measureOf(t, id)
}

func (f *fixture) decideRemediation(id ids.MeasureID, adminID ids.AdminID, outcome RequestState, reason string) (Measure, error) {
	current, err := f.module.Measure(context.Background(), id)
	if err != nil {
		return Measure{}, err
	}
	if outcome == RequestAccepted {
		f.afterCreation(current)
	}
	return f.module.DecideRemediation(context.Background(), DecideRemediationInput{Action: "test",
		MeasureID: id, AdminID: adminID, ExpectedVersion: current.Version, Outcome: outcome, Reason: reason,
	})
}

func (f *fixture) decideAppeal(t *testing.T, id ids.MeasureID, outcome RequestState, reason string) Measure {
	t.Helper()
	current := f.measureOf(t, id)
	m, err := decideMeasureAppeal(context.Background(), f.module, id, DecideAppealInput{Action: "test",
		AdminID: idfixture.Admin(9), ExpectedVersion: current.Version, Outcome: outcome, Reason: reason,
	})
	must(t, err)
	return m
}

func wantFailure(t *testing.T, label string, err error, kind apperr.Kind) {
	t.Helper()
	if apperr.KindOf(err) != kind {
		t.Fatalf("%s：err=%v，want kind %v", label, err, kind)
	}
}

func TestRequestRemediationSubmitsAPendingRequest(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	submitted := record[MeasureRequestSubmitted](f)
	accountID, _, m := f.remediable(t)
	before := f.sellerView(t, accountID, m.ID)
	if !before.CanRequestRemediation() || before.CanDecideRemediation() || len(remediationsOf(before)) != 0 || before.NextRemediationTime() != nil || before.RejectionCooldown() != 0 {
		t.Fatalf("RISK 生效中：可以補正、沒有紀錄、沒有冷卻：%+v", before)
	}

	in := f.remediationInput(t, accountID, m.ID, " 已改善並附上佐證 ", "r1", "r2")
	got, err := f.module.RequestRemediation(ctx, in)
	must(t, err)
	pending := got.PendingRemediation()
	if pending == nil || pending.Kind != RequestKindRemediation || pending.State != RequestPending || pending.Reason != "已改善並附上佐證" ||
		got.Appeal() != nil || got.CanRequestRemediation() || got.CanAppeal() || got.SellerVersion() != before.SellerVersion() {
		t.Fatalf("got=%+v", got)
	}
	admin := f.measureOf(t, m.ID)
	if admin.Version != m.Version+1 || !admin.CanDecideRemediation() || admin.CanEnd() || len(remediationsOf(admin)) != 1 ||
		len(remediationsOf(admin)[0].Evidence) != 2 || remediationsOf(admin)[0].Revision != 1 {
		t.Fatalf("admin=%+v", admin)
	}
	if events := submitted.all(); len(events) != 1 || events[0].Kind != RequestKindRemediation || events[0].RequestID != pending.ID || events[0].AccountID != accountID {
		t.Fatalf("submitted=%+v", events)
	}
	_, err = f.module.RequestRemediation(ctx, in)
	wantFailure(t, "重送", err, apperr.KindFailedPrecondition)
	if n := f.countRows(t, "SELECT count(*) FROM moderation.measure_requests WHERE measure_id = $1", m.ID); n != 1 {
		t.Fatalf("requests=%d", n)
	}
	if n := f.countRows(t, "SELECT count(*) FROM moderation.measure_request_evidence WHERE request_id = $1", pending.ID); n != 2 {
		t.Fatalf("evidence=%d", n)
	}
	f.assertMeasureInvariants(t)
}

func TestRequestRemediationValidatesItsInput(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, _, m := f.remediable(t)
	ok := f.remediationInput(t, accountID, m.ID, "已改善")
	for name, mutate := range map[string]func(*RequestRemediationInput){
		"沒有 etag":   func(in *RequestRemediationInput) { in.ExpectedVersion = 0 },
		"空白理由":      func(in *RequestRemediationInput) { in.Reason = "  " },
		"理由超過 2000": func(in *RequestRemediationInput) { in.Reason = strings.Repeat("字", 2001) },
		"六張佐證":      func(in *RequestRemediationInput) { in.EvidenceTokens = []string{"1", "2", "3", "4", "5", "6"} },
	} {
		in := ok
		mutate(&in)
		_, err := f.module.RequestRemediation(ctx, in)
		wantFailure(t, name, err, apperr.KindInvalidInput)
	}
	blank := ok
	blank.Reason = " "
	_, err := f.module.RequestRemediation(ctx, blank)
	var invalid *apperr.Error
	if !errors.As(err, &invalid) || !strings.Contains(errsentence.Of(invalid), "改善說明") || strings.Contains(errsentence.Of(invalid), "補正") {
		t.Fatalf("message=%v", err)
	}
	stranger := ok
	stranger.AccountID = f.account(t)
	_, err = f.module.RequestRemediation(ctx, stranger)
	wantFailure(t, "別人的措施", err, apperr.KindNotFound)
	stale := ok
	stale.ExpectedVersion = ok.ExpectedVersion + 1
	_, err = f.module.RequestRemediation(ctx, stale)
	wantFailure(t, "舊 etag", err, apperr.KindVersionConflict)
	if n := f.countRows(t, "SELECT count(*) FROM moderation.measure_requests"); n != 0 {
		t.Fatalf("被拒絕的請求不能留下：%d", n)
	}
}

func TestRemediationIsOnlyForRiskMeasures(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, _, v := f.appealable(t)
	seller := f.sellerView(t, accountID, v.ID)
	if seller.CanRequestRemediation() || seller.RejectionCooldown() != 0 {
		t.Fatalf("違規依據沒有補正：%+v", seller)
	}
	_, err := f.module.RequestRemediation(ctx, f.remediationInput(t, accountID, v.ID, "已改善"))
	wantFailure(t, "違規依據", err, apperr.KindFailedPrecondition)

	insert := `INSERT INTO moderation.measure_requests (id, measure_id, kind, state, reason, revision, submitted_at, basis)
		VALUES (uuidv7(), $1, $2, 'PENDING', 'x', 1, now(), $3)`
	constraint := func(err error) string {
		var pg *pgconn.PgError
		if errors.As(err, &pg) {
			return pg.ConstraintName
		}
		return ""
	}
	_, err = f.db.Conn(ctx).Exec(ctx, insert, v.ID, "REMEDIATION", "VIOLATION")
	if got := constraint(err); got != "measure_requests_remediation_basis_check" {
		t.Fatalf("違規依據的補正要被 CHECK 擋下：%v", err)
	}
	_, err = f.db.Conn(ctx).Exec(ctx, insert, v.ID, "REMEDIATION", "RISK")
	if got := constraint(err); got != "measure_requests_measure_basis_fkey" {
		t.Fatalf("謊報 basis 要被複合外鍵擋下：%v", err)
	}
	_, err = f.db.Conn(ctx).Exec(ctx, insert, v.ID, "APPEAL", "RISK")
	if got := constraint(err); got != "measure_requests_measure_basis_fkey" {
		t.Fatalf("申訴的 basis 也要跟著措施：%v", err)
	}
}

func TestOnePendingRequestPerMeasureAcrossKindsIsEnforcedByTheDatabase(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, _, m := f.remediable(t)
	insert := `INSERT INTO moderation.measure_requests (id, measure_id, kind, state, reason, revision, submitted_at, basis)
		VALUES (uuidv7(), $1, $2, 'PENDING', 'x', 1, now(), 'RISK')`
	first, err := f.db.Pool().Begin(ctx)
	must(t, err)
	defer func() { _ = first.Rollback(ctx) }()
	_, err = first.Exec(ctx, insert, m.ID, "APPEAL")
	must(t, err)
	errs := make(chan error, 2)
	for range 2 {
		go func() {
			tx, err := f.db.Pool().Begin(ctx)
			if err != nil {
				errs <- err
				return
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if _, err := tx.Exec(ctx, insert, m.ID, "REMEDIATION"); err != nil {
				errs <- err
				return
			}
			errs <- tx.Commit(ctx)
		}()
	}
	f.waitForLockWaiters(t, 2)
	must(t, first.Commit(ctx))
	for range 2 {
		var pg *pgconn.PgError
		if err := <-errs; !errors.As(err, &pg) || pg.ConstraintName != "measure_requests_one_pending" {
			t.Fatalf("同時的第二筆待處理請求要被 measure_requests_one_pending 擋下：%v", err)
		}
	}
	if n := f.countRows(t, "SELECT count(*) FROM moderation.measure_requests WHERE measure_id = $1 AND state = 'PENDING'", m.ID); n != 1 {
		t.Fatalf("pending=%d", n)
	}
}

func TestConcurrentRequestsOfMixedKindsLeaveExactlyOnePending(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s, m := f.remediable(t)
	remediation := f.remediationInput(t, accountID, m.ID, "已改善")
	appeal := SubmitAppealInput{AccountID: accountID, MeasureID: m.ID, ExpectedVersion: remediation.ExpectedVersion, Reason: "申訴"}
	holder, err := f.db.Pool().Begin(ctx)
	must(t, err)
	_, err = holder.Exec(ctx, "SELECT 1 FROM seller.stores WHERE store_id=$1 FOR UPDATE", s.StoreID)
	must(t, err)
	errs := make(chan error, 4)
	var wg sync.WaitGroup
	for i := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if i%2 == 0 {
				_, err := f.module.RequestRemediation(ctx, remediation)
				errs <- err
				return
			}
			_, err := f.module.SubmitAppeal(ctx, appeal)
			errs <- err
		}()
	}
	f.waitForLockWaiters(t, 4)
	must(t, holder.Rollback(ctx))
	wg.Wait()
	close(errs)
	succeeded := 0
	for err := range errs {
		if err == nil {
			succeeded++
			continue
		}
		wantFailure(t, "輸家", err, apperr.KindFailedPrecondition)
	}
	if succeeded != 1 {
		t.Fatalf("succeeded=%d", succeeded)
	}
	if n := f.countRows(t, "SELECT count(*) FROM moderation.measure_requests WHERE measure_id = $1 AND state = 'PENDING'", m.ID); n != 1 {
		t.Fatalf("pending=%d", n)
	}
}

func TestAcceptingARemediationEndsTheMeasureWithoutRevokingIt(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	ended := record[MeasureEnded](f)
	decided := record[MeasureRequestDecided](f)
	revoked := record[MeasureRevoked](f)
	unsuspended := record[seller.StoreUnsuspended](f)
	accountID, s, m := f.remediable(t)
	f.remediate(t, accountID, m.ID, "已改善")
	pending := f.measureOf(t, m.ID)
	if pending.CanEnd() {
		t.Fatal("補正待處理時 can_end 為假")
	}
	if _, err := f.module.EndMeasure(ctx, EndMeasureInput{Action: "test", MeasureID: m.ID, AdminID: idfixture.Admin(9), ExpectedVersion: pending.Version}); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("補正待處理時 End 要 failed_precondition：%v", err)
	}
	sellerBefore := f.sellerView(t, accountID, m.ID)
	f.now = f.now.Add(time.Hour)
	accepted, err := f.decideRemediation(m.ID, idfixture.Admin(11), RequestAccepted, "已確認改善")
	must(t, err)
	if accepted.Status != MeasureStatusEnforced || accepted.RevokedReason != nil || accepted.State != StateEnded || accepted.EndsAt == nil || !accepted.EndsAt.Equal(f.now) ||
		accepted.Statement != pending.Statement || accepted.Version != pending.Version+1 || accepted.CurrentRevision != pending.CurrentRevision+1 ||
		accepted.PendingRemediation() != nil || len(accepted.Findings) != 0 {
		t.Fatalf("accepted=%+v", accepted)
	}
	r := remediationsOf(accepted)[0]
	if r.State != RequestAccepted || *r.DecisionReason != "已確認改善" || r.Decider == nil || *r.Decider.AdminID != idfixture.Admin(11) || r.CloseCause != nil || r.Revision != 1 {
		t.Fatalf("request=%+v", r)
	}
	last := accepted.Revisions[len(accepted.Revisions)-1]
	if last.Author.AdminID == nil || *last.Author.AdminID != idfixture.Admin(11) || last.Statement != pending.Statement || last.EndsAt == nil || !last.EndsAt.Equal(f.now) || last.Revision != accepted.CurrentRevision {
		t.Fatalf("revision=%+v", last)
	}
	sellerAfter := f.sellerView(t, accountID, m.ID)
	if sellerAfter.SellerVersion() == sellerBefore.SellerVersion() || sellerAfter.State != StateEnded || !sellerAfter.CanAppeal() || sellerAfter.CanRequestRemediation() || sellerAfter.CanDecideRemediation() {
		t.Fatalf("賣家：etag 變、已結束、仍可申訴：%+v", sellerAfter)
	}
	if f.isSuspended(t, s.StoreID) || len(unsuspended.all()) != 1 {
		t.Fatalf("效果解除：suspended=%v events=%+v", f.isSuspended(t, s.StoreID), unsuspended.all())
	}
	if got := ended.all(); len(got) != 1 || got[0].MeasureID != m.ID || got[0].AccountID != accountID || got[0].RequestID != r.ID {
		t.Fatalf("ended=%+v", got)
	}
	if got := decided.all(); len(got) != 1 || got[0].Kind != RequestKindRemediation || got[0].Outcome != RequestAccepted || got[0].RequestID != r.ID {
		t.Fatalf("decided=%+v", got)
	}
	if len(revoked.all()) != 0 {
		t.Fatal("接受補正不是撤銷，不發 MeasureRevoked")
	}
	appealed := f.appeal(t, accountID, sellerAfter, "對已結束的措施仍可申訴")
	if appealed.Appeal() == nil {
		t.Fatal("接受補正後仍可申訴")
	}
	f.assertMeasureInvariants(t)
}

func TestRejectingARemediationChangesOnlyTheAdminEtagAndAllowsAnotherRemediation(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	decided := record[MeasureRequestDecided](f)
	ended := record[MeasureEnded](f)
	accountID, _, m := f.remediable(t)
	f.remediate(t, accountID, m.ID, "第一次")
	pending := f.measureOf(t, m.ID)
	sellerBefore := f.sellerView(t, accountID, m.ID)
	f.now = f.now.Add(time.Hour)
	rejected, err := f.decideRemediation(m.ID, idfixture.Admin(11), RequestRejected, "佐證不足")
	must(t, err)
	if rejected.Version != pending.Version+1 || rejected.CurrentRevision != pending.CurrentRevision || rejected.State != StateActive || rejected.EndsAt != nil ||
		remediationsOf(rejected)[0].State != RequestRejected || len(ended.all()) != 0 {
		t.Fatalf("rejected=%+v", rejected)
	}
	if got := f.sellerView(t, accountID, m.ID); got.SellerVersion() != sellerBefore.SellerVersion() || !got.CanRequestRemediation() || got.NextRemediationTime() != nil {
		t.Fatalf("賣家 etag 不變、可以再補正：%+v", got)
	}
	f.remediate(t, accountID, m.ID, "第二次")
	view := f.sellerView(t, accountID, m.ID)
	if got := remediationsOf(view); len(got) != 2 || got[0].Reason != "第二次" || got[0].State != RequestPending || got[1].Reason != "第一次" || *got[1].DecisionReason != "佐證不足" {
		t.Fatalf("新到舊：%+v", got)
	}
	if got := decided.all(); len(got) != 1 || got[0].Kind != RequestKindRemediation || got[0].Outcome != RequestRejected {
		t.Fatalf("decided=%+v", got)
	}
}

func TestDecideRemediationRules(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, _, m := f.remediable(t)
	admin := f.measureOf(t, m.ID)
	_, err := f.module.DecideRemediation(ctx, DecideRemediationInput{Action: "test", MeasureID: m.ID, AdminID: idfixture.Admin(9), ExpectedVersion: admin.Version, Outcome: RequestRejected, Reason: "x"})
	wantFailure(t, "沒有待處理的補正", err, apperr.KindFailedPrecondition)
	f.remediate(t, accountID, m.ID, "已改善")
	admin = f.measureOf(t, m.ID)
	for name, in := range map[string]DecideRemediationInput{
		"沒有 etag":    {Action: "test", MeasureID: m.ID, AdminID: idfixture.Admin(9), Outcome: RequestRejected, Reason: "x"},
		"沒有理由":       {Action: "test", MeasureID: m.ID, AdminID: idfixture.Admin(9), ExpectedVersion: admin.Version, Outcome: RequestAccepted},
		"裁定是待處理":     {Action: "test", MeasureID: m.ID, AdminID: idfixture.Admin(9), ExpectedVersion: admin.Version, Outcome: RequestPending, Reason: "x"},
		"裁定是 CLOSED": {Action: "test", MeasureID: m.ID, AdminID: idfixture.Admin(9), ExpectedVersion: admin.Version, Outcome: RequestClosed, Reason: "x"},
		"沒有裁定":       {Action: "test", MeasureID: m.ID, AdminID: idfixture.Admin(9), ExpectedVersion: admin.Version, Reason: "x"},
		"沒有管理員":      {Action: "test", MeasureID: m.ID, ExpectedVersion: admin.Version, Outcome: RequestRejected, Reason: "x"},
	} {
		_, err := f.module.DecideRemediation(ctx, in)
		wantFailure(t, name, err, apperr.KindInvalidInput)
	}
	_, err = f.module.DecideRemediation(ctx, DecideRemediationInput{Action: "test", MeasureID: m.ID, AdminID: idfixture.Admin(9), ExpectedVersion: admin.Version + 1, Outcome: RequestRejected, Reason: "x"})
	wantFailure(t, "舊 etag", err, apperr.KindVersionConflict)
	_, err = f.decideRemediation(m.ID, idfixture.Admin(9), RequestRejected, "佐證不足")
	must(t, err)
	_, err = f.module.DecideRemediation(ctx, DecideRemediationInput{Action: "test", MeasureID: m.ID, AdminID: idfixture.Admin(9), ExpectedVersion: admin.Version, Outcome: RequestRejected, Reason: "佐證不足"})
	wantFailure(t, "重送", err, apperr.KindVersionConflict)
	_, err = f.module.DecideRemediation(ctx, DecideRemediationInput{Action: "test", MeasureID: ids.New[ids.MeasureID](uuid.NewV7), AdminID: idfixture.Admin(9), ExpectedVersion: 1, Outcome: RequestRejected, Reason: "x"})
	wantFailure(t, "不存在", err, apperr.KindNotFound)
}

func TestRevokingAMeasureClosesAPendingRemediationAsRevoked(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	closed := record[MeasureRequestClosed](f)
	accountID, _, m := f.remediable(t)
	f.remediate(t, accountID, m.ID, "已改善")
	admin := f.measureOf(t, m.ID)
	if !admin.CanRevoke() {
		t.Fatal("待處理的補正不擋撤銷")
	}
	revoked, err := f.module.RevokeMeasure(ctx, RevokeMeasureInput{Action: "test", MeasureID: m.ID, ExpectedVersion: admin.Version, AdminID: idfixture.Admin(12), Reason: RevokeAdminCorrection})
	must(t, err)
	r := remediationsOf(revoked)[0]
	if r.State != RequestClosed || r.CloseCause == nil || *r.CloseCause != CloseCauseRevoked || r.Decider == nil || r.Decider.AdminID == nil || *r.Decider.AdminID != idfixture.Admin(12) || r.DecisionReason != nil {
		t.Fatalf("request=%+v", r)
	}
	if got := closed.all(); len(got) != 1 || got[0].Kind != RequestKindRemediation || got[0].Cause != CloseCauseRevoked || got[0].RequestID != r.ID || got[0].AccountID != accountID {
		t.Fatalf("closed=%+v", got)
	}
	f.assertMeasureInvariants(t)
}

func TestPendingRemediationFreezesAggravationButNotShortening(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	closed := record[MeasureRequestClosed](f)
	accountID, s := f.open(t)
	m := f.riskMeasure(t, s.StoreID, ptr(f.now.Add(30*oneDay)))
	f.remediate(t, accountID, m.ID, "已改善")
	admin := f.measureOf(t, m.ID)
	_, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: m.ID, AdminID: idfixture.Admin(9), ExpectedVersion: admin.Version, ChangeEndsAt: true, EndsAt: ptr(f.now.Add(40 * oneDay))})
	wantFailure(t, "延長", err, apperr.KindFailedPrecondition)
	_, err = f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: m.ID, AdminID: idfixture.Admin(9), ExpectedVersion: admin.Version, Statement: ptr("加重的理由")})
	wantFailure(t, "改理由", err, apperr.KindFailedPrecondition)

	short := f.now.Add(2 * time.Hour)
	shortened, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: m.ID, AdminID: idfixture.Admin(9), ExpectedVersion: admin.Version, ChangeEndsAt: true, EndsAt: &short})
	must(t, err)
	if shortened.PendingRemediation() == nil || len(closed.all()) != 0 {
		t.Fatalf("縮短當下補正仍待處理：%+v", shortened.Requests)
	}
	f.now = f.now.Add(3 * time.Hour)
	must(t, f.seller.ExpireMeasure(ctx, m.ID, short))
	got := f.measureOf(t, m.ID)
	r := remediationsOf(got)[0]
	if got.State != StateEnded || r.State != RequestClosed || r.CloseCause == nil || *r.CloseCause != CloseCauseEnded || r.Decider == nil || r.Decider.SystemCause == nil || *r.Decider.SystemCause != MeasureSystemCauseMeasureEnded || r.DecidedAt == nil ||
		!r.DecidedAt.Equal(short) || got.Version != shortened.Version || len(closed.all()) != 0 {
		t.Fatalf("got=%+v", got)
	}
	must(t, f.module.Sanctions().NotifyMeasureEnd(ctx, m.ID, short))
	after := f.measureOf(t, m.ID)
	if after.Version != shortened.Version+1 || !slices.EqualFunc(remediationsOf(after), remediationsOf(got), func(a, b MeasureRequest) bool {
		return a.State == b.State && a.DecidedAt.Equal(*b.DecidedAt) && *a.CloseCause == *b.CloseCause
	}) {
		t.Fatalf("after=%+v", after)
	}
	if c := f.countRows(t, "SELECT count(*) FROM moderation.measure_requests WHERE measure_id = $1 AND state = 'CLOSED' AND close_cause = 'ENDED' AND decided_at = $2", m.ID, short); c != 1 {
		t.Fatalf("儲存值要寫成 CLOSED、結案時間是措施的結束時間：%d", c)
	}
	if evs := closed.all(); len(evs) != 1 || evs[0].Cause != CloseCauseEnded || evs[0].Kind != RequestKindRemediation || evs[0].AccountID != accountID {
		t.Fatalf("closed=%+v", evs)
	}
	must(t, f.seller.ExpireMeasure(ctx, m.ID, short))
	must(t, f.module.Sanctions().NotifyMeasureEnd(ctx, m.ID, short))
	if len(closed.all()) != 1 {
		t.Fatal("重跑不得再發 MeasureRequestClosed")
	}
	f.assertMeasureInvariants(t)
}

func TestTheEndNoticeClosesAPendingRemediationOfTheExpiredMeasure(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	closed := record[MeasureRequestClosed](f)
	accountID, s := f.open(t)
	short := f.now.Add(2 * time.Hour)
	m := f.riskMeasure(t, s.StoreID, &short)
	f.remediate(t, accountID, m.ID, "已改善")
	f.now = f.now.Add(3 * time.Hour)
	before, sellerBefore := f.measureOf(t, m.ID), f.sellerView(t, accountID, m.ID)
	closedBefore := remediationsOf(before)[0]
	if before.Requests[0].State != RequestPending || closedBefore.State != RequestClosed || len(closed.all()) != 0 {
		t.Fatalf("前提：儲存值是 PENDING、輸出已是 CLOSED：%+v", before.Requests)
	}
	must(t, f.module.Sanctions().NotifyMeasureEnd(ctx, m.ID, short))
	after, sellerAfter := f.measureOf(t, m.ID), f.sellerView(t, accountID, m.ID)
	if after.Requests[0].State != RequestClosed || len(closed.all()) != 1 || after.Version != before.Version+1 || sellerAfter.SellerVersion() != sellerBefore.SellerVersion() {
		t.Fatalf("after=%+v closed=%+v", after.Requests, closed.all())
	}
	if got := remediationsOf(after)[0]; got.State != closedBefore.State || !got.DecidedAt.Equal(*closedBefore.DecidedAt) || *got.CloseCause != *closedBefore.CloseCause ||
		got.Decider == nil || got.Decider.SystemCause == nil || *got.Decider.SystemCause != MeasureSystemCauseMeasureEnded || got.DecisionReason != nil {
		t.Fatalf("收斂前後的輸出要相同：before=%+v after=%+v", closedBefore, got)
	}
	if !slices.Equal(sellerAfter.RemediationUnavailableReasons(), sellerBefore.RemediationUnavailableReasons()) || sellerAfter.CanAppeal() != sellerBefore.CanAppeal() {
		t.Fatalf("賣家的 can_* 與原因收斂前後相同：before=%+v after=%+v", sellerBefore, sellerAfter)
	}
}

func TestAnEndedMeasureWithAStaleRemediationStillAllowsAnAppeal(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	closed := record[MeasureRequestClosed](f)
	submitted := record[MeasureRequestSubmitted](f)
	accountID, s := f.open(t)
	short := f.now.Add(2 * time.Hour)
	m := f.riskMeasure(t, s.StoreID, &short)
	f.remediate(t, accountID, m.ID, "已改善")
	f.now = f.now.Add(3 * time.Hour)

	seller := f.sellerView(t, accountID, m.ID)
	admin := f.measureOf(t, m.ID)
	if seller.State != StateEnded || !seller.CanAppeal() || seller.CanRequestRemediation() || admin.CanDecideRemediation() || admin.PendingRemediation() != nil ||
		admin.MootRemediation() == nil || remediationsOf(seller)[0].State != RequestClosed || remediationsOf(admin)[0].State != RequestClosed ||
		!slices.Equal(seller.RemediationUnavailableReasons(), []RemediationUnavailableReason{ReasonNotActive}) {
		t.Fatalf("儲存值仍是 PENDING，但對外已是 CLOSED、賣家可申訴：seller=%+v", seller)
	}
	_, err := f.module.DecideRemediation(ctx, DecideRemediationInput{Action: "test", MeasureID: m.ID, AdminID: idfixture.Admin(9), ExpectedVersion: admin.Version, Outcome: RequestAccepted, Reason: "x"})
	wantFailure(t, "已結束的措施不能裁定補正", err, apperr.KindFailedPrecondition)
	_, err = f.module.RequestRemediation(ctx, f.remediationInput(t, accountID, m.ID, "再來一次"))
	wantFailure(t, "已結束的措施不能補正", err, apperr.KindFailedPrecondition)

	appealed, err := f.module.SubmitAppeal(ctx, SubmitAppealInput{AccountID: accountID, MeasureID: m.ID, ExpectedVersion: seller.SellerVersion(), Reason: "措施結束後仍要申訴"})
	must(t, err)
	if appealed.Appeal() == nil || appealed.Appeal().State != RequestPending {
		t.Fatalf("appealed=%+v", appealed)
	}
	r := remediationsOf(f.measureOf(t, m.ID))[0]
	if r.State != RequestClosed || r.CloseCause == nil || *r.CloseCause != CloseCauseEnded || r.Decider == nil || r.Decider.SystemCause == nil || *r.Decider.SystemCause != MeasureSystemCauseMeasureEnded {
		t.Fatalf("補正要以 CLOSED（ENDED）結案：%+v", r)
	}
	if got := closed.all(); len(got) != 1 || got[0].Kind != RequestKindRemediation || got[0].Cause != CloseCauseEnded {
		t.Fatalf("closed=%+v", got)
	}
	if !r.DecidedAt.Equal(short) || f.measureOf(t, m.ID).MootRemediation() != nil {
		t.Fatalf("結案時間是措施的結束時間、儲存值已寫回：%+v", r)
	}
	if got := submitted.all(); len(got) != 2 || got[1].Kind != RequestKindAppeal {
		t.Fatalf("submitted=%+v", got)
	}
	f.assertMeasureInvariants(t)
}

func TestRemediationCooldownTable(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, _, m := f.remediable(t)
	reject := func(label string) {
		t.Helper()
		f.now = f.now.Add(time.Minute)
		_, err := f.decideRemediation(m.ID, idfixture.Admin(9), RequestRejected, label)
		must(t, err)
	}
	check := func(n int, wantNext, wantWarning time.Duration) {
		t.Helper()
		v := f.sellerView(t, accountID, m.ID)
		var decidedAt time.Time
		for _, r := range f.measureOf(t, m.ID).Requests {
			if r.State == RequestRejected && r.DecidedAt.After(decidedAt) {
				decidedAt = *r.DecidedAt
			}
		}
		switch {
		case wantNext == 0 && (v.NextRemediationTime() != nil || !v.CanRequestRemediation()):
			t.Fatalf("n=%d：不在冷卻中：%+v", n, v.NextRemediationTime())
		case wantNext != 0 && (v.NextRemediationTime() == nil || !v.NextRemediationTime().Equal(decidedAt.Add(wantNext)) || v.CanRequestRemediation()):
			t.Fatalf("n=%d：next=%v want=%s", n, v.NextRemediationTime(), decidedAt.Add(wantNext))
		}
		if got := v.RejectionCooldown(); got != wantWarning {
			t.Fatalf("n=%d：RejectionCooldown=%s want=%s", n, got, wantWarning)
		}
		if wantNext != 0 {
			_, err := f.module.RequestRemediation(ctx, f.remediationInput(t, accountID, m.ID, "冷卻中"))
			wantFailure(t, "冷卻中", err, apperr.KindFailedPrecondition)
		}
	}
	check(0, 0, 0)

	f.now = f.now.Add(time.Minute)
	f.remediate(t, accountID, m.ID, "補正一")
	reject("不足")
	check(1, 0, 0)

	f.appeal(t, accountID, f.sellerView(t, accountID, m.ID), "申訴")
	f.now = f.now.Add(time.Minute)
	f.decideAppeal(t, m.ID, RequestRejected, "不成立")
	check(2, 0, 7*oneDay)

	for range 2 {
		_, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO moderation.measure_requests (id, measure_id, kind, state, reason, revision, submitted_at, decided_at, close_cause, basis)
			VALUES (uuidv7(), $1, 'REMEDIATION', 'CLOSED', 'x', 1, $2, $2, 'ENDED', 'RISK')`, m.ID, f.now)
		must(t, err)
	}
	check(2, 0, 7*oneDay)

	f.now = f.now.Add(time.Minute)
	f.remediate(t, accountID, m.ID, "補正二")
	reject("仍不足")
	check(3, 7*oneDay, 14*oneDay)

	for n, step := range []struct{ next, warning time.Duration }{{14 * oneDay, 28 * oneDay}, {28 * oneDay, 28 * oneDay}, {28 * oneDay, 28 * oneDay}} {
		f.now = *f.sellerView(t, accountID, m.ID).NextRemediationTime()
		f.remediate(t, accountID, m.ID, "冷卻後再提出")
		reject("還是不足")
		check(4+n, step.next, step.warning)
	}

	next := f.sellerView(t, accountID, m.ID).NextRemediationTime()
	f.now = next.Add(-time.Microsecond)
	if f.sellerView(t, accountID, m.ID).CanRequestRemediation() {
		t.Fatal("冷卻結束前一微秒仍在冷卻中")
	}
	f.now = *next
	if !f.sellerView(t, accountID, m.ID).CanRequestRemediation() {
		t.Fatal("冷卻結束的那一刻可以再提出")
	}
	f.assertMeasureInvariants(t)
}

func TestAdminReadLoadsEveryRequestsEvidence(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	accountID, _, m := f.remediable(t)
	f.remediate(t, accountID, m.ID, "一", "a1")
	f.now = f.now.Add(time.Minute)
	_, err := f.decideRemediation(m.ID, idfixture.Admin(9), RequestRejected, "不足")
	must(t, err)
	f.remediate(t, accountID, m.ID, "二", "b1", "b2", "b3")
	f.now = f.now.Add(time.Minute)
	_, err = f.decideRemediation(m.ID, idfixture.Admin(9), RequestRejected, "不足")
	must(t, err)
	f.appeal(t, accountID, f.sellerView(t, accountID, m.ID), "申訴", "c1", "c2")
	got := f.measureOf(t, m.ID)
	counts := map[string]int{}
	for _, r := range got.Requests {
		counts[r.Reason] = len(r.Evidence)
		if r.Evidence == nil {
			t.Fatalf("佐證不得是 nil（空的是空陣列）：%+v", r)
		}
	}
	if counts["一"] != 1 || counts["二"] != 3 || counts["申訴"] != 2 || len(got.Requests) != 3 {
		t.Fatalf("counts=%v", counts)
	}
}

func TestListMeasuresByRequestState(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	mk := func() (ids.AccountID, Measure) {
		f.now = f.now.Add(time.Minute)
		accountID, s := f.open(t)
		return accountID, f.riskMeasure(t, s.StoreID, nil)
	}
	aAcc, a := mk()
	bAcc, b := mk()
	cAcc, c := mk()
	mk()
	f.now = f.now.Add(time.Minute)
	f.remediate(t, aAcc, a.ID, "a1")
	f.now = f.now.Add(time.Minute)
	_, err := f.decideRemediation(a.ID, idfixture.Admin(9), RequestRejected, "不足")
	must(t, err)
	f.remediate(t, cAcc, c.ID, "c1")
	_, err = f.decideRemediation(c.ID, idfixture.Admin(9), RequestRejected, "不足")
	must(t, err)
	f.now = f.now.Add(time.Minute)
	f.remediate(t, aAcc, a.ID, "a2")
	f.now = f.now.Add(time.Minute)
	f.remediate(t, bAcc, b.ID, "b1")

	list := func(in AdminMeasureListInput) []ids.MeasureID {
		t.Helper()
		in.PageSize = 50
		page, err := f.module.AdminMeasures(ctx, in)
		must(t, err)
		list := make([]ids.MeasureID, len(page.Items))
		for i, m := range page.Items {
			list[i] = m.ID
		}
		return list
	}
	same := func(label string, got, want []ids.MeasureID) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s：got=%v want=%v", label, got, want)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("%s：got=%v want=%v", label, got, want)
			}
		}
	}
	pending, rejected, accepted, closed := RequestPending, RequestRejected, RequestAccepted, RequestClosed
	remediation, appealKind := RequestKindRemediation, RequestKindAppeal
	same("PENDING 收件匣：依請求提出時間舊到新", list(AdminMeasureListInput{RequestState: &pending}), []ids.MeasureID{a.ID, b.ID})
	same("REJECTED 集合", list(AdminMeasureListInput{RequestState: &rejected}), []ids.MeasureID{c.ID, a.ID})
	same("ACCEPTED", list(AdminMeasureListInput{RequestState: &accepted}), nil)
	same("CLOSED", list(AdminMeasureListInput{RequestState: &closed}), nil)
	same("只有種類：補正", list(AdminMeasureListInput{RequestKind: &remediation}), []ids.MeasureID{c.ID, b.ID, a.ID})
	same("只有種類：申訴", list(AdminMeasureListInput{RequestKind: &appealKind}), nil)
	same("PENDING 與店家篩選合用", list(AdminMeasureListInput{RequestState: &pending, AccountID: bAcc}), []ids.MeasureID{b.ID})

	_, err = f.decideRemediation(b.ID, idfixture.Admin(9), RequestRejected, "不足")
	must(t, err)
	f.now = f.now.Add(time.Minute)
	f.appeal(t, bAcc, f.sellerView(t, bAcc, b.ID), "b 申訴")
	same("兩種請求同一個收件匣", list(AdminMeasureListInput{RequestState: &pending}), []ids.MeasureID{a.ID, b.ID})
	same("收件匣只看補正", list(AdminMeasureListInput{RequestState: &pending, RequestKind: &remediation}), []ids.MeasureID{a.ID})
	same("收件匣只看申訴", list(AdminMeasureListInput{RequestState: &pending, RequestKind: &appealKind}), []ids.MeasureID{b.ID})
	same("種類加狀態是同一筆請求：b 的補正被駁回", list(AdminMeasureListInput{RequestState: &rejected, RequestKind: &remediation}), []ids.MeasureID{c.ID, b.ID, a.ID})
	same("種類加狀態是同一筆請求：b 沒有被駁回的申訴", list(AdminMeasureListInput{RequestState: &rejected, RequestKind: &appealKind}), nil)

	f.now = f.now.Add(8 * oneDay)
	due := list(AdminMeasureListInput{ReviewDue: true, RequestState: &pending, RequestKind: &remediation})
	same("review_due 加 request_state=PENDING", due, []ids.MeasureID{a.ID})

	bad := RequestState("WITHDRAWN")
	_, err = f.module.AdminMeasures(ctx, AdminMeasureListInput{RequestState: &bad, PageSize: 10})
	wantFailure(t, "不認得的狀態", err, apperr.KindInvalidInput)
	badKind := RequestKind("WITHDRAWAL")
	_, err = f.module.AdminMeasures(ctx, AdminMeasureListInput{RequestKind: &badKind, PageSize: 10})
	wantFailure(t, "不認得的種類", err, apperr.KindInvalidInput)
}

func TestListMeasuresByRequestStateAgreesWithEffectiveRequest(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	mk := func(end *time.Time) (ids.AccountID, Measure) {
		f.now = f.now.Add(time.Minute)
		accountID, s := f.open(t)
		return accountID, f.riskMeasure(t, s.StoreID, end)
	}
	short := f.now.Add(2 * time.Hour)
	mootAcc, moot := mk(&short)
	f.remediate(t, mootAcc, moot.ID, "失去標的")
	endedAcc, endedWithAppeal := mk(&short)
	f.now = f.now.Add(3 * time.Hour)
	f.appeal(t, endedAcc, f.sellerView(t, endedAcc, endedWithAppeal.ID), "已結束措施上的申訴")
	activeAcc, activePending := mk(nil)
	f.remediate(t, activeAcc, activePending.ID, "生效中待處理")
	rejectedAcc, rejectedOne := mk(nil)
	f.remediate(t, rejectedAcc, rejectedOne.ID, "會被駁回")
	_, err := f.decideRemediation(rejectedOne.ID, idfixture.Admin(9), RequestRejected, "不足")
	must(t, err)
	acceptedAcc, acceptedOne := mk(nil)
	f.remediate(t, acceptedAcc, acceptedOne.ID, "會被接受")
	_, err = f.decideRemediation(acceptedOne.ID, idfixture.Admin(9), RequestAccepted, "已改善")
	must(t, err)
	appealAcc, appealed := mk(nil)
	f.appeal(t, appealAcc, f.sellerView(t, appealAcc, appealed.ID), "申訴")
	mk(nil)

	check := func(phase string) {
		t.Helper()
		all, err := f.module.AdminMeasures(ctx, AdminMeasureListInput{PageSize: 100})
		must(t, err)
		if len(all.Items) != 7 {
			t.Fatalf("%s：資料集 %d 筆", phase, len(all.Items))
		}
		states := []RequestState{"", RequestPending, RequestAccepted, RequestRejected, RequestClosed}
		kinds := []RequestKind{"", RequestKindAppeal, RequestKindRemediation}
		for _, st := range states {
			for _, kd := range kinds {
				want := map[ids.MeasureID]bool{}
				for _, m := range all.Items {
					for _, r := range m.EffectiveRequests() {
						if (st == "" || r.State == st) && (kd == "" || r.Kind == kd) {
							want[m.ID] = true
						}
					}
				}
				if st == "" && kd == "" {
					for _, m := range all.Items {
						want[m.ID] = true
					}
				}
				in := AdminMeasureListInput{PageSize: 100}
				if st != "" {
					in.RequestState = &st
				}
				if kd != "" {
					in.RequestKind = &kd
				}
				page, err := f.module.AdminMeasures(ctx, in)
				must(t, err)
				got := map[ids.MeasureID]bool{}
				for _, m := range page.Items {
					got[m.ID] = true
				}
				if len(got) != len(page.Items) || !maps.Equal(got, want) {
					t.Errorf("%s：state=%q kind=%q 篩選 %d 筆，推導 %d 筆", phase, st, kd, len(got), len(want))
				}
			}
		}
		pending, closed := RequestPending, RequestClosed
		inbox, err := f.module.AdminMeasures(ctx, AdminMeasureListInput{RequestState: &pending, PageSize: 100})
		must(t, err)
		closedList, err := f.module.AdminMeasures(ctx, AdminMeasureListInput{RequestState: &closed, PageSize: 100})
		must(t, err)
		contains := func(page MeasurePage, id ids.MeasureID) bool {
			return slices.ContainsFunc(page.Items, func(m Measure) bool { return m.ID == id })
		}
		if contains(inbox, moot.ID) || !contains(closedList, moot.ID) || !contains(inbox, activePending.ID) || !contains(inbox, appealed.ID) || contains(closedList, activePending.ID) {
			t.Errorf("%s：失去標的的補正不在收件匣、在 CLOSED；生效中的補正與申訴在收件匣", phase)
		}
	}
	check("到期通知之前（儲存值仍是 PENDING）")
	if n := f.countRows(t, "SELECT count(*) FROM moderation.measure_requests WHERE state = 'PENDING' AND kind = 'REMEDIATION' AND measure_id = $1", moot.ID); n != 1 {
		t.Fatalf("前提：儲存值仍是 PENDING：%d", n)
	}
	must(t, f.module.Sanctions().NotifyMeasureEnd(ctx, moot.ID, short))
	check("到期通知之後")
	f.assertMeasureInvariants(t)
}

func TestPendingRemediationInboxPaginatesOldestFirst(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	var want []ids.MeasureID
	for i := range 5 {
		f.now = f.now.Add(time.Minute)
		accountID, _, m := f.remediable(t)
		f.now = f.now.Add(time.Minute)
		f.remediate(t, accountID, m.ID, "補正"+string(rune('a'+i)))
		want = append(want, m.ID)
	}
	pending := RequestPending
	var got []ids.MeasureID
	var after = AdminMeasureListInput{}.After
	pages := 0
	for {
		in := AdminMeasureListInput{RequestState: &pending, PageSize: 2}
		if after != nil {
			in.After = after
		}
		page, err := f.module.AdminMeasures(ctx, in)
		must(t, err)
		pages++
		for _, m := range page.Items {
			got = append(got, m.ID)
		}
		if page.Next == nil {
			break
		}
		if len(page.Items) != 2 {
			t.Fatalf("還有下一頁的一頁必須是滿的：%d", len(page.Items))
		}
		after = page.Next
	}
	if pages != 3 || len(got) != len(want) {
		t.Fatalf("pages=%d got=%v want=%v", pages, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("順序或內容不符 got=%v want=%v", got, want)
		}
	}
}

func TestTheEndNoticeClosesARemediationOfAShortenedMeasure(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	closed := record[MeasureRequestClosed](f)
	accountID, s := f.open(t)
	m := f.riskMeasure(t, s.StoreID, nil)
	f.remediate(t, accountID, m.ID, "已改善")
	short := f.now.Add(2 * time.Hour)
	_, err := f.module.UpdateMeasure(ctx, UpdateMeasureInput{Action: "test", MeasureID: m.ID, ExpectedVersion: f.measureOf(t, m.ID).Version, AdminID: idfixture.Admin(12), ChangeEndsAt: true, EndsAt: &short})
	must(t, err)
	f.now = short
	must(t, f.module.Sanctions().NotifyMeasureEnd(ctx, m.ID, short))
	must(t, f.module.Sanctions().NotifyMeasureEnd(ctx, m.ID, short))
	if r := f.measureOf(t, m.ID).Requests[0]; r.State != RequestClosed || r.CloseCause == nil || *r.CloseCause != CloseCauseEnded {
		t.Fatalf("request=%+v", r)
	}
	if evs := closed.all(); len(evs) != 1 || evs[0].MeasureID != m.ID || evs[0].Cause != CloseCauseEnded {
		t.Fatalf("closed=%+v", evs)
	}
	f.assertMeasureInvariants(t)
}

func TestTheEndNoticeLeavesAPendingAppealOpen(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	closed := record[MeasureRequestClosed](f)
	accountID, s := f.open(t)
	short := f.now.Add(2 * time.Hour)
	m := f.riskMeasure(t, s.StoreID, &short)
	_, err := f.module.SubmitAppeal(ctx, SubmitAppealInput{AccountID: accountID, MeasureID: m.ID, ExpectedVersion: f.sellerView(t, accountID, m.ID).SellerVersion(), Reason: "申訴"})
	must(t, err)
	f.now = short
	must(t, f.module.Sanctions().NotifyMeasureEnd(ctx, m.ID, short))
	if r := f.measureOf(t, m.ID).Requests[0]; r.State != RequestPending || len(closed.all()) != 0 {
		t.Fatalf("已結束措施的申覆仍要裁定：%+v closed=%+v", r, closed.all())
	}
	f.assertMeasureInvariants(t)
}

func TestAFailedRequestCloseRollsBackTheEndNotice(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	ended := record[MeasureEnded](f)
	accountID, s := f.open(t)
	short := f.now.Add(2 * time.Hour)
	m := f.riskMeasure(t, s.StoreID, &short)
	f.remediate(t, accountID, m.ID, "已改善")
	f.now = short
	failing := true
	events.Subscribe(f.bus, func(context.Context, MeasureRequestClosed) error {
		if failing {
			return errors.New("boom")
		}
		return nil
	})
	err := f.module.Sanctions().NotifyMeasureEnd(ctx, m.ID, short)
	if err == nil || !strings.Contains(err.Error(), "boom") || f.measureOf(t, m.ID).MootRemediation() == nil || len(ended.all()) != 0 {
		t.Fatalf("結案失敗要整筆回滾：err=%v ended=%+v", err, ended.all())
	}
	failing = false
	must(t, f.module.Sanctions().NotifyMeasureEnd(ctx, m.ID, short))
	if f.measureOf(t, m.ID).MootRemediation() != nil || len(ended.all()) != 1 {
		t.Fatalf("重跑後補完：ended=%+v", ended.all())
	}
	f.assertMeasureInvariants(t)
}

func TestSubmitAppealFailureMessagesNameTheRealReason(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, _, m := f.remediable(t)
	f.remediate(t, accountID, m.ID, "已改善")
	_, err := f.module.SubmitAppeal(ctx, SubmitAppealInput{AccountID: accountID, MeasureID: m.ID, ExpectedVersion: f.sellerView(t, accountID, m.ID).SellerVersion(), Reason: "申訴"})
	wantFailure(t, "補正待處理時不能申訴", err, apperr.KindFailedPrecondition)
	var e *apperr.Error
	if !errors.As(err, &e) || !strings.Contains(errsentence.Of(e), "解除請求") || strings.Contains(errsentence.Of(e), "已提出過申覆") || strings.Contains(errsentence.Of(e), "已撤銷") ||
		len(e.FieldViolations()) != 0 {
		t.Fatalf("err=%#v", err)
	}
	if us := f.sellerView(t, accountID, m.ID).AppealUnavailabilities(uitext.ZhTW); len(us) == 0 || us[0].Reason != AppealReasonRequestPending || us[0].Message.String() != errsentence.Of(e) {
		t.Fatalf("錯誤文字要等於可用性清單第一筆的句子：%+v 對 %q", us, errsentence.Of(e))
	}
}

func remediationsOf(m Measure) []MeasureRequest {
	var out []MeasureRequest
	for _, r := range m.EffectiveRequests() {
		if r.Kind == RequestKindRemediation {
			out = append(out, r)
		}
	}
	return out
}
