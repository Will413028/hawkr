//go:build integration

package seller_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/gcis"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type fakeRegistry struct {
	t        *testing.T
	mu       sync.Mutex
	replies  []registryReply
	calls    []string
	onLookup func()
}

type registryReply struct {
	reg   gcis.Registration
	found bool
	err   error
}

func (r *fakeRegistry) Lookup(ctx context.Context, taxID string) (gcis.Registration, bool, error) {
	r.t.Helper()
	if _, ok := db.TxFrom(ctx); ok {
		r.t.Error("登記資料來源在 DB transaction 內被呼叫")
	}
	if _, ok := ctx.Deadline(); !ok {
		r.t.Error("登記資料來源的呼叫沒有 deadline")
	}
	r.mu.Lock()
	r.calls = append(r.calls, taxID)
	var reply registryReply
	if len(r.replies) > 0 {
		reply, r.replies = r.replies[0], r.replies[1:]
	}
	hook := r.onLookup
	r.onLookup = nil
	r.mu.Unlock()
	if hook != nil {
		hook()
	}
	return reply.reg, reply.found, reply.err
}

func (r *fakeRegistry) reply(reg gcis.Registration, found bool, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.replies = append(r.replies, registryReply{reg, found, err})
}

func (r *fakeRegistry) callCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.calls)
}

var errRegistryDown = errors.New("連線被重設")

func matchingRegistration() gcis.Registration {
	return gcis.Registration{
		Source: gcis.SourceCompany, TaxID: taxIDOne, Name: "範例小農有限公司", Address: "臺北市中正區中山路２號", SetupDate: time.Date(2015, 3, 4, 0, 0, 0, 0, time.UTC),
		OrganizationType: "有限公司", StatusText: "核准設立",
	}
}

func (f *fixture) companySubmission(t *testing.T, mutate func(*KYCDraftInput)) (ids.AccountID, Store, KYCApplication) {
	t.Helper()
	accountID, s := f.open(t)
	in := companyDraft(accountID, taxIDOne)
	in.CompanyRegisterDate, in.CompanyAddress = ptr("2015-03-04"), &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"中山路 2 號"}}
	if mutate != nil {
		mutate(&in)
	}
	d := f.savedDraft(t, in)
	sub, err := f.module.SubmitKYC(context.Background(), SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: d.Version})
	must(t, err)
	return accountID, s, sub
}

func (f *fixture) checkIDs(t *testing.T, applicationID uuid.UUID) []uuid.UUID {
	t.Helper()
	ctx := context.Background()
	rows, err := f.db.Conn(ctx).Query(ctx, "SELECT check_id::text FROM seller.kyc_registration_checks WHERE application_id = $1 ORDER BY seq", applicationID)
	must(t, err)
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var s string
		must(t, rows.Scan(&s))
		id, err := uuid.Parse(s)
		must(t, err)
		out = append(out, id)
	}
	must(t, rows.Err())
	return out
}

func (f *fixture) requery(ctx context.Context, in RequeryKYCRegistrationInput) error {
	_, err := f.module.RequeryKYCRegistration(ctx, in)
	return err
}

func (f *fixture) runCheck(t *testing.T, id uuid.UUID) {
	t.Helper()
	must(t, f.module.RunKYCRegistryCheck(context.Background(), id, false))
}

func (f *fixture) adminView(t *testing.T, id uuid.UUID) KYCAdminApplication {
	t.Helper()
	a, err := f.module.AdminKYCApplication(context.Background(), id)
	must(t, err)
	return a
}

func TestCompanySubmitCreatesAPendingCheckAndEnqueuesTheJob(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, _, sub := f.companySubmission(t, nil)
	idList := f.checkIDs(t, sub.ID)
	if len(idList) != 1 {
		t.Fatalf("checks=%v", idList)
	}
	var outcome, kind string
	var seq int64
	var admin *ids.AdminID
	must(t, f.db.Conn(context.Background()).QueryRow(context.Background(),
		"SELECT outcome, request_kind, seq, requested_by_admin_id FROM seller.kyc_registration_checks WHERE check_id=$1", idList[0]).Scan(&outcome, &kind, &seq, &admin))
	if outcome != "PENDING" || kind != "SUBMIT" || seq != 1 || admin != nil {
		t.Fatalf("outcome=%s kind=%s seq=%d admin=%v", outcome, kind, seq, admin)
	}
	if f.jobs.count("seller.kyc_registry_check") != 1 {
		t.Fatalf("jobs=%v", f.jobs.kinds())
	}
	if f.registry.callCount() != 0 {
		t.Fatal("送件的 transaction 內不該呼叫資料來源")
	}
	_, _, individual := f.submitted(t)
	if got := f.checkIDs(t, individual.ID); len(got) != 0 {
		t.Fatalf("個人型建立了查詢：%v", got)
	}
	if f.jobs.count("seller.kyc_registry_check") != 1 {
		t.Fatal("個人型排入了查詢 job")
	}
	view := f.adminView(t, sub.ID)
	if view.RegistrationCheck != nil || view.PendingRegistrationCheck == nil {
		t.Fatalf("view=%+v pending=%v", view.RegistrationCheck, (view.PendingRegistrationCheck != nil))
	}
}

func TestRegistryCheckFoundStoresTheSnapshotAndComparesField(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.now = time.Date(2026, 10, 7, 3, 0, 0, 0, time.UTC)
	_, _, sub := f.companySubmission(t, nil)
	id := f.checkIDs(t, sub.ID)[0]
	reg := matchingRegistration()
	reg.Name = "範例小農有限公司"
	reg.SuspendedFrom, reg.SuspendedUntil = time.Date(1993, 11, 1, 0, 0, 0, 0, time.UTC), time.Date(1994, 3, 31, 0, 0, 0, 0, time.UTC)
	f.registry.reply(reg, true, nil)
	f.runCheck(t, id)
	view := f.adminView(t, sub.ID)
	c := view.RegistrationCheck
	if c == nil || c.Outcome != RegistrationFound || c.Seq != 1 || c.QueriedAt == nil || !c.QueriedAt.Equal(f.now) || view.PendingRegistrationCheck != nil {
		t.Fatalf("check=%+v pending=%v", c, (view.PendingRegistrationCheck != nil))
	}
	r := c.Registration
	if r == nil || r.TaxID != taxIDOne || r.Address != "臺北市中正區中山路２號" || !reflect.DeepEqual(r.Postal, &postaladdr.Address{RegionCode: "TW", PostalCode: "100", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"中山路２號"}}) ||
		r.Status != RegistrationStatusActive || r.StatusText != "核准設立" || r.OrganizationType != "有限公司" ||
		!r.SetupDate.Equal(reg.SetupDate) || !r.SuspendedFrom.Equal(reg.SuspendedFrom) || !r.SuspendedUntil.Equal(reg.SuspendedUntil) {
		t.Fatalf("registration=%+v", r)
	}
	if len(c.MismatchedFields) != 0 || len(c.UnverifiableFields) != 0 {
		t.Fatalf("寫法不同不該算不一致：mismatched=%v unverifiable=%v", c.MismatchedFields, c.UnverifiableFields)
	}
	if got := f.registry.callCount(); got != 1 {
		t.Fatalf("calls=%d", got)
	}
}

func TestRegistryCheckRecordsMismatchedAndUnverifiableFields(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, _, sub := f.companySubmission(t, func(in *KYCDraftInput) {
		in.CompanyName = ptr("範例農產有限公司")
		in.CompanyRegisterDate = ptr("2015-03-05")
		in.CompanyAddress = &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000040", Lines: []string{"中山路 2 號"}}
	})
	f.registry.reply(matchingRegistration(), true, nil)
	f.runCheck(t, f.checkIDs(t, sub.ID)[0])
	c := f.adminView(t, sub.ID).RegistrationCheck
	want := []string{"business.company_name", "business.company_register_date", "business.company_address"}
	if c == nil || len(c.MismatchedFields) != 3 || len(c.UnverifiableFields) != 0 {
		t.Fatalf("check=%+v", c)
	}
	for i, field := range want {
		if c.MismatchedFields[i] != field {
			t.Fatalf("mismatched=%v，要 %v", c.MismatchedFields, want)
		}
	}
	if c.Registration.OrganizationType != matchingRegistration().OrganizationType {
		t.Fatalf("快照保留登記的組織型態：%+v", c.Registration)
	}
	_, _, sub2 := f.companySubmission(t, nil)
	reg := matchingRegistration()
	reg.Address, reg.SetupDate, reg.OrganizationType = "新竹科學園區新竹市力行六路8號", time.Time{}, ""
	f.registry.reply(reg, true, nil)
	f.runCheck(t, f.checkIDs(t, sub2.ID)[0])
	c = f.adminView(t, sub2.ID).RegistrationCheck
	if c == nil || len(c.MismatchedFields) != 0 || len(c.UnverifiableFields) != 2 {
		t.Fatalf("check=%+v", c)
	}
	if c.Registration.Postal != nil || c.Registration.Address != "新竹科學園區新竹市力行六路8號" {
		t.Fatalf("拆不開時只有原文：%+v", c.Registration)
	}
	_, _, sub3 := f.companySubmission(t, func(in *KYCDraftInput) {
		in.CompanyRegisterDate, in.CompanyAddress = nil, nil
	})
	f.registry.reply(matchingRegistration(), true, nil)
	f.runCheck(t, f.checkIDs(t, sub3.ID)[0])
	c = f.adminView(t, sub3.ID).RegistrationCheck
	if c == nil || len(c.MismatchedFields) != 0 || len(c.UnverifiableFields) != 2 {
		t.Fatalf("check=%+v", c)
	}
}

func TestRegistryCheckUnknownStatusKeepsTheTextAndNeverChangesTheApplication(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, _, sub := f.companySubmission(t, func(in *KYCDraftInput) { in.CompanyName = ptr("完全不同的公司") })
	reg := matchingRegistration()
	reg.StatusText = "未來新增的現況"
	f.registry.reply(reg, true, nil)
	f.runCheck(t, f.checkIDs(t, sub.ID)[0])
	view := f.adminView(t, sub.ID)
	if view.RegistrationCheck.Registration.Status != RegistrationStatusUnknown || view.RegistrationCheck.Registration.StatusText != "未來新增的現況" {
		t.Fatalf("registration=%+v", view.RegistrationCheck.Registration)
	}
	if view.Status != KYCStatusSubmitted || view.Version != sub.Version {
		t.Fatalf("比對改動了申請：status=%s version=%d", view.Status, view.Version)
	}
	_, _, sub2 := f.companySubmission(t, nil)
	reg.StatusText = ""
	f.registry.reply(reg, true, nil)
	f.runCheck(t, f.checkIDs(t, sub2.ID)[0])
	if got := f.adminView(t, sub2.ID).RegistrationCheck.Registration.Status; got != RegistrationStatusUnknown {
		t.Fatalf("status=%q", got)
	}
}

func TestRegistryCheckNotFound(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, _, sub := f.companySubmission(t, nil)
	f.registry.reply(gcis.Registration{}, false, nil)
	f.runCheck(t, f.checkIDs(t, sub.ID)[0])
	c := f.adminView(t, sub.ID).RegistrationCheck
	if c == nil || c.Outcome != RegistrationNotFound || c.Registration != nil || len(c.MismatchedFields) != 0 || c.QueriedAt == nil {
		t.Fatalf("check=%+v", c)
	}
}

func TestRegistryCheckRetriesTransientFailuresAndWritesUnavailableOnTheFinalAttempt(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, _, sub := f.companySubmission(t, nil)
	id := f.checkIDs(t, sub.ID)[0]
	f.registry.reply(gcis.Registration{}, false, gcis.ErrUnavailable)
	if err := f.module.RunKYCRegistryCheck(ctx, id, false); !errors.Is(err, gcis.ErrUnavailable) {
		t.Fatalf("err=%v", err)
	}
	if view := f.adminView(t, sub.ID); view.RegistrationCheck != nil || view.PendingRegistrationCheck == nil {
		t.Fatalf("重試之前不該寫入結果：%+v", view.RegistrationCheck)
	}
	f.registry.reply(gcis.Registration{}, false, gcis.ErrUnavailable)
	must(t, f.module.RunKYCRegistryCheck(ctx, id, true))
	view := f.adminView(t, sub.ID)
	if c := view.RegistrationCheck; c == nil || c.Outcome != RegistrationUnavailable || c.Registration != nil {
		t.Fatalf("check=%+v", c)
	}
	for name, cause := range map[string]error{"未分類的錯誤": errRegistryDown, "呼叫方取消": context.Canceled} {
		_, _, sub2 := f.companySubmission(t, nil)
		id2 := f.checkIDs(t, sub2.ID)[0]
		f.registry.reply(gcis.Registration{}, false, cause)
		if err := f.module.RunKYCRegistryCheck(ctx, id2, false); !errors.Is(err, cause) {
			t.Fatalf("%s：err=%v", name, err)
		}
		if f.adminView(t, sub2.ID).RegistrationCheck != nil {
			t.Fatalf("%s：不是最後一次就寫入了結果", name)
		}
		f.registry.reply(gcis.Registration{}, false, cause)
		must(t, f.module.RunKYCRegistryCheck(ctx, id2, true))
		if c := f.adminView(t, sub2.ID).RegistrationCheck; c == nil || c.Outcome != RegistrationUnavailable {
			t.Fatalf("%s：最後一次沒有寫 UNAVAILABLE：%+v", name, c)
		}
		if f.adminView(t, sub2.ID).PendingRegistrationCheck != nil {
			t.Fatalf("%s：查詢仍是 PENDING", name)
		}
	}
}

func TestRegistryCheckInvalidTaxIDWritesUnavailableAndLogsAnError(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, _, sub := f.companySubmission(t, nil)
	id := f.checkIDs(t, sub.ID)[0]
	f.registry.reply(gcis.Registration{}, false, gcis.ErrInvalidTaxID)
	must(t, f.module.RunKYCRegistryCheck(context.Background(), id, false))
	view := f.adminView(t, sub.ID)
	if view.RegistrationCheck == nil || view.RegistrationCheck.Outcome != RegistrationUnavailable || view.PendingRegistrationCheck != nil {
		t.Fatalf("check=%+v pending=%v", view.RegistrationCheck, (view.PendingRegistrationCheck != nil))
	}
	if !strings.Contains(f.logs.String(), "seller.registry_tax_id_refused") {
		t.Fatalf("沒有記 error：%s", f.logs.String())
	}
}

func TestRegistryCheckResultIsNeverOverwritten(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, _, sub := f.companySubmission(t, nil)
	id := f.checkIDs(t, sub.ID)[0]
	f.registry.reply(matchingRegistration(), true, nil)
	f.runCheck(t, id)
	late := matchingRegistration()
	late.Name = "後來才到的另一個名稱有限公司"
	f.registry.reply(late, true, nil)
	f.runCheck(t, id)
	if got := f.adminView(t, sub.ID).RegistrationCheck.Registration.Name; got != "範例小農有限公司" {
		t.Fatalf("結果被覆寫：%q", got)
	}
	if f.registry.callCount() != 1 {
		t.Fatalf("已完成的查詢又呼叫了資料來源：%d", f.registry.callCount())
	}
	_, _, sub2 := f.companySubmission(t, nil)
	id2 := f.checkIDs(t, sub2.ID)[0]
	slow := matchingRegistration()
	slow.Name = "慢的那一個有限公司"
	f.registry.reply(slow, true, nil)
	f.registry.onLookup = func() {
		ctx := context.Background()
		if _, err := f.db.Conn(ctx).Exec(ctx, `UPDATE seller.kyc_registration_checks SET outcome='NOT_FOUND', queried_at=now() WHERE check_id=$1`, id2); err != nil {
			t.Error(err)
		}
	}
	f.runCheck(t, id2)
	c := f.adminView(t, sub2.ID).RegistrationCheck
	if c == nil || c.Outcome != RegistrationNotFound || c.Registration != nil {
		t.Fatalf("先寫入的結果被覆寫：%+v", c)
	}
}

func TestAdminViewShowsTheLatestCompletedCheckAndRequerySupersedesAPendingOne(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, _, sub := f.companySubmission(t, nil)
	first := f.checkIDs(t, sub.ID)[0]
	before := f.jobs.count("seller.kyc_registry_check")
	must(t, f.requery(ctx, RequeryKYCRegistrationInput{ApplicationID: sub.ID, AdminID: idfixture.Admin(7)}))
	idList := f.checkIDs(t, sub.ID)
	if len(idList) != 2 || f.jobs.count("seller.kyc_registry_check") != before+1 {
		t.Fatalf("checks=%v jobs=%d", idList, f.jobs.count("seller.kyc_registry_check"))
	}
	if got := f.checkOutcome(t, first); got != "CANCELLED" {
		t.Fatalf("被取代的查詢：%s", got)
	}
	second := idList[1]
	view := f.adminView(t, sub.ID)
	if view.RegistrationCheck != nil || view.PendingRegistrationCheck == nil {
		t.Fatalf("第二個查詢中：check=%+v pending=%v", view.RegistrationCheck, (view.PendingRegistrationCheck != nil))
	}
	calls := f.registry.callCount()
	f.runCheck(t, first)
	if f.registry.callCount() != calls || f.checkOutcome(t, first) != "CANCELLED" {
		t.Fatalf("被取代的舊 job 動了資料：calls=%d→%d outcome=%s", calls, f.registry.callCount(), f.checkOutcome(t, first))
	}
	f.registry.reply(matchingRegistration(), true, nil)
	f.runCheck(t, second)
	view = f.adminView(t, sub.ID)
	if view.RegistrationCheck.Seq != 2 || view.RegistrationCheck.Outcome != RegistrationFound || view.PendingRegistrationCheck != nil {
		t.Fatalf("check=%+v pending=%v", view.RegistrationCheck, (view.PendingRegistrationCheck != nil))
	}
}

func (f *fixture) checkOutcome(t *testing.T, id uuid.UUID) string {
	t.Helper()
	var outcome string
	must(t, f.db.Conn(context.Background()).QueryRow(context.Background(), "SELECT outcome FROM seller.kyc_registration_checks WHERE check_id=$1", id).Scan(&outcome))
	return outcome
}

func TestASupersededCheckCannotWriteItsResult(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, _, sub := f.companySubmission(t, nil)
	old := f.checkIDs(t, sub.ID)[0]
	slow := matchingRegistration()
	slow.Name = "舊查詢的名稱有限公司"
	f.registry.reply(slow, true, nil)
	f.registry.onLookup = func() {
		if err := f.requery(ctx, RequeryKYCRegistrationInput{ApplicationID: sub.ID, AdminID: idfixture.Admin(7)}); err != nil {
			t.Error(err)
		}
	}
	f.runCheck(t, old)
	if got := f.checkOutcome(t, old); got != "CANCELLED" {
		t.Fatalf("舊查詢的結果寫進去了：%s", got)
	}
	if v := f.adminView(t, sub.ID); v.RegistrationCheck != nil || v.PendingRegistrationCheck == nil {
		t.Fatalf("view=%+v", v.RegistrationCheck)
	}
}

func TestClaimingAQuerySupersededByANewerOneCancelsIt(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, _, sub := f.companySubmission(t, nil)
	old := f.checkIDs(t, sub.ID)[0]
	if _, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO seller.kyc_registration_checks (check_id, application_id, seq, request_kind, requested_at, deadline_at, submission_seq)
		SELECT uuidv7(), application_id, 2, 'SUBMIT', now(), now() + interval '15 minutes', submission_seq FROM seller.kyc_registration_checks WHERE check_id = $1`, old); err != nil {
		t.Fatal(err)
	}
	calls := f.registry.callCount()
	f.registry.reply(matchingRegistration(), true, nil)
	f.runCheck(t, old)
	if got := f.checkOutcome(t, old); got != "CANCELLED" || f.registry.callCount() != calls {
		t.Fatalf("outcome=%s calls=%d→%d", got, calls, f.registry.callCount())
	}
}

func TestACancelledApplicationShowsNoPendingCheck(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _, sub := f.companySubmission(t, nil)
	if v := f.adminView(t, sub.ID); v.PendingRegistrationCheck == nil {
		t.Fatal("審核中的申請應該顯示查詢中")
	}
	_, err := f.module.CancelKYC(ctx, CancelKYCInput{AccountID: accountID, ExpectedVersion: sub.Version})
	must(t, err)
	if v := f.adminView(t, sub.ID); v.Status != KYCStatusCancelled || v.PendingRegistrationCheck != nil {
		t.Fatalf("status=%s pending=%v", v.Status, (v.PendingRegistrationCheck != nil))
	}
}

func TestChecksAreBoundToTheSubmissionRound(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _, sub := f.companySubmission(t, nil)
	for range 2 {
		must(t, f.requery(ctx, RequeryKYCRegistrationInput{ApplicationID: sub.ID, AdminID: idfixture.Admin(7)}))
	}
	rounds := func() []int64 {
		rows, err := f.db.Conn(ctx).Query(ctx, "SELECT submission_seq FROM seller.kyc_registration_checks WHERE application_id=$1 ORDER BY seq", sub.ID)
		must(t, err)
		defer rows.Close()
		var out []int64
		for rows.Next() {
			var n int64
			must(t, rows.Scan(&n))
			out = append(out, n)
		}
		return out
	}
	if got := rounds(); !slices.Equal(got, []int64{1, 1, 1}) {
		t.Fatalf("同一輪的查詢：%v", got)
	}
	f.resubmit(t, accountID, sub)
	if got := rounds(); !slices.Equal(got, []int64{1, 1, 1, 2}) {
		t.Fatalf("重送之後：%v", got)
	}
	var seq int64
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT submission_seq FROM seller.kyc_applications WHERE application_id=$1", sub.ID).Scan(&seq))
	if seq != 2 {
		t.Fatalf("申請的輪次=%d", seq)
	}
}

func TestRequeryRegistrationRules(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	requery := func(id uuid.UUID) error {
		return f.requery(ctx, RequeryKYCRegistrationInput{ApplicationID: id, AdminID: idfixture.Admin(7)})
	}
	_, _, individual := f.submitted(t)
	if err := requery(individual.ID); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("個人型：%v", err)
	}
	accountID, _ := f.open(t)
	draft := f.savedDraft(t, companyDraft(accountID, taxIDOne))
	if err := requery(draft.ID); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("草稿：%v", err)
	}
	if err := requery(uuid.NewV7()); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("不存在：%v", err)
	}
	_, _, sub := f.companySubmission(t, nil)
	f.registry.reply(matchingRegistration(), true, nil)
	f.runCheck(t, f.checkIDs(t, sub.ID)[0])
	before := f.jobs.count("seller.kyc_registry_check")
	must(t, requery(sub.ID))
	if got := f.checkIDs(t, sub.ID); len(got) != 2 || f.jobs.count("seller.kyc_registry_check") != before+1 {
		t.Fatalf("checks=%v jobs=%d", got, f.jobs.count("seller.kyc_registry_check"))
	}
	var kind string
	var admin ids.AdminID
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT request_kind, requested_by_admin_id FROM seller.kyc_registration_checks WHERE seq=2 AND application_id=$1", sub.ID).Scan(&kind, &admin))
	if kind != "ADMIN_REQUERY" || admin != idfixture.Admin(7) {
		t.Fatalf("kind=%s admin=%s", kind, admin)
	}
	must(t, requery(sub.ID))
	got := f.checkIDs(t, sub.ID)
	if len(got) != 3 || f.checkOutcome(t, got[1]) != "CANCELLED" || f.checkOutcome(t, got[2]) != "PENDING" {
		t.Fatalf("取代失敗：%v", got)
	}
	if err := f.requery(ctx, RequeryKYCRegistrationInput{ApplicationID: sub.ID}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("沒有管理員：%v", err)
	}
	view := f.adminView(t, sub.ID)
	_, err := f.module.ApproveKYC(ctx, ApproveKYCInput{ApplicationID: sub.ID, ExpectedVersion: view.Version, ExpectedCheckSeq: view.RegistrationCheckSeq(), AdminID: idfixture.Admin(9)})
	must(t, err)
	if err := requery(sub.ID); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("已核准：%v", err)
	}
}

func TestApproveWithAStaleCheckSeqConflictsAndTheNewOneRecordsTheCheck(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, _, sub := f.companySubmission(t, nil)
	f.registry.reply(matchingRegistration(), true, nil)
	f.runCheck(t, f.checkIDs(t, sub.ID)[0])
	seen := f.adminView(t, sub.ID)
	if seen.RegistrationCheckSeq() != 1 {
		t.Fatalf("seq=%d", seen.RegistrationCheckSeq())
	}
	must(t, f.requery(ctx, RequeryKYCRegistrationInput{ApplicationID: sub.ID, AdminID: idfixture.Admin(7)}))
	f.registry.reply(gcis.Registration{}, false, nil)
	f.runCheck(t, f.checkIDs(t, sub.ID)[1])
	_, err := f.module.ApproveKYC(ctx, ApproveKYCInput{ApplicationID: sub.ID, ExpectedVersion: seen.Version, ExpectedCheckSeq: 1, AdminID: idfixture.Admin(9)})
	if apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("approve with the stale seq: %v", err)
	}
	_, err = f.module.RejectKYC(ctx, RejectKYCInput{ApplicationID: sub.ID, ExpectedVersion: seen.Version, ExpectedCheckSeq: 1, AdminID: idfixture.Admin(9), Issues: anIssue(), Reason: "查無登記"})
	if apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("reject with the stale seq: %v", err)
	}
	if got := f.adminView(t, sub.ID).Status; got != KYCStatusSubmitted {
		t.Fatalf("衝突時不該寫入：%s", got)
	}
	if f.count(t, "SELECT count(*) FROM seller.kyc_reviews WHERE action IN ('APPROVE','REJECT')") != 0 {
		t.Fatal("衝突時寫了審核紀錄")
	}
	fresh := f.adminView(t, sub.ID)
	if fresh.RegistrationCheckSeq() != 2 || fresh.RegistrationCheck.Outcome != RegistrationNotFound {
		t.Fatalf("fresh=%+v", fresh.RegistrationCheck)
	}
	approved, err := f.module.ApproveKYC(ctx, ApproveKYCInput{ApplicationID: sub.ID, ExpectedVersion: fresh.Version, ExpectedCheckSeq: 2, AdminID: idfixture.Admin(9)})
	must(t, err)
	var refSeq int64
	must(t, f.db.Conn(ctx).QueryRow(ctx,
		"SELECT c.seq FROM seller.kyc_reviews r JOIN seller.kyc_registration_checks c ON c.check_id = r.registration_check_id WHERE r.application_id=$1 AND r.action='APPROVE'", sub.ID).Scan(&refSeq))
	if refSeq != 2 {
		t.Fatalf("核准依據的查詢 seq=%d", refSeq)
	}
	var approve KYCReview
	for _, r := range approved.Reviews {
		if r.Action == ReviewApprove {
			approve = r
		} else if r.RegistrationCheckSeq != 0 || r.RegistrationCheckQueriedAt != nil {
			t.Fatalf("%s 不該有依據：%+v", r.Action, r)
		}
	}
	if approve.RegistrationCheckSeq != 2 || approve.RegistrationCheckQueriedAt == nil {
		t.Fatalf("approve review=%+v", approve)
	}
	if approved.RegistrationCheckSeq() != 2 {
		t.Fatalf("回應顯示的查詢 seq=%d", approved.RegistrationCheckSeq())
	}
}

func TestApproveAndRejectWithoutAFinishedCheckRecordNoReference(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, _, sub := f.companySubmission(t, nil)
	_, err := f.module.RejectKYC(ctx, RejectKYCInput{ApplicationID: sub.ID, ExpectedVersion: sub.Version, ExpectedCheckSeq: 0, AdminID: idfixture.Admin(9), Issues: anIssue(), Reason: "資料不齊"})
	must(t, err)
	_, _, individual := f.submitted(t)
	_, err = f.module.ApproveKYC(ctx, ApproveKYCInput{ApplicationID: individual.ID, ExpectedVersion: individual.Version, AdminID: idfixture.Admin(9)})
	must(t, err)
	if n := f.count(t, "SELECT count(*) FROM seller.kyc_reviews WHERE action IN ('APPROVE','REJECT') AND registration_check_id IS NULL"); n != 2 {
		t.Fatalf("沒有引用的決定=%d", n)
	}
	_, _, unavailable := f.companySubmission(t, nil)
	f.registry.reply(gcis.Registration{}, false, gcis.ErrUnavailable)
	must(t, f.module.RunKYCRegistryCheck(ctx, f.checkIDs(t, unavailable.ID)[0], true))
	view := f.adminView(t, unavailable.ID)
	_, err = f.module.ApproveKYC(ctx, ApproveKYCInput{ApplicationID: unavailable.ID, ExpectedVersion: view.Version, ExpectedCheckSeq: view.RegistrationCheckSeq(), AdminID: idfixture.Admin(9)})
	must(t, err)
	var outcome string
	must(t, f.db.Conn(ctx).QueryRow(ctx,
		"SELECT c.outcome FROM seller.kyc_reviews r JOIN seller.kyc_registration_checks c ON c.check_id = r.registration_check_id WHERE r.application_id=$1 AND r.action='APPROVE'", unavailable.ID).Scan(&outcome))
	if outcome != "UNAVAILABLE" {
		t.Fatalf("outcome=%s", outcome)
	}
}

func TestPurgeDeletesRegistrationChecksAndKeepsTheReviews(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _, sub := f.companySubmission(t, nil)
	checkID := f.checkIDs(t, sub.ID)[0]
	f.registry.reply(matchingRegistration(), true, nil)
	f.runCheck(t, checkID)
	view := f.adminView(t, sub.ID)
	_, err := f.module.ApproveKYC(ctx, ApproveKYCInput{ApplicationID: sub.ID, ExpectedVersion: view.Version, ExpectedCheckSeq: view.RegistrationCheckSeq(), AdminID: idfixture.Admin(9)})
	must(t, err)
	if f.count(t, "SELECT count(*) FROM seller.kyc_reviews WHERE registration_check_id IS NOT NULL") != 1 {
		t.Fatal("核准沒有引用查詢")
	}
	if f.count(t, "SELECT count(*) FROM seller.kyc_registration_checks WHERE name IS NOT NULL") != 1 {
		t.Fatal("測試沒有留下登記資料")
	}
	_, err = sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	f.now = f.now.Add(retention.Period(retention.StoreClosure) + time.Second)
	n, err := f.module.PurgePII(ctx)
	must(t, err)
	if n != 1 {
		t.Fatalf("purged=%d", n)
	}
	if got := f.count(t, "SELECT count(*) FROM seller.kyc_registration_checks"); got != 0 {
		t.Fatalf("清理之後還有 %d 列登記資料查詢", got)
	}
	if got := f.count(t, "SELECT count(*) FROM seller.kyc_reviews WHERE application_id=$1 AND registration_check_id IS NULL", sub.ID); got < 2 {
		t.Fatalf("審核紀錄被刪或引用沒有置 NULL：%d", got)
	}
	calls := f.registry.callCount()
	must(t, f.module.RunKYCRegistryCheck(ctx, checkID, false))
	if f.registry.callCount() != calls {
		t.Fatal("清理之後呼叫了資料來源")
	}
}

func TestRegistryCheckJobsAreUniqueByCheckIDAndDuplicateDeliveryIsHarmless(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	must(t, jobs.Migrate(ctx, f.db))
	jc, err := jobs.NewInsertOnly(f.db, slog.New(slog.DiscardHandler))
	must(t, err)
	f.module = f.newModule(t, jc)
	_, _, sub := f.companySubmission(t, nil)
	must(t, f.requery(ctx, RequeryKYCRegistrationInput{ApplicationID: sub.ID, AdminID: idfixture.Admin(7)}))
	const registryJobs = "SELECT count(*) FROM river.river_job WHERE kind='seller.kyc_registry_check'"
	if n := f.count(t, registryJobs); n != 2 {
		t.Fatalf("送件與重新查詢各一個 job：%d", n)
	}
	if args := (KYCRegistryCheckArgs{}).InsertOpts(); !args.UniqueOpts.ByArgs || slices.Contains(args.UniqueOpts.ByState, "discarded") {
		t.Fatalf("唯一鍵：%+v", args.UniqueOpts)
	}
	idList := f.checkIDs(t, sub.ID)
	f.now = f.now.Add(4 * time.Minute)
	_, resynced, err := f.module.SweepKYCRegistryChecks(ctx)
	must(t, err)
	if resynced != 0 || f.count(t, registryJobs) != 2 {
		t.Fatalf("job 還在，補排被唯一鍵略過、不該新增也不該計入：resynced=%d jobs=%d", resynced, f.count(t, registryJobs))
	}
	if _, err := f.db.Conn(ctx).Exec(ctx, "UPDATE river.river_job SET state='discarded', finalized_at=now() WHERE kind='seller.kyc_registry_check' AND args->>'check_id' = $1", idList[1].String()); err != nil {
		t.Fatal(err)
	}
	_, resynced, err = f.module.SweepKYCRegistryChecks(ctx)
	must(t, err)
	if resynced != 1 {
		t.Fatalf("被丟棄的 job 補排一個：resynced=%d", resynced)
	}
	if n := f.count(t, "SELECT count(*) FROM river.river_job WHERE kind='seller.kyc_registry_check' AND args->>'check_id' = '"+idList[1].String()+"' AND state='available'"); n != 1 {
		t.Fatalf("被丟棄的 job 沒有補排：%d", n)
	}
	id := idList[1]
	f.registry.reply(matchingRegistration(), true, nil)
	f.runCheck(t, id)
	other := matchingRegistration()
	other.Name = "重複投遞的另一個名稱有限公司"
	f.registry.reply(other, true, nil)
	f.runCheck(t, id)
	if got := f.adminView(t, sub.ID).RegistrationCheck.Registration.Name; got != "範例小農有限公司" {
		t.Fatalf("重複投遞覆寫了結果：%q", got)
	}
}

func TestRegistryCheckSchemaConstraints(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, _, sub := f.companySubmission(t, nil)
	other, _, individual := f.submitted(t)
	_ = other
	id := f.checkIDs(t, sub.ID)[0]
	for name, query := range map[string]string{
		"found with a bad status":                      "UPDATE seller.kyc_registration_checks SET outcome='FOUND', queried_at=now(), tax_id='33330333', name='x', address_text='x', status='SUSPENDED', status_text='停業'",
		"found with an empty status":                   "UPDATE seller.kyc_registration_checks SET outcome='FOUND', queried_at=now(), tax_id='33330333', name='x', address_text='x', status='', status_text=''",
		"not found with a registration":                "UPDATE seller.kyc_registration_checks SET outcome='NOT_FOUND', queried_at=now(), name='x'",
		"pending with a query time":                    "UPDATE seller.kyc_registration_checks SET queried_at=now()",
		"completed without a query time":               "UPDATE seller.kyc_registration_checks SET outcome='UNAVAILABLE'",
		"unknown outcome":                              "UPDATE seller.kyc_registration_checks SET outcome='DONE', queried_at=now()",
		"unknown field":                                "UPDATE seller.kyc_registration_checks SET outcome='FOUND', queried_at=now(), tax_id='33330333', name='x', address_text='x', status='ACTIVE', status_text='', mismatched_fields='{business.tax_id}'",
		"overlapping fields":                           "UPDATE seller.kyc_registration_checks SET outcome='FOUND', queried_at=now(), tax_id='33330333', name='x', address_text='x', status='ACTIVE', status_text='', mismatched_fields='{business.company_name}', unverifiable_fields='{business.company_name}'",
		"region without a locality":                    "UPDATE seller.kyc_registration_checks SET outcome='FOUND', queried_at=now(), tax_id='33330333', name='x', address_text='x', status='ACTIVE', status_text='', region_code='TW', postal_code='100'",
		"locality outside the county":                  "UPDATE seller.kyc_registration_checks SET outcome='FOUND', queried_at=now(), tax_id='33330333', name='x', address_text='x', status='ACTIVE', status_text='', region_code='TW', postal_code='100', administrative_area='65000', locality='63000050'",
		"foreign registration":                         "UPDATE seller.kyc_registration_checks SET outcome='FOUND', queried_at=now(), tax_id='33330333', name='x', address_text='x', status='ACTIVE', status_text='', region_code='JP', postal_code='', administrative_area='Tokyo', locality='Chiyoda'",
		"lines without a region":                       "UPDATE seller.kyc_registration_checks SET outcome='FOUND', queried_at=now(), tax_id='33330333', name='x', address_text='x', status='ACTIVE', status_text='', address_line1='路'",
		"second line without a first":                  "UPDATE seller.kyc_registration_checks SET outcome='FOUND', queried_at=now(), tax_id='33330333', name='x', address_text='x', status='ACTIVE', status_text='', region_code='TW', postal_code='100', administrative_area='63000', locality='63000050', address_line2='二樓'",
		"suspension ending before it began":            "UPDATE seller.kyc_registration_checks SET outcome='FOUND', queried_at=now(), tax_id='33330333', name='x', address_text='x', status='ACTIVE', status_text='', suspended_from='2020-02-01', suspended_until='2020-01-01'",
		"admin kind without an admin":                  "UPDATE seller.kyc_registration_checks SET request_kind='ADMIN_REQUERY'",
		"submit kind with an admin":                    "UPDATE seller.kyc_registration_checks SET requested_by_admin_id='00000000-0000-7000-8000-000000000001'",
		"duplicate seq":                                "INSERT INTO seller.kyc_registration_checks (check_id, application_id, seq, request_kind, requested_at, deadline_at, submission_seq) SELECT gen_random_uuid(), application_id, 1, 'SUBMIT', now(), now() + interval '15 minutes', submission_seq FROM seller.kyc_registration_checks",
		"a deadline not after the request":             "UPDATE seller.kyc_registration_checks SET deadline_at = requested_at",
		"a check without a deadline":                   "UPDATE seller.kyc_registration_checks SET deadline_at = NULL",
		"a check for a round that never started":       "UPDATE seller.kyc_registration_checks SET submission_seq = 0",
		"a review of another action refers to a check": "UPDATE seller.kyc_reviews SET registration_check_id='" + id.String() + "' WHERE action='SUBMIT'",
	} {
		if _, err := f.db.Conn(ctx).Exec(ctx, query); err == nil {
			t.Errorf("%s：資料庫沒有擋下", name)
		}
	}
	_ = individual
	for _, status := range RegistrationStatusValues() {
		query := "UPDATE seller.kyc_registration_checks SET outcome='FOUND', queried_at=now(), tax_id='33330333', name='x', address_text='x', status_text='', status='" + string(status) + "'"
		if _, err := f.db.Conn(ctx).Exec(ctx, query); err != nil {
			t.Errorf("DB 不接受現況分類 %s：%v", status, err)
		}
	}
}

func TestFoundCheckRequiresTheTaxIDNameAndStatus(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.companySubmission(t, nil)
	for name, query := range map[string]string{
		"found without a tax id": "UPDATE seller.kyc_registration_checks SET outcome='FOUND', queried_at=now(), name='x', address_text='x', status='ACTIVE', status_text=''",
		"found without a name":   "UPDATE seller.kyc_registration_checks SET outcome='FOUND', queried_at=now(), tax_id='33330333', address_text='x', status='ACTIVE', status_text=''",
		"found without a status": "UPDATE seller.kyc_registration_checks SET outcome='FOUND', queried_at=now(), tax_id='33330333', name='x', address_text='x', status_text=''",
	} {
		if _, err := f.db.Conn(ctx).Exec(ctx, query); err == nil {
			t.Errorf("%s：資料庫沒有擋下", name)
		}
	}
}

func (f *fixture) resubmit(t *testing.T, accountID ids.AccountID, sub KYCApplication) KYCApplication {
	t.Helper()
	ctx := context.Background()
	view := f.adminView(t, sub.ID)
	_, err := f.module.RejectKYC(ctx, RejectKYCInput{ApplicationID: sub.ID, ExpectedVersion: view.Version, ExpectedCheckSeq: view.RegistrationCheckSeq(), AdminID: idfixture.Admin(9), Issues: anIssue(), Reason: "請補件"})
	must(t, err)
	f.now = f.now.Add(time.Hour)
	rejected, err := f.module.AdminKYCApplication(ctx, sub.ID)
	must(t, err)
	draft, err := f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: accountID, ExpectedVersion: rejected.Version, ProductType: ptr("水果")})
	must(t, err)
	f.now = f.now.Add(time.Hour)
	again, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: draft.Version})
	must(t, err)
	return again
}

func TestResubmittedApplicationDoesNotShowThePreviousRoundsSnapshot(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _, sub := f.companySubmission(t, nil)
	f.registry.reply(matchingRegistration(), true, nil)
	f.runCheck(t, f.checkIDs(t, sub.ID)[0])
	if f.adminView(t, sub.ID).RegistrationCheckSeq() != 1 {
		t.Fatal("第一輪沒有快照")
	}
	again := f.resubmit(t, accountID, sub)
	idList := f.checkIDs(t, sub.ID)
	if len(idList) != 2 {
		t.Fatalf("checks=%v", idList)
	}
	view := f.adminView(t, again.ID)
	if view.RegistrationCheck != nil || view.RegistrationCheckSeq() != 0 || view.PendingRegistrationCheck == nil {
		t.Fatalf("第二輪完成前顯示了舊的快照：%+v pending=%v", view.RegistrationCheck, (view.PendingRegistrationCheck != nil))
	}
	approved, err := f.module.ApproveKYC(ctx, ApproveKYCInput{ApplicationID: again.ID, ExpectedVersion: view.Version, ExpectedCheckSeq: 0, AdminID: idfixture.Admin(9)})
	must(t, err)
	if n := f.count(t, "SELECT count(*) FROM seller.kyc_reviews WHERE application_id=$1 AND action='APPROVE' AND registration_check_id IS NULL", again.ID); n != 1 {
		t.Fatalf("核准的引用不是 NULL（%d）", n)
	}
	if approved.RegistrationCheck != nil {
		t.Fatalf("approved=%+v", approved.RegistrationCheck)
	}
}

func TestResubmittedApplicationShowsTheNewRoundOnceItCompletes(t *testing.T) {
	t.Parallel()
	f := setup(t)
	accountID, _, sub := f.companySubmission(t, nil)
	f.registry.reply(matchingRegistration(), true, nil)
	f.runCheck(t, f.checkIDs(t, sub.ID)[0])
	f.resubmit(t, accountID, sub)
	newer := matchingRegistration()
	newer.Name = "第二輪的名稱有限公司"
	f.registry.reply(newer, true, nil)
	f.runCheck(t, f.checkIDs(t, sub.ID)[1])
	view := f.adminView(t, sub.ID)
	if view.RegistrationCheckSeq() != 2 || view.RegistrationCheck.Registration.Name != "第二輪的名稱有限公司" || view.PendingRegistrationCheck != nil {
		t.Fatalf("check=%+v pending=%v", view.RegistrationCheck, (view.PendingRegistrationCheck != nil))
	}
}

func TestClaimingAQueryAfterTheRoundEndedCancelsIt(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, _, sub := f.companySubmission(t, nil)
	first := f.checkIDs(t, sub.ID)[0]
	view := f.adminView(t, sub.ID)
	_, err := f.module.RejectKYC(ctx, RejectKYCInput{ApplicationID: sub.ID, ExpectedVersion: view.Version, AdminID: idfixture.Admin(9), Issues: anIssue(), Reason: "資料不齊"})
	must(t, err)
	calls := f.registry.callCount()
	f.registry.reply(matchingRegistration(), true, nil)
	f.runCheck(t, first)
	var outcome string
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT outcome FROM seller.kyc_registration_checks WHERE check_id=$1", first).Scan(&outcome))
	if outcome != "CANCELLED" || f.registry.callCount() != calls {
		t.Fatalf("outcome=%s calls=%d→%d", outcome, calls, f.registry.callCount())
	}
	if v := f.adminView(t, sub.ID); v.RegistrationCheck != nil {
		t.Fatalf("CANCELLED 的查詢出現在檢視：%+v", v.RegistrationCheck)
	}
	account2, _, sub2 := f.companySubmission(t, nil)
	stale := f.checkIDs(t, sub2.ID)[0]
	f.resubmit(t, account2, sub2)
	calls = f.registry.callCount()
	f.runCheck(t, stale)
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT outcome FROM seller.kyc_registration_checks WHERE check_id=$1", stale).Scan(&outcome))
	if outcome != "CANCELLED" || f.registry.callCount() != calls {
		t.Fatalf("上一輪的查詢：outcome=%s", outcome)
	}
	var current string
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT outcome FROM seller.kyc_registration_checks WHERE application_id=$1 AND seq=2", sub2.ID).Scan(&current))
	if current != "PENDING" {
		t.Fatalf("新一輪的查詢被動到：%s", current)
	}
	f.registry.reply(matchingRegistration(), true, nil)
	f.runCheck(t, f.checkIDs(t, sub2.ID)[1])
	if v := f.adminView(t, sub2.ID); v.RegistrationCheckSeq() != 2 {
		t.Fatalf("新一輪的快照：%+v", v.RegistrationCheck)
	}
}

func TestRequeryAfterResubmitIsNotBlockedByThePreviousRoundsPendingCheck(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _, sub := f.companySubmission(t, nil)
	f.resubmit(t, accountID, sub)
	idList := f.checkIDs(t, sub.ID)
	if len(idList) != 2 {
		t.Fatalf("checks=%v", idList)
	}
	must(t, f.requery(ctx, RequeryKYCRegistrationInput{ApplicationID: sub.ID, AdminID: idfixture.Admin(7)}))
	got := f.checkIDs(t, sub.ID)
	if len(got) != 3 {
		t.Fatalf("checks=%v", got)
	}
	if f.checkOutcome(t, got[0]) != "PENDING" || f.checkOutcome(t, got[1]) != "CANCELLED" || f.checkOutcome(t, got[2]) != "PENDING" {
		t.Fatalf("上一輪應原封不動、這一輪被取代：%s %s %s", f.checkOutcome(t, got[0]), f.checkOutcome(t, got[1]), f.checkOutcome(t, got[2]))
	}
}

func TestRegistryCheckDropsAnInvertedSuspensionPeriod(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, _, sub := f.companySubmission(t, nil)
	reg := matchingRegistration()
	reg.SuspendedFrom, reg.SuspendedUntil = time.Date(1994, 3, 31, 0, 0, 0, 0, time.UTC), time.Date(1993, 11, 1, 0, 0, 0, 0, time.UTC)
	f.registry.reply(reg, true, nil)
	f.runCheck(t, f.checkIDs(t, sub.ID)[0])
	c := f.adminView(t, sub.ID).RegistrationCheck
	if c == nil || c.Outcome != RegistrationFound || !c.Registration.SuspendedFrom.IsZero() || !c.Registration.SuspendedUntil.IsZero() {
		t.Fatalf("check=%+v", c)
	}
}

func TestLookupBusinessRegistrationThroughTheModule(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	reg := matchingRegistration()
	reg.StatusText = "核准設立，但已命令解散"
	reg.SuspendedFrom, reg.SuspendedUntil = time.Date(1994, 3, 31, 0, 0, 0, 0, time.UTC), time.Date(1993, 11, 1, 0, 0, 0, 0, time.UTC)
	f.registry.reply(reg, true, nil)
	got, found, err := f.module.LookupBusinessRegistration(ctx, taxIDOne)
	if err != nil || !found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	if got.Status != RegistrationStatusOrderedToDissolve || got.StatusText != "核准設立，但已命令解散" || !reflect.DeepEqual(got.Postal, &postaladdr.Address{RegionCode: "TW", PostalCode: "100", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"中山路２號"}}) ||
		!got.SuspendedFrom.IsZero() || !got.SuspendedUntil.IsZero() {
		t.Fatalf("registration=%+v", got)
	}
	f.registry.reply(gcis.Registration{}, false, nil)
	if _, found, err := f.module.LookupBusinessRegistration(ctx, taxIDOne); err != nil || found {
		t.Fatalf("查無：found=%v err=%v", found, err)
	}
	f.registry.reply(gcis.Registration{}, false, gcis.ErrUnavailable)
	if _, _, err := f.module.LookupBusinessRegistration(ctx, taxIDOne); apperr.KindOf(err) != apperr.KindUnavailable {
		t.Fatalf("不可用：%v", err)
	}
	f.registry.reply(gcis.Registration{}, false, errRegistryDown)
	if _, _, err := f.module.LookupBusinessRegistration(ctx, taxIDOne); !errors.Is(err, errRegistryDown) {
		t.Fatalf("沒有分類的錯誤：%v", err)
	}
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		if _, _, err := f.module.LookupBusinessRegistration(ctx, taxIDOne); apperr.KindOf(err) != apperr.KindFailedPrecondition {
			t.Errorf("transaction 內呼叫：%v", err)
		}
		return nil
	}))
}

func TestPendingFlagIgnoresThePreviousRoundsPendingCheck(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _, sub := f.companySubmission(t, nil)
	f.resubmit(t, accountID, sub)
	idList := f.checkIDs(t, sub.ID)
	f.registry.reply(gcis.Registration{}, false, gcis.ErrUnavailable)
	must(t, f.module.RunKYCRegistryCheck(ctx, idList[1], true))
	if f.checkOutcome(t, idList[0]) != "PENDING" {
		t.Fatal("測試前提：上一輪的查詢仍是 PENDING")
	}
	v := f.adminView(t, sub.ID)
	if v.RegistrationCheck == nil || v.RegistrationCheck.Seq != 2 || v.PendingRegistrationCheck != nil {
		t.Fatalf("check=%+v pending=%v", v.RegistrationCheck, (v.PendingRegistrationCheck != nil))
	}
	if _, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.kyc_registration_checks SET outcome='CANCELLED' WHERE check_id = $1", idList[1]); err != nil {
		t.Fatal(err)
	}
	if v := f.adminView(t, sub.ID); v.RegistrationCheck != nil || v.PendingRegistrationCheck != nil {
		t.Fatalf("上一輪的 PENDING 讓這一輪顯示查詢中：check=%+v pending=%v", v.RegistrationCheck, (v.PendingRegistrationCheck != nil))
	}
}

func TestAPendingCheckCarriesItsRequestTimeAndDeadline(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, _, sub := f.companySubmission(t, nil)
	p := f.adminView(t, sub.ID).PendingRegistrationCheck
	if p == nil || p.Outcome != RegistrationPending || p.Seq != 1 || !p.RequestedAt.Equal(f.now) || p.Deadline == nil {
		t.Fatalf("pending=%+v", p)
	}
	if got := p.Deadline.Sub(p.RequestedAt); got != 15*time.Minute {
		t.Fatalf("期限離要求時間 %v，預期 15 分鐘（建立查詢時寫下的 deadline_at）", got)
	}
	var stored time.Time
	must(t, f.db.Conn(context.Background()).QueryRow(context.Background(), "SELECT deadline_at FROM seller.kyc_registration_checks WHERE check_id = $1", p.ID).Scan(&stored))
	if !stored.Equal(*p.Deadline) {
		t.Fatalf("後台的期限不是資料列的 deadline_at：%v ≠ %v", p.Deadline, stored)
	}
	f.registry.reply(matchingRegistration(), true, nil)
	f.runCheck(t, f.checkIDs(t, sub.ID)[0])
	if c := f.adminView(t, sub.ID).RegistrationCheck; c == nil || c.Deadline != nil || !c.RequestedAt.Equal(p.RequestedAt) {
		t.Fatalf("check=%+v", c)
	}
}

func TestRequeryReturnsTheNewPendingCheckAndSupersedesTheRunningOne(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, _, sub := f.companySubmission(t, nil)
	first := f.checkIDs(t, sub.ID)[0]
	f.now = f.now.Add(7 * time.Minute)
	got, err := f.module.RequeryKYCRegistration(ctx, RequeryKYCRegistrationInput{ApplicationID: sub.ID, AdminID: idfixture.Admin(7)})
	must(t, err)
	if got.Seq != 2 || got.Outcome != RegistrationPending || !got.RequestedAt.Equal(f.now) || got.Deadline == nil || !got.Deadline.After(got.RequestedAt) {
		t.Fatalf("requery=%+v", got)
	}
	idList := f.checkIDs(t, sub.ID)
	if len(idList) != 2 || got.ID != idList[1] {
		t.Fatalf("ids=%v requery=%v", idList, got.ID)
	}
	if f.checkOutcome(t, first) != "CANCELLED" || f.checkOutcome(t, idList[1]) != "PENDING" {
		t.Fatalf("outcomes=%s %s", f.checkOutcome(t, first), f.checkOutcome(t, idList[1]))
	}
	if p := f.adminView(t, sub.ID).PendingRegistrationCheck; p == nil || p.Seq != 2 || !p.Deadline.Equal(*got.Deadline) {
		t.Fatalf("pending=%+v", p)
	}
}

func TestSweepClosesALostPendingCheckAsUnavailableOnlyAfterItsDeadline(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, _, sub := f.companySubmission(t, nil)
	id := f.checkIDs(t, sub.ID)[0]
	p := f.adminView(t, sub.ID).PendingRegistrationCheck
	requested, deadline := p.RequestedAt, *p.Deadline

	f.now = requested.Add(10 * time.Minute)
	expired, _, err := f.module.SweepKYCRegistryChecks(ctx)
	must(t, err)
	if expired != 0 || f.checkOutcome(t, id) != "PENDING" {
		t.Fatalf("期限之前被收掉了：expired=%d outcome=%s", expired, f.checkOutcome(t, id))
	}

	f.now = deadline.Add(-30 * time.Second)
	expired, _, err = f.module.SweepKYCRegistryChecks(ctx)
	must(t, err)
	if expired != 1 || f.checkOutcome(t, id) != "UNAVAILABLE" {
		t.Fatalf("期限到了仍不是終態：expired=%d outcome=%s", expired, f.checkOutcome(t, id))
	}
	view := f.adminView(t, sub.ID)
	if view.PendingRegistrationCheck != nil || view.RegistrationCheck == nil || view.RegistrationCheck.Outcome != RegistrationUnavailable ||
		view.RegistrationCheck.QueriedAt == nil || view.RegistrationCheck.Registration != nil {
		t.Fatalf("view check=%+v pending=%+v", view.RegistrationCheck, view.PendingRegistrationCheck)
	}
	expired, _, err = f.module.SweepKYCRegistryChecks(ctx)
	must(t, err)
	if expired != 0 {
		t.Fatalf("expired=%d", expired)
	}
}

func TestALateJobDoesNotOverwriteTheSweptTerminalState(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, _, sub := f.companySubmission(t, nil)
	id := f.checkIDs(t, sub.ID)[0]
	f.now = f.adminView(t, sub.ID).PendingRegistrationCheck.Deadline.Add(time.Minute)
	_, _, err := f.module.SweepKYCRegistryChecks(ctx)
	must(t, err)
	calls := f.registry.callCount()
	f.registry.reply(matchingRegistration(), true, nil)
	f.runCheck(t, id)
	if f.checkOutcome(t, id) != "UNAVAILABLE" || f.registry.callCount() != calls {
		t.Fatalf("outcome=%s calls=%d→%d", f.checkOutcome(t, id), calls, f.registry.callCount())
	}
}

func TestSweepRequeuesAnIdlePendingCheckWithTheSameUniqueKey(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, _, sub := f.companySubmission(t, nil)
	id := f.checkIDs(t, sub.ID)[0]
	before := f.jobs.count("seller.kyc_registry_check")

	f.now = f.now.Add(2 * time.Minute)
	_, resynced, err := f.module.SweepKYCRegistryChecks(ctx)
	must(t, err)
	if resynced != 0 || f.jobs.count("seller.kyc_registry_check") != before {
		t.Fatalf("剛排入的查詢被補排：resynced=%d", resynced)
	}

	f.now = f.now.Add(2 * time.Minute)
	_, resynced, err = f.module.SweepKYCRegistryChecks(ctx)
	must(t, err)
	if resynced != 1 || f.jobs.count("seller.kyc_registry_check") != before+1 {
		t.Fatalf("閒置的 PENDING 沒有補排：resynced=%d", resynced)
	}
	f.jobs.mu.Lock()
	defer f.jobs.mu.Unlock()
	last := f.jobs.args[len(f.jobs.args)-1]
	opts := f.jobs.opts[len(f.jobs.opts)-1]
	if args, ok := last.(interface{ Kind() string }); !ok || args.Kind() != "seller.kyc_registry_check" || !strings.Contains(fmt.Sprintf("%v", last), id.String()) {
		t.Fatalf("補排的不是同一筆查詢：%v", last)
	}
	if !opts.UniqueOpts.ByArgs {
		t.Fatalf("補排沒有唯一鍵：%+v", opts)
	}
}

func TestSweepCancelsAnExpiredPendingCheckThatIsNoLongerCurrent(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _, sub := f.companySubmission(t, nil)
	id := f.checkIDs(t, sub.ID)[0]
	deadline := *f.adminView(t, sub.ID).PendingRegistrationCheck.Deadline
	_, err := f.module.CancelKYC(ctx, CancelKYCInput{AccountID: accountID, ExpectedVersion: sub.Version})
	must(t, err)
	f.now = deadline
	expired, _, err := f.module.SweepKYCRegistryChecks(ctx)
	must(t, err)
	if expired != 1 || f.checkOutcome(t, id) != "CANCELLED" {
		t.Fatalf("expired=%d outcome=%s", expired, f.checkOutcome(t, id))
	}
}

func TestAJobThatRunsAfterTheDeadlineWritesUnavailableWithoutCallingTheRegistry(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, _, sub := f.companySubmission(t, nil)
	id := f.checkIDs(t, sub.ID)[0]
	deadline := *f.adminView(t, sub.ID).PendingRegistrationCheck.Deadline
	f.now = deadline.Add(-time.Second)
	f.registry.reply(matchingRegistration(), true, nil)
	f.registry.replies = nil
	f.registry.reply(gcis.Registration{}, false, gcis.ErrUnavailable)
	if err := f.module.RunKYCRegistryCheck(context.Background(), id, false); !errors.Is(err, gcis.ErrUnavailable) {
		t.Fatalf("期限之前應該呼叫並回錯誤讓 River 重試：%v", err)
	}
	calls := f.registry.callCount()
	if calls != 1 || f.checkOutcome(t, id) != "PENDING" {
		t.Fatalf("calls=%d outcome=%s", calls, f.checkOutcome(t, id))
	}
	f.now = deadline
	f.registry.reply(matchingRegistration(), true, nil)
	must(t, f.module.RunKYCRegistryCheck(context.Background(), id, false))
	if f.checkOutcome(t, id) != "UNAVAILABLE" || f.registry.callCount() != calls {
		t.Fatalf("outcome=%s calls=%d→%d", f.checkOutcome(t, id), calls, f.registry.callCount())
	}
	if v := f.adminView(t, sub.ID); v.PendingRegistrationCheck != nil || v.RegistrationCheck == nil || v.RegistrationCheck.Outcome != RegistrationUnavailable {
		t.Fatalf("view=%+v", v)
	}
}
