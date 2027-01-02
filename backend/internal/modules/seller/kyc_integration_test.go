//go:build integration

package seller_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/seal"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

const (
	taxIDOne = sellerfixture.TaxIDOne
	taxIDTwo = sellerfixture.TaxIDTwo
)

func individual() *KYCSellerType { return ptr(KYCIndividual) }

func kycDraft(accountID ids.AccountID) KYCDraftInput { return sellerfixture.KYCDraft(accountID) }

func companyDraft(accountID ids.AccountID, taxID string) KYCDraftInput {
	return sellerfixture.CompanyDraft(accountID, taxID)
}

func (f *fixture) savedDraft(t *testing.T, in KYCDraftInput) KYCApplication {
	t.Helper()
	return sellerfixture.SaveDraft(t, f.module, in)
}

func (f *fixture) submitted(t *testing.T) (ids.AccountID, Store, KYCApplication) {
	t.Helper()
	accountID, s := f.open(t)
	return accountID, s, sellerfixture.Submit(t, f.module, kycDraft(accountID))
}

func (f *fixture) submittedCompany(t *testing.T, taxID string) (ids.AccountID, Store, KYCApplication) {
	t.Helper()
	accountID, s := f.open(t)
	return accountID, s, sellerfixture.Submit(t, f.module, companyDraft(accountID, taxID))
}

func approve(f *fixture, a KYCApplication) error { return sellerfixture.Approve(f.module, a) }

func TestKYCDraftSubmitApproveFlow(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	submitted, approved := record[KYCSubmitted](f), record[KYCApproved](f)
	accountID, s := f.open(t)
	in := kycDraft(accountID)
	d := f.savedDraft(t, in)
	if d.Status != KYCStatusDraft || d.Version != 1 || d.StoreID != s.StoreID || d.AccountID != accountID || len(d.Documents) != 0 {
		t.Fatalf("draft=%+v", d)
	}
	if _, err := f.module.AdminKYCApplication(ctx, d.ID); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("admin read a draft: %v", err)
	}
	sub, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: d.Version})
	must(t, err)
	if sub.Status != KYCStatusSubmitted || sub.Version != 2 || sub.SubmittedAt == nil {
		t.Fatalf("submitted=%+v", sub)
	}
	storeBefore, err := f.module.Store(ctx, s.StoreID)
	must(t, err)
	if _, err := f.module.ApproveKYC(ctx, ApproveKYCInput{ApplicationID: d.ID, ExpectedVersion: sub.Version, AdminID: idfixture.Admin(9), Comment: "資料齊全"}); err != nil {
		t.Fatal(err)
	}
	admin, err := f.module.AdminKYCApplication(ctx, d.ID)
	must(t, err)
	if admin.Status != KYCStatusApproved || admin.DecidedAt == nil || len(admin.Reviews) != 2 {
		t.Fatalf("admin=%+v", admin)
	}
	submitReview, approveReview := admin.Reviews[0], admin.Reviews[1]
	if submitReview.ReviewerAdminID != nil || *approveReview.ReviewerAdminID != idfixture.Admin(9) || *approveReview.Reason != "資料齊全" {
		t.Fatalf("reviews=%+v", admin.Reviews)
	}
	if len(submitted.all()) != 1 || submitted.all()[0].EventID != submitReview.ID || submitted.all()[0].EventID[6]>>4 != 7 {
		t.Fatalf("submitted=%+v", submitted.all())
	}
	if len(approved.all()) != 1 || approved.all()[0].EventID != approveReview.ID || approved.all()[0].AccountID != accountID || approved.all()[0].StoreID != s.StoreID {
		t.Fatalf("approved=%+v", approved.all())
	}
	after, err := f.module.Store(ctx, s.StoreID)
	must(t, err)
	if after.Version != storeBefore.Version {
		t.Fatalf("store=%+v", after)
	}
	if err := approve(f, admin.KYCApplication); apperr.KindOf(err) != apperr.KindFailedPrecondition && apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("approve twice: %v", err)
	}
	if _, err := f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: accountID, ExpectedVersion: admin.Version, ProductType: ptr("水果")}); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("edit approved: %v", err)
	}
	if _, err := f.module.CancelKYC(ctx, CancelKYCInput{AccountID: accountID, ExpectedVersion: admin.Version}); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("cancel approved: %v", err)
	}
}

func TestKYCRejectThenResubmitReusesTheApplication(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	rejected := record[KYCRejected](f)
	accountID, _, sub := f.submitted(t)
	for name, reason := range map[string]string{"none": "", "blank": " \t ", "overlong": strings.Repeat("理", 1001)} {
		if _, err := f.module.RejectKYC(ctx, RejectKYCInput{ApplicationID: sub.ID, ExpectedVersion: sub.Version, AdminID: idfixture.Admin(9), Issues: anIssue(), Reason: reason}); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Fatalf("reject with a %s reason: %v", name, err)
		}
	}
	if _, err := f.module.RejectKYC(ctx, RejectKYCInput{ApplicationID: sub.ID, ExpectedVersion: sub.Version, Issues: anIssue(), Reason: "x"}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("reject without an admin: %v", err)
	}
	rej, err := f.module.RejectKYC(ctx, RejectKYCInput{
		ApplicationID: sub.ID, ExpectedVersion: sub.Version, AdminID: idfixture.Admin(9), Reason: "資料不完整",
		Issues: []KYCIssue{
			{Field: "product_type", Code: IssueMismatch, Message: "與營業項目不符"},
			{Field: "website_url", Code: IssueInvalid, Message: "網址打不開"},
		},
	})
	must(t, err)
	if rej.Status != KYCStatusRejected || len(rejected.all()) != 1 || rejected.all()[0].Reason != "資料不完整" || rejected.all()[0].AccountID != accountID {
		t.Fatalf("rejected=%+v events=%+v", rej, rejected.all())
	}
	mine, err := f.module.MyKYC(ctx, accountID)
	must(t, err)
	wantIssues := []KYCIssue{
		{Field: "product_type", Code: IssueMismatch, Message: "與營業項目不符"},
		{Field: "website_url", Code: IssueInvalid, Message: "網址打不開"},
	}
	if mine.LastRejection == nil || mine.LastRejection.Reason != "資料不完整" || !slices.Equal(mine.LastRejection.Issues, wantIssues) {
		t.Fatalf("last rejection=%+v", mine.LastRejection)
	}
	edited, err := f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: accountID, ExpectedVersion: rej.Version, ProductType: ptr("水果")})
	must(t, err)
	if edited.ID != sub.ID || edited.Status != KYCStatusDraft || edited.DecidedAt != nil || *edited.ProductType != "水果" {
		t.Fatalf("edited=%+v", edited)
	}
	if !slices.Equal(edited.OutstandingIssues, wantIssues[1:]) {
		t.Fatalf("outstanding=%+v", edited.OutstandingIssues)
	}
	if edited.LastRejection == nil || edited.LastRejection.Reason != "資料不完整" || !slices.Equal(edited.LastRejection.Issues, wantIssues) {
		t.Fatalf("save response last rejection=%+v", edited.LastRejection)
	}
	again, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: edited.Version})
	must(t, err)
	if again.Status != KYCStatusSubmitted || f.count(t, "SELECT count(*) FROM seller.kyc_applications") != 1 || f.count(t, "SELECT count(*) FROM seller.kyc_reviews") != 3 {
		t.Fatalf("again=%+v", again)
	}
	if again.LastRejection != nil || len(again.OutstandingIssues) != 0 {
		t.Fatalf("submit response last rejection=%+v outstanding=%+v", again.LastRejection, again.OutstandingIssues)
	}
	if after, err := f.module.MyKYC(ctx, accountID); err != nil || after.LastRejection != nil {
		t.Fatalf("MyKYC after resubmit=%+v err=%v", after.LastRejection, err)
	}
}

func TestKYCSubmitsDirectlyFromRejectedWithoutASave(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _, sub := f.submitted(t)
	if _, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: sub.Version}); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("submit while under review: %v", err)
	}
	rej, err := f.module.RejectKYC(ctx, RejectKYCInput{ApplicationID: sub.ID, ExpectedVersion: sub.Version, AdminID: idfixture.Admin(9), Issues: anIssue(), Reason: "資料不完整"})
	must(t, err)
	again, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: rej.Version})
	must(t, err)
	if again.ID != sub.ID || again.Status != KYCStatusSubmitted || again.DecidedAt != nil || again.LastRejection != nil ||
		f.count(t, "SELECT count(*) FROM seller.kyc_applications") != 1 || f.count(t, "SELECT count(*) FROM seller.kyc_reviews") != 3 {
		t.Fatalf("again=%+v", again)
	}
	if _, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: rej.Version}); apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("stale etag: %v", err)
	}
}

func TestKYCHasNoPersonalIdentityOrBankColumnsOrFields(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	forbidden := regexp.MustCompile(`id_card|idcard|bank|real_name|realname|english_name|englishname|birth|issue_date|issue_type|issue_place|slot|reveal|tax_id_hash`)
	rows, err := f.db.Conn(ctx).Query(ctx, `SELECT table_name, column_name FROM information_schema.columns
		WHERE table_schema = 'seller' AND table_name IN ('kyc_applications', 'kyc_documents', 'kyc_document_accesses', 'kyc_reviews', 'kyc_review_issues', 'kyc_registration_checks')`)
	must(t, err)
	defer rows.Close()
	seen := 0
	for rows.Next() {
		var table, column string
		must(t, rows.Scan(&table, &column))
		seen++
		if forbidden.MatchString(strings.ToLower(column)) {
			t.Errorf("seller.%s.%s 是平台不再收集的資料", table, column)
		}
	}
	must(t, rows.Err())
	if seen == 0 {
		t.Fatal("information_schema 沒有讀到 KYC 的欄位，測試空轉")
	}
	var gone int64
	must(t, f.db.Conn(ctx).QueryRow(ctx, `SELECT count(*) FROM information_schema.tables WHERE table_schema = 'seller' AND table_name IN ('kyc_reveals', 'kyc_identity_hashes')`).Scan(&gone))
	if gone != 0 {
		t.Errorf("kyc_reveals 與 kyc_identity_hashes 應該已刪除：%d", gone)
	}
	var walk func(path string, typ reflect.Type, seen map[reflect.Type]bool)
	walk = func(path string, typ reflect.Type, visited map[reflect.Type]bool) {
		for typ.Kind() == reflect.Pointer || typ.Kind() == reflect.Slice {
			typ = typ.Elem()
		}
		if typ.Kind() != reflect.Struct || visited[typ] {
			return
		}
		visited[typ] = true
		for i := range typ.NumField() {
			field := typ.Field(i)
			if forbidden.MatchString(strings.ToLower(field.Name)) {
				t.Errorf("%s.%s 是平台不再收集的資料", path, field.Name)
			}
			walk(path+"."+field.Name, field.Type, visited)
		}
	}
	for name, v := range map[string]any{
		"KYCDraftInput": KYCDraftInput{}, "KYCApplication": KYCApplication{}, "KYCAdminApplication": KYCAdminApplication{}, "KYCDocumentAccess": KYCDocumentAccess{},
	} {
		walk(name, reflect.TypeOf(v), map[reflect.Type]bool{})
	}
}

func TestKYCInvalidDatesAreRejectedNotKept(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _ := f.open(t)
	bad := companyDraft(accountID, taxIDOne)
	bad.CompanyRegisterDate = ptr("2026-02-30")
	if _, err := f.module.SaveKYCDraft(ctx, bad); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("create with a bad date: %v", err)
	}
	if n := f.count(t, "SELECT count(*) FROM seller.kyc_applications"); n != 0 {
		t.Fatalf("a rejected draft was written: %d", n)
	}
	good := companyDraft(accountID, taxIDOne)
	good.CompanyRegisterDate = ptr("2015-03-04")
	d := f.savedDraft(t, good)
	for name, value := range map[string]string{
		"not a date": "yesterday", "wrong order": "06-05-1990", "ROC year": "079-05-06", "nonexistent day": "2025-02-29",
		"future": "2026-10-02", "before 1900": "1899-12-31",
	} {
		in := KYCDraftInput{AccountID: accountID, ExpectedVersion: d.Version, CompanyRegisterDate: ptr(value), CompanyName: ptr("被誤寫的名字")}
		if _, err := f.module.SaveKYCDraft(ctx, in); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("CompanyRegisterDate %s = %q 應該被拒絕：%v", name, value, err)
		}
	}
	mine, err := f.module.MyKYC(ctx, accountID)
	must(t, err)
	if mine.Version != d.Version || *mine.CompanyRegisterDate != "2015-03-04" || *mine.CompanyName != "範例小農有限公司" {
		t.Fatalf("a rejected update changed the draft: %+v", mine)
	}
	ok, err := f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: accountID, ExpectedVersion: d.Version, CompanyRegisterDate: ptr("2026-10-01")})
	must(t, err)
	if *ok.CompanyRegisterDate != "2026-10-01" {
		t.Fatalf("register date=%v", ok.CompanyRegisterDate)
	}
}

func TestOneOpenKYCApplicationPerStoreIsEnforcedByTheDatabase(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	d := f.savedDraft(t, kycDraft(accountID))
	insert := "INSERT INTO seller.kyc_applications (application_id, store_id, seller_type, status, submission_seq, created_at, updated_at) VALUES (uuidv7(), $1, 'INDIVIDUAL', $2::text, CASE WHEN $2::text = 'DRAFT' THEN 0 ELSE 1 END, now(), now())"
	for _, status := range []string{"DRAFT", "SUBMITTED"} {
		if _, err := f.db.Conn(ctx).Exec(ctx, insert, s.StoreID, status); err == nil {
			t.Fatalf("a second %s application for the same store was accepted", status)
		}
	}
	if _, err := f.module.SaveKYCDraft(ctx, kycDraft(accountID)); apperr.KindOf(err) != apperr.KindAlreadyExists {
		t.Fatalf("create twice: %v", err)
	}
	cancelled, err := f.module.CancelKYC(ctx, CancelKYCInput{AccountID: accountID, ExpectedVersion: d.Version, Reason: "改天再填"})
	must(t, err)
	if cancelled.Status != KYCStatusCancelled {
		t.Fatalf("cancelled=%+v", cancelled)
	}
	again := f.savedDraft(t, kycDraft(accountID))
	if again.ID == d.ID || again.Version != 1 {
		t.Fatalf("again=%+v", again)
	}
	if n := f.count(t, "SELECT count(*) FROM seller.kyc_applications WHERE status <> 'CANCELLED'"); n != 1 {
		t.Fatalf("open applications=%d", n)
	}
}

func TestKYCApproveAndRejectAreSerialisedUnderTheLock(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s, sub := f.submitted(t)
	holder, err := f.db.Pool().Begin(ctx)
	must(t, err)
	defer func() { _ = holder.Rollback(ctx) }()
	_, err = holder.Exec(ctx, "SELECT 1 FROM seller.stores WHERE store_id=$1 FOR UPDATE", s.StoreID)
	must(t, err)
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, decide := range []func() error{
		func() error { return approve(f, sub) },
		func() error {
			_, err := f.module.RejectKYC(ctx, RejectKYCInput{ApplicationID: sub.ID, ExpectedVersion: sub.Version, AdminID: idfixture.Admin(10), Issues: anIssue(), Reason: "資料不符"})
			return err
		},
	} {
		wg.Add(1)
		go func() { defer wg.Done(); results <- decide() }()
	}
	f.waitForLockWaiters(t, 2)
	must(t, holder.Commit(ctx))
	wg.Wait()
	close(results)
	var won, lost int
	for err := range results {
		switch {
		case err == nil:
			won++
		case apperr.KindOf(err) == apperr.KindFailedPrecondition || apperr.KindOf(err) == apperr.KindVersionConflict:
			lost++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if won != 1 || lost != 1 {
		t.Fatalf("won=%d lost=%d", won, lost)
	}
	if n := f.count(t, "SELECT count(*) FROM seller.kyc_reviews WHERE action IN ('APPROVE', 'REJECT')"); n != 1 {
		t.Fatalf("decisions=%d", n)
	}
}

func TestKYCStaleVersionsConflict(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _, sub := f.submitted(t)
	for name, err := range map[string]error{
		"approve": func() error {
			_, err := f.module.ApproveKYC(ctx, ApproveKYCInput{ApplicationID: sub.ID, ExpectedVersion: sub.Version - 1, AdminID: idfixture.Admin(9)})
			return err
		}(),
		"reject": func() error {
			_, err := f.module.RejectKYC(ctx, RejectKYCInput{ApplicationID: sub.ID, ExpectedVersion: 0, AdminID: idfixture.Admin(9), Issues: anIssue(), Reason: "x"})
			return err
		}(),
		"cancel": func() error {
			_, err := f.module.CancelKYC(ctx, CancelKYCInput{AccountID: accountID, ExpectedVersion: sub.Version + 1})
			return err
		}(),
	} {
		if apperr.KindOf(err) != apperr.KindVersionConflict {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestKYCApproveRejectsASuspendedApplicant(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s, sub := f.submitted(t)
	sanction := f.suspend(t, s.StoreID)
	err := approve(f, sub)
	if apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("approve while suspended: %v", err)
	}
	if got, err := f.module.AdminKYCApplication(ctx, sub.ID); err != nil || got.Status != KYCStatusSubmitted {
		t.Fatalf("status=%v err=%v", got.Status, err)
	}
	_, err = f.lift(ctx, sanction)
	must(t, err)
	if err := approve(f, sub); err != nil {
		t.Fatalf("approve after the sanction was lifted: %v", err)
	}
}

func TestKYCIdentityMatchBlocksAcrossAccounts(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	bAccount, bStore := f.open(t)
	f.savedDraft(t, companyDraft(bAccount, taxIDOne))
	f.suspend(t, bStore.StoreID)
	if n := f.count(t, "SELECT count(*) FROM seller.measure_identities"); n != 1 {
		t.Fatalf("snapshot rows=%d（統編一列）", n)
	}
	accountID, _ := f.open(t)
	d := f.savedDraft(t, companyDraft(accountID, taxIDOne))
	_, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: d.Version})
	if apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("同一個統編：err=%v", err)
	}
	if m := err.Error() + errsentence.Of(err); strings.Contains(m, "統") || strings.Contains(m, "停權") {
		t.Fatalf("錯誤不能透露命中的欄位或原因：%q", m)
	}
	for name, draft := range map[string]func(ids.AccountID) KYCDraftInput{
		"不相干的統編": func(a ids.AccountID) KYCDraftInput { return companyDraft(a, taxIDTwo) },
		"個人賣家":   func(a ids.AccountID) KYCDraftInput { return kycDraft(a) },
	} {
		accountID, _ := f.open(t)
		d := f.savedDraft(t, draft(accountID))
		if _, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: d.Version}); err != nil {
			t.Fatalf("%s：%v", name, err)
		}
	}
}

func TestKYCApproveRechecksTheIdentityInsideTheTransaction(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	bAccount, bStore := f.open(t)
	f.savedDraft(t, companyDraft(bAccount, taxIDOne))
	_, _, sub := f.submittedCompany(t, taxIDOne)
	f.suspend(t, bStore.StoreID)
	err := approve(f, sub)
	if apperr.KindOf(err) != apperr.KindFailedPrecondition || strings.Contains(err.Error(), "統編") || strings.Contains(errsentence.Of(err), "統編") {
		t.Fatalf("approve: %v", err)
	}
	if got, err := f.module.AdminKYCApplication(ctx, sub.ID); err != nil || got.Status != KYCStatusSubmitted {
		t.Fatalf("status=%v err=%v", got.Status, err)
	}
}

func TestKYCLiftedOrExpiredSanctionNoLongerBlocksAndItsSnapshotIsDeleted(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	blockedSubmit := func(taxID string) bool {
		accountID, _ := f.open(t)
		d := f.savedDraft(t, companyDraft(accountID, taxID))
		_, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: d.Version})
		return err != nil
	}
	aAccount, aStore := f.open(t)
	f.savedDraft(t, companyDraft(aAccount, taxIDOne))
	sanction := f.suspend(t, aStore.StoreID)
	if !blockedSubmit(taxIDOne) || f.count(t, "SELECT count(*) FROM seller.measure_identities") == 0 {
		t.Fatal("停權中的統編應該被擋，快照應該存在")
	}
	_, err := f.lift(ctx, sanction)
	must(t, err)
	f.reconcile(t)
	if n := f.count(t, "SELECT count(*) FROM seller.measure_identities"); n != 0 {
		t.Fatalf("解除後對帳沒有清掉快照：%d", n)
	}
	if blockedSubmit(taxIDOne) {
		t.Fatal("解除後不該再擋")
	}
	bAccount, bStore := f.open(t)
	f.savedDraft(t, companyDraft(bAccount, taxIDTwo))
	endsAt := f.now.Add(48 * time.Hour)
	violation := f.violate(t, bStore.StoreID, &endsAt)
	if n := f.count(t, "SELECT count(*) FROM seller.measure_identities"); n != 1 {
		t.Fatalf("違規的處分也要有快照（統編）：%d", n)
	}
	if !blockedSubmit(taxIDTwo) {
		t.Fatal("違規停權中的統編應該被擋")
	}
	f.now = endsAt.Add(time.Minute)
	if n := f.count(t, "SELECT count(*) FROM seller.measure_identities"); n != 1 {
		t.Fatalf("job 還沒跑，快照還在：%d", n)
	}
	if blockedSubmit(taxIDTwo) {
		t.Fatal("處分到期之後不該再擋（不能等 job）")
	}
	must(t, f.module.ExpireMeasure(ctx, violation.ID, endsAt))
	if n := f.count(t, "SELECT count(*) FROM seller.measure_identities"); n != 1 {
		t.Fatalf("到期工作不清快照，清除只在對帳：%d", n)
	}
	f.reconcile(t)
	if n := f.count(t, "SELECT count(*) FROM seller.measure_identities"); n != 0 {
		t.Fatalf("對帳之後快照還在：%d", n)
	}
}

func TestReconcileDeletesSnapshotsOfEndedSanctions(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _ := f.open(t)
	f.savedDraft(t, kycDraft(accountID))
	_, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	var storeID ids.StoreID
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT store_id FROM seller.stores WHERE account_id=$1", accountID).Scan(&storeID))
	f.insertEndedRisk(t, storeID)
	if _, err := f.module.ReconcileSuspensions(ctx); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, "SELECT count(*) FROM seller.measure_identities"); n != 0 {
		t.Fatalf("snapshots left: %d", n)
	}
}

func TestKYCSchemaConstraints(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _ := f.open(t)
	f.savedDraft(t, kycDraft(accountID))
	for name, query := range map[string]string{
		"submitted company without its registration data": "UPDATE seller.kyc_applications SET status='SUBMITTED', submitted_at=now(), submission_seq=1, seller_type='COMPANY', company_name=NULL",
		"submitted without a submission seq":              "UPDATE seller.kyc_applications SET status='SUBMITTED', submitted_at=now()",
		"a negative submission seq":                       "UPDATE seller.kyc_applications SET submission_seq=-1",
		"individual with company fields":                  "UPDATE seller.kyc_applications SET company_name='x'",
		"individual with a tax id":                        "UPDATE seller.kyc_applications SET tax_id='33330333'",
		"website without a scheme":                        "UPDATE seller.kyc_applications SET website_url='farm.example.com'",
		"approved without a decision time":                "UPDATE seller.kyc_applications SET status='APPROVED', submission_seq=1",
		"landline as mobile":                              "UPDATE seller.stores SET contact_mobile='0229010572'",
		"unknown status":                                  "UPDATE seller.kyc_applications SET status='FORWARDED'",
		"document position out of range":                  "INSERT INTO seller.kyc_documents (application_id, position, asset_id, object_key) SELECT application_id, 10, uuidv7(), 'k' FROM seller.kyc_applications",
		"review without a reviewer":                       "INSERT INTO seller.kyc_reviews (review_id, application_id, action, decided_at) SELECT uuidv7(), application_id, 'APPROVE', now() FROM seller.kyc_applications",
		"reject without a reason":                         "INSERT INTO seller.kyc_reviews (review_id, application_id, action, reviewer_admin_id, decided_at) SELECT uuidv7(), application_id, 'REJECT', '00000000-0000-7000-8000-000000000001', now() FROM seller.kyc_applications",
		"retired rebind action":                           "INSERT INTO seller.kyc_reviews (review_id, application_id, action, reviewer_admin_id, decided_at) SELECT uuidv7(), application_id, 'REBIND', '00000000-0000-7000-8000-000000000001', now() FROM seller.kyc_applications",
		"seller action with a reviewer":                   "INSERT INTO seller.kyc_reviews (review_id, application_id, action, reviewer_admin_id, decided_at) SELECT uuidv7(), application_id, 'SUBMIT', '00000000-0000-7000-8000-000000000001', now() FROM seller.kyc_applications",
	} {
		_, err := f.db.Conn(ctx).Exec(ctx, query)
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "23514" {
			t.Errorf("%s 應該被 CHECK 擋下（23514）：%v", name, err)
		}
	}
	if _, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.kyc_applications SET product_type=NULL"); err != nil {
		t.Errorf("草稿不受送出時的必填限制：%v", err)
	}
	companyAccount, companyStore := f.open(t)
	f.savedDraft(t, companyDraft(companyAccount, taxIDOne))
	const submit = "UPDATE seller.kyc_applications SET status='SUBMITTED', submitted_at=now(), submission_seq=1%s WHERE store_id=$1"
	for name, extra := range map[string]string{
		"company submitted without a tax id":       ", tax_id=NULL",
		"company with a malformed tax id":          ", tax_id='1234'",
		"company submitted without a company name": ", company_name=NULL",
	} {
		if _, err := f.db.Conn(ctx).Exec(ctx, fmt.Sprintf(submit, extra), companyStore.StoreID); err == nil {
			t.Errorf("%s 應該被 CHECK 擋下", name)
		}
	}
	if _, err := f.db.Conn(ctx).Exec(ctx, fmt.Sprintf(submit, ""), companyStore.StoreID); err != nil {
		t.Errorf("公司賣家有公司名稱、統編與收款聯絡信箱就能送出：%v", err)
	}
}

func TestKYCChecksMatchGo(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	strs := func(n int, at func(int) string) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = at(i)
		}
		return out
	}
	statuses, types, actions, kinds := KYCStatusValues(), model.KYCSellerTypeValues(), model.ReviewActionValues(), model.SanctionIdentityKindValues()
	for constraint, want := range map[string][]string{
		"kyc_applications_status_check":      strs(len(statuses), func(i int) string { return string(statuses[i]) }),
		"kyc_applications_seller_type_check": strs(len(types), func(i int) string { return string(types[i]) }),
		"kyc_reviews_action_check":           strs(len(actions), func(i int) string { return string(actions[i]) }),
		"measure_identities_kind_check":      strs(len(kinds), func(i int) string { return string(kinds[i]) }),
	} {
		var def string
		must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname=$1", constraint).Scan(&def))
		for _, v := range want {
			if !strings.Contains(def, "'"+v+"'") {
				t.Errorf("%s 缺 %s：%s", constraint, v, def)
			}
		}
		if got := strings.Count(def, "'") / 2; got != len(want) {
			t.Errorf("%s 的值數 %d 與 Go 的 %d 不同：%s", constraint, got, len(want), def)
		}
	}
}

func TestKYCDocumentsAreConfirmedWithTheApplicationAndReplacedOnesMarkedDeleted(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _ := f.open(t)
	tokens, assets := f.stageDocs(t, accountID, 4)
	in := companyDraft(accountID, taxIDOne)
	in.CompanyDocuments = &[]KYCDocumentRef{{StagedToken: tokens[0]}, {StagedToken: tokens[1]}}
	d := f.savedDraft(t, in)
	if len(d.Documents) != 2 || d.Documents[0].AssetID != assets[0].String() || d.Documents[1].AssetID != assets[1].String() {
		t.Fatalf("documents=%+v", d.Documents)
	}
	f.wantAsset(t, assets[0], "ACTIVE")
	f.wantAsset(t, assets[1], "ACTIVE")
	f.wantAsset(t, assets[2], "STAGED")
	swapped, err := f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: accountID, ExpectedVersion: d.Version, CompanyDocuments: &[]KYCDocumentRef{{AssetID: assets[0].String()}, {StagedToken: tokens[2]}}})
	must(t, err)
	var got []string
	for _, doc := range swapped.Documents {
		got = append(got, doc.AssetID)
	}
	if !slices.Equal(got, []string{assets[0].String(), assets[2].String()}) {
		t.Fatalf("documents=%+v", swapped.Documents)
	}
	f.wantAsset(t, assets[0], "ACTIVE")
	f.wantAsset(t, assets[1], "DELETING")
	f.wantAsset(t, assets[2], "ACTIVE")
	_, err = f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: accountID, ExpectedVersion: swapped.Version, CompanyDocuments: &[]KYCDocumentRef{{AssetID: assets[0].String()}, {AssetID: assets[1].String()}}})
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("deleted document written back by asset id: %v", err)
	}
	_, err = f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: accountID, ExpectedVersion: swapped.Version, CompanyDocuments: &[]KYCDocumentRef{{AssetID: assets[0].String()}, {StagedToken: tokens[1]}}})
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("deleted document written back by token: %v", err)
	}
	_, err = f.module.CancelKYC(ctx, CancelKYCInput{AccountID: accountID, ExpectedVersion: swapped.Version})
	must(t, err)
	f.wantAsset(t, assets[0], "DELETING")
	f.wantAsset(t, assets[2], "DELETING")
	individualAccount, _ := f.open(t)
	individualDraft := f.savedDraft(t, kycDraft(individualAccount))
	individualTokens, individualAssets := f.stageDocs(t, individualAccount, 1)
	if _, err := f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: individualAccount, ExpectedVersion: individualDraft.Version, CompanyDocuments: &[]KYCDocumentRef{{StagedToken: individualTokens[0]}}}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("company document for an individual: %v", err)
	}
	f.wantAsset(t, individualAssets[0], "STAGED")
}

func TestKYCAuthorizationFollowsTheAccountsCurrentStore(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	stranger := f.account(t)
	if _, err := f.module.SaveKYCDraft(ctx, kycDraft(stranger)); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("an account without a store: %v", err)
	}
	if _, err := f.module.MyKYC(ctx, stranger); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("my kyc without a store: %v", err)
	}
	owner, s := f.open(t)
	d := f.savedDraft(t, kycDraft(owner))
	if _, err := f.module.MyKYC(ctx, owner); err != nil {
		t.Fatal(err)
	}
	other, _ := f.open(t)
	if _, err := f.module.MyKYC(ctx, other); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("another store's application: %v", err)
	}
	sanction := f.suspend(t, s.StoreID)
	if _, err := f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: owner, ExpectedVersion: d.Version, ProductType: ptr("水果")}); apperr.KindOf(err) != apperr.KindPermissionDenied {
		t.Fatalf("suspended seller edits: %v", err)
	}
	if _, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: owner, ExpectedVersion: d.Version}); apperr.KindOf(err) != apperr.KindPermissionDenied {
		t.Fatalf("suspended seller submits: %v", err)
	}
	if _, err := f.module.MyKYC(ctx, owner); err != nil {
		t.Fatalf("a suspended seller can still read: %v", err)
	}
	_, err := f.lift(ctx, sanction)
	must(t, err)
	_, err = sellerfixture.Close(ctx, f.db, f.module, owner)
	must(t, err)
	if _, err := f.module.MyKYC(ctx, owner); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("a closed stint's application is not reachable: %v", err)
	}
	_, err = f.module.Apply(ctx, validApply(owner))
	must(t, err)
	if _, err := f.module.MyKYC(ctx, owner); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("the new stint inherits the old application: %v", err)
	}
}

func TestKYCSwitchingSellerTypeClearsTheOtherTypesFields(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _ := f.open(t)
	d := f.savedDraft(t, companyDraft(accountID, taxIDOne))
	if *d.TaxID != taxIDOne || *d.CompanyName == "" {
		t.Fatalf("company draft=%+v", d)
	}
	ind, err := f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: accountID, ExpectedVersion: d.Version, SellerType: individual()})
	must(t, err)
	if ind.TaxID != nil || ind.CompanyName != nil || ind.CompanyRegisterDate != nil || ind.CompanyPhone != nil || ind.ProductType == nil {
		t.Fatalf("individual draft=%+v", ind)
	}
	if n := f.count(t, "SELECT count(*) FROM seller.account_identity_hashes WHERE account_id = $1 AND field = 'TAX_ID'", accountID); n != 0 {
		t.Fatalf("換成個人之後統編的防詐列要修剪：%d", n)
	}
}

func TestKYCSwitchingToIndividualRetiresTheCompanyDocuments(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _ := f.open(t)
	tokens, assets := f.stageDocs(t, accountID, 2)
	in := companyDraft(accountID, taxIDOne)
	in.CompanyDocuments = &[]KYCDocumentRef{{StagedToken: tokens[0]}, {StagedToken: tokens[1]}}
	d := f.savedDraft(t, in)
	f.wantAsset(t, assets[0], "ACTIVE")
	f.wantAsset(t, assets[1], "ACTIVE")
	ind, err := f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: accountID, ExpectedVersion: d.Version, SellerType: individual()})
	must(t, err)
	if len(ind.Documents) != 0 {
		t.Fatalf("documents=%+v", ind.Documents)
	}
	f.wantAsset(t, assets[0], "DELETING")
	f.wantAsset(t, assets[1], "DELETING")
}

func TestKYCInputValidation(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _ := f.open(t)
	d := f.savedDraft(t, kycDraft(accountID))
	for name, in := range map[string]KYCDraftInput{
		"bad website":            {WebsiteURL: ptr("ftp://x")},
		"unknown seller type":    {SellerType: ptr(KYCSellerType("GOV"))},
		"company field on indiv": {CompanyName: ptr("x")},
	} {
		in.AccountID, in.ExpectedVersion = accountID, d.Version
		if _, err := f.module.SaveKYCDraft(ctx, in); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：%v", name, err)
		}
	}
	blank, _ := f.open(t)
	minimal := f.savedDraft(t, KYCDraftInput{AccountID: blank, SellerType: ptr(KYCCompany)})
	_, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: blank, ExpectedVersion: minimal.Version})
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindInvalidInput || len(ae.FieldViolations()) != 2 {
		t.Fatalf("submit an empty draft: %v", err)
	}
}

func TestAdminKYCListFiltersAndPaginates(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	names := []string{"王大明農場", "王小明農場", "李100%農場", "李1000農場", "陳_x農場", "陳ax農場"}
	for _, name := range names {
		accountID, s := f.open(t)
		_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.stores SET store_name = $1 WHERE store_id = $2", name, s.StoreID)
		must(t, err)
		d := f.savedDraft(t, kycDraft(accountID))
		f.now = f.now.Add(time.Minute)
		_, err = f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: d.Version})
		must(t, err)
	}
	draftAccount, _ := f.open(t)
	f.savedDraft(t, kycDraft(draftAccount))
	all := collectKYC(t, f, KYCListInput{PageSize: 2})
	if len(all) != 6 {
		t.Fatalf("all=%d（草稿不該在清單）", len(all))
	}
	for i := 1; i < len(all); i++ {
		if !all[i-1].SubmittedAt.After(*all[i].SubmittedAt) {
			t.Fatalf("not newest first: %v %v", all[i-1].SubmittedAt, all[i].SubmittedAt)
		}
	}
	if got := collectKYC(t, f, KYCListInput{Query: "王"}); len(got) != 2 {
		t.Fatalf("王 = %d", len(got))
	}
	if got := collectKYC(t, f, KYCListInput{Query: "100%"}); len(got) != 1 || *got[0].StoreName != "李100%農場" {
		t.Fatalf("100%% = %+v", got)
	}
	if got := collectKYC(t, f, KYCListInput{Query: "_x"}); len(got) != 1 || *got[0].StoreName != "陳_x農場" {
		t.Fatalf("_x = %+v", got)
	}
	if got := collectKYC(t, f, KYCListInput{Status: ptr(KYCStatusApproved)}); len(got) != 0 {
		t.Fatalf("approved = %d", len(got))
	}
	if got := collectKYC(t, f, KYCListInput{Status: ptr(KYCStatusSubmitted)}); len(got) != 6 {
		t.Fatalf("submitted = %d", len(got))
	}
	for _, bad := range []KYCStatus{KYCStatusDraft, "FORWARDED", ""} {
		if _, err := f.module.AdminKYCApplications(ctx, KYCListInput{Status: &bad}); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Fatalf("status %q: %v", bad, err)
		}
	}
}

func TestAdminKYCQueueIsOrderedBySubmitTime(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	var drafts []KYCApplication
	var accounts []ids.AccountID
	for range 4 {
		accountID, _ := f.open(t)
		drafts = append(drafts, f.savedDraft(t, kycDraft(accountID)))
		accounts = append(accounts, accountID)
		f.now = f.now.Add(time.Minute)
	}
	submitAt := func(i int) KYCApplication {
		a, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accounts[i], ExpectedVersion: drafts[i].Version})
		must(t, err)
		return a
	}
	base := f.now
	f.now = base
	third := submitAt(3)
	f.now = base.Add(time.Hour)
	second := submitAt(1)
	f.now = base.Add(2 * time.Hour)
	tieA, tieB := submitAt(0), submitAt(2)
	oldest := collectKYC(t, f, KYCListInput{Status: ptr(KYCStatusSubmitted), PageSize: 1})
	ids := func(items []KYCApplication) []uuid.UUID {
		out := make([]uuid.UUID, len(items))
		for i, item := range items {
			out[i] = item.ID
		}
		return out
	}
	tie := []KYCApplication{tieA, tieB}
	slices.SortFunc(tie, func(a, b KYCApplication) int { return bytes.Compare(a.ID[:], b.ID[:]) })
	want := ids(append([]KYCApplication{third, second}, tie...))
	if got := ids(oldest); !slices.Equal(got, want) {
		t.Fatalf("審核中的佇列要舊到新（同刻以申請 ID 升冪）：got=%v want=%v", got, want)
	}
	newest := ids(collectKYC(t, f, KYCListInput{PageSize: 3}))
	slices.Reverse(want)
	if !slices.Equal(newest, want) {
		t.Fatalf("沒有篩選要新到舊：got=%v want=%v", newest, want)
	}
	if _, err := f.module.ApproveKYC(ctx, ApproveKYCInput{ApplicationID: third.ID, ExpectedVersion: third.Version, AdminID: idfixture.Admin(9)}); err != nil {
		t.Fatal(err)
	}
	f.now = base.Add(3 * time.Hour)
	if _, err := f.module.ApproveKYC(ctx, ApproveKYCInput{ApplicationID: second.ID, ExpectedVersion: second.Version, AdminID: idfixture.Admin(9)}); err != nil {
		t.Fatal(err)
	}
	if got := ids(collectKYC(t, f, KYCListInput{Status: ptr(KYCStatusSubmitted)})); len(got) != 2 {
		t.Fatalf("approved ones must leave the queue: %v", got)
	}
	approved := collectKYC(t, f, KYCListInput{Status: ptr(KYCStatusApproved), PageSize: 1})
	if len(approved) != 2 || approved[0].ID != second.ID || approved[1].ID != third.ID {
		t.Fatalf("approved list = %v", ids(approved))
	}
	accountID, _ := f.open(t)
	d := f.savedDraft(t, kycDraft(accountID))
	if _, err := f.module.CancelKYC(ctx, CancelKYCInput{AccountID: accountID, ExpectedVersion: d.Version}); err != nil {
		t.Fatal(err)
	}
	if got := collectKYC(t, f, KYCListInput{Status: ptr(KYCStatusCancelled)}); len(got) != 0 {
		t.Fatalf("a cancelled draft never entered the queue: %d", len(got))
	}
	if got := collectKYC(t, f, KYCListInput{}); len(got) != 4 {
		t.Fatalf("all = %d", len(got))
	}
	cancelAccount, _ := f.open(t)
	cd := f.savedDraft(t, kycDraft(cancelAccount))
	cs, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: cancelAccount, ExpectedVersion: cd.Version})
	must(t, err)
	if _, err := f.module.CancelKYC(ctx, CancelKYCInput{AccountID: cancelAccount, ExpectedVersion: cs.Version, Reason: "改天再申請"}); err != nil {
		t.Fatal(err)
	}
	if got := collectKYC(t, f, KYCListInput{Status: ptr(KYCStatusCancelled)}); len(got) != 1 {
		t.Fatalf("a submitted-then-cancelled application is listed: %d", len(got))
	}
}

func TestAdminKYCListSearchesCompanyNameAndTaxID(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _ := f.open(t)
	d := f.savedDraft(t, companyDraft(accountID, taxIDOne))
	sub, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: d.Version})
	must(t, err)
	otherAccount, otherStore := f.open(t)
	_, err = f.db.Conn(ctx).Exec(ctx, "UPDATE seller.stores SET store_name = '個人農場' WHERE store_id = $1", otherStore.StoreID)
	must(t, err)
	other := f.savedDraft(t, kycDraft(otherAccount))
	_, err = f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: otherAccount, ExpectedVersion: other.Version})
	must(t, err)
	for query, want := range map[string]int{"範例小農": 1, "範例小農有限公司": 1, taxIDOne: 1, taxIDOne[:4]: 1, "沒有這個": 0, "": 2, "個人農場": 1, "王小明": 0} {
		got := collectKYC(t, f, KYCListInput{Query: query})
		if len(got) != want {
			t.Errorf("%q → %d，要 %d", query, len(got), want)
		}
		if want == 1 && query != "個人農場" && got[0].ID != sub.ID {
			t.Errorf("%q → %v", query, got[0].ID)
		}
	}
}

func collectKYC(t *testing.T, f *fixture, in KYCListInput) []KYCApplication {
	t.Helper()
	var out []KYCApplication
	seen := map[uuid.UUID]bool{}
	for {
		page, err := f.module.AdminKYCApplications(context.Background(), in)
		must(t, err)
		for _, item := range page.Items {
			if seen[item.ID] {
				t.Fatalf("duplicate %v", item.ID)
			}
			seen[item.ID] = true
			out = append(out, item)
		}
		if page.Next == nil {
			return out
		}
		in.After = page.Next
	}
}

func TestKYCSubmitAndCancelRecheckTheCapabilityInsideTheLock(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		run  func(f *fixture, accountID ids.AccountID, a KYCApplication) error
	}{
		{"submit", func(f *fixture, accountID ids.AccountID, a KYCApplication) error {
			_, err := f.module.SubmitKYC(context.Background(), SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: a.Version})
			return err
		}},
		{"cancel", func(f *fixture, accountID ids.AccountID, a KYCApplication) error {
			_, err := f.module.CancelKYC(context.Background(), CancelKYCInput{AccountID: accountID, ExpectedVersion: a.Version})
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := setup(t)
			ctx := context.Background()
			accountID, s := f.open(t)
			draft := f.savedDraft(t, kycDraft(accountID))
			holder, err := f.db.Pool().Begin(ctx)
			must(t, err)
			defer func() { _ = holder.Rollback(ctx) }()
			_, err = holder.Exec(ctx, "SELECT 1 FROM seller.stores WHERE store_id=$1 FOR UPDATE", s.StoreID)
			must(t, err)
			done := make(chan error, 1)
			go func() { done <- tc.run(f, accountID, draft) }()
			f.waitForLockWaiters(t, 1)
			_, err = holder.Exec(ctx, `INSERT INTO seller.restrictions (id, account_id, kind, source_kind, source_id, affects_identity, starts_at, basis, risk_ground)
				VALUES (uuidv7(), $1, 'SUSPENDED', 'MEASURE', $2, TRUE, $3, 'RISK', 'FRAUD')`, accountID, uuid.NewV7().String(), f.now)
			must(t, err)
			must(t, holder.Commit(ctx))
			if err := <-done; apperr.KindOf(err) != apperr.KindPermissionDenied {
				t.Fatalf("鎖內沒有重新檢查能力：%v", err)
			}
			if n := f.count(t, "SELECT count(*) FROM seller.kyc_applications WHERE application_id=$1 AND status='DRAFT'", draft.ID); n != 1 {
				t.Fatal("申請不該被改動")
			}
		})
	}
}

func TestStartupChecksThatEveryKeyReferencedByTheDatabaseIsConfigured(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	if err := f.module.CheckKYCKeys(ctx); err != nil {
		t.Fatalf("空的資料庫：%v", err)
	}
	_, s, _ := f.submittedCompany(t, taxIDOne)
	f.suspend(t, s.StoreID)
	if err := f.module.CheckKYCKeys(ctx); err != nil {
		t.Fatalf("同一組金鑰：%v", err)
	}
	b64 := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	modWith := func(macSpec string) *Module {
		mac, err := seal.ParseMAC(macSpec)
		must(t, err)
		return NewForTest(Ports{Logger: slog.New(slog.DiscardHandler), Preservation: preservation.New(preservation.Deps{DB: f.db, Now: func() time.Time { return f.now }}), Parties: partyfixture.DB(f.db), DB: f.db, Events: f.bus, Jobs: f.jobs, Identity: f.identity, Media: f.media, Buyer: f.buyers, KYCMAC: mac, Registry: f.registry, Payment: f.payments,
			Now: func() time.Time { return f.now }, StoreCode: func(time.Time) (int64, error) { return 0, errors.New("unused") }})
	}
	oldMAC := "test1:" + b64("test-kyc-hash-hmac-key-000000001")
	newMAC := "rot2:" + b64("rotated-kyc-hash-hmac-key-0000002")
	if err := modWith(newMAC + "," + oldMAC).CheckKYCKeys(ctx); err != nil {
		t.Fatalf("輪替後舊的金鑰還在：%v", err)
	}
	err := modWith(newMAC).CheckKYCKeys(ctx)
	if err == nil || !strings.Contains(err.Error(), "HASH:test1") {
		t.Fatalf("金鑰被拿掉時要失敗並列出缺的 ID：%v", err)
	}
}

func TestKYCDocumentsAreReplacedAsState(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _ := f.open(t)
	tokens, assets := f.stageDocs(t, accountID, 3)
	in := companyDraft(accountID, taxIDOne)
	in.CompanyDocuments = &[]KYCDocumentRef{{StagedToken: tokens[0]}, {StagedToken: tokens[1]}}
	d := f.savedDraft(t, in)
	company := func(a KYCApplication) (ids []string) {
		for _, doc := range a.Documents {
			ids = append(ids, doc.AssetID)
		}
		return ids
	}
	if got := company(d); len(got) != 2 || got[0] != assets[0].String() || got[1] != assets[1].String() {
		t.Fatalf("documents=%+v", d.Documents)
	}
	next, err := f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: accountID, ExpectedVersion: d.Version,
		CompanyDocuments: &[]KYCDocumentRef{{StagedToken: tokens[2]}, {AssetID: assets[1].String()}}})
	must(t, err)
	if got := company(next); len(got) != 2 || got[0] != assets[2].String() || got[1] != assets[1].String() {
		t.Fatalf("documents=%+v", next.Documents)
	}
	f.wantAsset(t, assets[0], "DELETING")
	f.wantAsset(t, assets[1], "ACTIVE")
	f.wantAsset(t, assets[2], "ACTIVE")
	upper, err := f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: accountID, ExpectedVersion: next.Version,
		CompanyDocuments: &[]KYCDocumentRef{{AssetID: strings.ToUpper(assets[2].String())}, {AssetID: strings.ToUpper(assets[1].String())}}})
	must(t, err)
	if got := company(upper); len(got) != 2 || got[0] != assets[2].String() || got[1] != assets[1].String() {
		t.Fatalf("documents=%+v", upper.Documents)
	}
	next = upper
	for name, refs := range map[string][]KYCDocumentRef{
		"不是這份申請的證件": {{AssetID: uuid.NewV7().String()}},
		"重複":        {{AssetID: assets[1].String()}, {AssetID: assets[1].String()}},
		"兩者都給":      {{AssetID: assets[1].String(), StagedToken: "x"}},
		"兩者都空":      {{}},
		"超過上限":      make([]KYCDocumentRef, 11),
	} {
		if _, err := f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: accountID, ExpectedVersion: next.Version, CompanyDocuments: &refs}); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：err=%v", name, err)
		}
	}
	cleared, err := f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: accountID, ExpectedVersion: next.Version, CompanyDocuments: &[]KYCDocumentRef{}})
	must(t, err)
	if len(cleared.Documents) != 0 {
		t.Fatalf("documents=%+v", cleared.Documents)
	}
	f.wantAsset(t, assets[1], "DELETING")
	f.wantAsset(t, assets[2], "DELETING")
}

func TestKYCRejectsATaxIDWithABadChecksum(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _ := f.open(t)
	in := companyDraft(accountID, "12345678")
	if _, err := f.module.SaveKYCDraft(ctx, in); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("檢查碼不符的統編：err=%v", err)
	}
	in = companyDraft(accountID, "10000073")
	if _, err := f.module.SaveKYCDraft(ctx, in); err != nil {
		t.Fatalf("合法的統編被拒絕：%v", err)
	}
}

func TestKYCSameStagedTokenCannotFillTwoDocumentPositions(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _ := f.open(t)
	tokens, assets := f.stageDocs(t, accountID, 2)
	company := companyDraft(accountID, taxIDOne)
	company.CompanyDocuments = &[]KYCDocumentRef{{StagedToken: tokens[0]}, {StagedToken: tokens[0]}}
	if _, err := f.module.SaveKYCDraft(ctx, company); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("兩個位置同一張：err=%v", err)
	}
	f.wantAsset(t, assets[0], "STAGED")
	company.CompanyDocuments = &[]KYCDocumentRef{{StagedToken: tokens[1]}}
	d := f.savedDraft(t, company)
	if _, err := f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: accountID, ExpectedVersion: d.Version, CompanyDocuments: &[]KYCDocumentRef{{AssetID: assets[1].String()}, {AssetID: assets[1].String()}}}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("保留的圖片放到兩個位置：err=%v", err)
	}
}

func TestKYCMissingFieldsFollowTheSubmissionRule(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _ := f.open(t)
	empty := f.savedDraft(t, KYCDraftInput{AccountID: accountID, SellerType: individual()})
	if len(empty.MissingFields) != 0 {
		t.Fatalf("個人賣家缺：%v", empty.MissingFields)
	}
	switched, err := f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: accountID, ExpectedVersion: empty.Version, SellerType: ptr(KYCCompany)})
	must(t, err)
	wantCompany := []string{"business.company_name", "business.tax_id"}
	if !slices.Equal(switched.MissingFields, wantCompany) {
		t.Fatalf("企業賣家缺：%v", switched.MissingFields)
	}
	_, err = f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: switched.Version})
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("err=%v", err)
	}
	var violations []string
	for _, v := range ae.FieldViolations() {
		violations = append(violations, v.Field)
	}
	if !slices.Equal(violations, wantCompany) {
		t.Fatalf("送出的違規與 missing_fields 不一致：%v", violations)
	}
	other, _ := f.open(t)
	if full := f.savedDraft(t, kycDraft(other)); len(full.MissingFields) != 0 {
		t.Fatalf("齊全時應該是空的：%v", full.MissingFields)
	}
}

func TestSubmitAndApproveWithoutIdentityBankOrDocuments(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	for name, draft := range map[string]func(accountID ids.AccountID) KYCDraftInput{
		"個人": func(accountID ids.AccountID) KYCDraftInput {
			return KYCDraftInput{AccountID: accountID, SellerType: individual(), ProductType: ptr("蔬果")}
		},
		"企業": func(accountID ids.AccountID) KYCDraftInput {
			return KYCDraftInput{
				AccountID: accountID, SellerType: ptr(KYCCompany), ProductType: ptr("蔬果"),
				CompanyName: ptr("範例小農有限公司"), TaxID: ptr(taxIDOne),
			}
		},
	} {
		accountID, _ := f.open(t)
		d := f.savedDraft(t, draft(accountID))
		if len(d.MissingFields) != 0 {
			t.Fatalf("%s：missing_fields=%v", name, d.MissingFields)
		}
		sub, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: d.Version})
		if err != nil || sub.Status != KYCStatusSubmitted {
			t.Fatalf("%s：送出 err=%v status=%v", name, err, sub.Status)
		}
		must(t, approve(f, sub))
		mine, err := f.module.MyKYC(ctx, accountID)
		must(t, err)
		if mine.Status != KYCStatusApproved {
			t.Fatalf("%s：核准後 status=%v", name, mine.Status)
		}
	}
}

func TestSubmitKYCRequiresTheStoreContactData(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	d := f.savedDraft(t, kycDraft(accountID))
	if len(d.MissingStoreFields) != 0 {
		t.Fatalf("店家資料齊全：%v", d.MissingStoreFields)
	}
	if _, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.stores SET contact_name = NULL, contact_mobile = NULL, support_email = NULL, region_code = NULL, postal_code = NULL, administrative_area = NULL, locality = NULL, address_line1 = NULL, address_line2 = NULL WHERE store_id = $1", s.StoreID); err != nil {
		t.Fatal(err)
	}
	mine, err := f.module.MyKYC(ctx, accountID)
	must(t, err)
	if want := []string{"address", "support_email"}; !slices.Equal(mine.MissingStoreFields, want) || len(mine.MissingFields) != 0 {
		t.Fatalf("missing_store_fields=%v missing_fields=%v", mine.MissingStoreFields, mine.MissingFields)
	}
	_, err = f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: d.Version})
	if apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("缺店家資料仍然送出了，或錯誤種類不對：%v", err)
	}
	var ae *apperr.Error
	if errors.As(err, &ae) && len(ae.FieldViolations()) != 0 {
		t.Fatalf("店家資料的缺項不是欄位違規：%v", ae.FieldViolations())
	}
	if n := f.count(t, "SELECT count(*) FROM seller.kyc_reviews WHERE action='SUBMIT'"); n != 0 {
		t.Fatalf("被拒絕的送出不該留審核紀錄：%d", n)
	}
	other, _ := f.open(t)
	blank := f.savedDraft(t, KYCDraftInput{AccountID: other, SellerType: ptr(KYCCompany)})
	if _, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.stores SET support_email = NULL WHERE account_id = $1", other); err != nil {
		t.Fatal(err)
	}
	_, err = f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: other, ExpectedVersion: blank.Version})
	if apperr.KindOf(err) != apperr.KindInvalidInput || !errors.As(err, &ae) || len(ae.FieldViolations()) == 0 {
		t.Fatalf("申請缺項要先回欄位違規：%v", err)
	}
	fixed, err := f.module.UpdateProfile(ctx, UpdateProfileInput{
		StoreID: s.StoreID, ExpectedVersion: s.Version, SupportEmail: ptr("owner@example.com"),
		Address: &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"測試路一號"}},
	}, nil)
	must(t, err)
	if fixed.Version != s.Version+1 {
		t.Fatalf("version=%d", fixed.Version)
	}
	if _, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: d.Version}); err != nil {
		t.Fatalf("補齊之後應該能送出：%v", err)
	}
}

func TestApproveCommentIsValidatedBeforeTheDatabaseSeesIt(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, _, sub := f.submitted(t)
	_, err := f.module.ApproveKYC(ctx, ApproveKYCInput{ApplicationID: sub.ID, ExpectedVersion: sub.Version, AdminID: idfixture.Admin(9), Comment: strings.Repeat("理", 1001)})
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("overlong comment: %v", err)
	}
	admin, err := f.module.AdminKYCApplication(ctx, sub.ID)
	must(t, err)
	if admin.Status != KYCStatusSubmitted || len(admin.Reviews) != 1 {
		t.Fatalf("a rejected approval must write nothing: %+v", admin)
	}
	if _, err := f.module.ApproveKYC(ctx, ApproveKYCInput{ApplicationID: sub.ID, ExpectedVersion: sub.Version, AdminID: idfixture.Admin(9), Comment: " " + strings.Repeat("理", 1000) + " "}); err != nil {
		t.Fatalf("1000 runes: %v", err)
	}
	approved, err := f.module.AdminKYCApplication(ctx, sub.ID)
	must(t, err)
	if r := approved.Reviews[len(approved.Reviews)-1]; r.Reason == nil || len([]rune(*r.Reason)) != 1000 {
		t.Fatalf("review=%+v", r)
	}
	_, _, blank := f.submitted(t)
	if _, err := f.module.ApproveKYC(ctx, ApproveKYCInput{ApplicationID: blank.ID, ExpectedVersion: blank.Version, AdminID: idfixture.Admin(9), Comment: " \n "}); err != nil {
		t.Fatalf("blank comment: %v", err)
	}
	got, err := f.module.AdminKYCApplication(ctx, blank.ID)
	must(t, err)
	if r := got.Reviews[len(got.Reviews)-1]; r.Action != ReviewApprove || r.Reason != nil {
		t.Fatalf("a blank comment must store no reason: %+v", r)
	}
}

func (f *fixture) submittedWithDocuments(t *testing.T) (ids.AccountID, Store, KYCApplication) {
	t.Helper()
	return f.companySubmission(t, func(in *KYCDraftInput) {
		tokens, _ := f.stageDocs(t, in.AccountID, 2)
		in.CompanyDocuments = &[]KYCDocumentRef{{StagedToken: tokens[0]}, {StagedToken: tokens[1]}}
	})
}

func TestKYCDocumentPositionsAreUniquePerApplication(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, _, sub := f.submittedWithDocuments(t)
	_, err := f.db.Conn(ctx).Exec(ctx, "INSERT INTO seller.kyc_documents (application_id, position, asset_id, object_key) SELECT application_id, position, uuidv7(), 'secure/again' FROM seller.kyc_documents WHERE application_id = $1 AND position = 0", sub.ID)
	sellerfixture.WantViolation(t, "a second document at the same position", err, "kyc_documents_pkey")
}

func (f *fixture) accessPages(t *testing.T, applicationID uuid.UUID) []KYCDocumentAccess {
	t.Helper()
	var out []KYCDocumentAccess
	in := KYCAuditListInput{ApplicationID: applicationID, PageSize: 1}
	for {
		page, err := f.module.ListKYCDocumentAccesses(context.Background(), in)
		must(t, err)
		out = append(out, page.Items...)
		if page.Next == nil {
			return out
		}
		in.After = page.Next
	}
}

func TestKYCDocumentAccessIsRecordedBeforeTheBytesAreRead(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, _, sub := f.submittedWithDocuments(t)
	_, _, individualSub := f.submitted(t)
	read := func(a KYCApplication, pos int) error {
		_, err := f.module.ReadKYCDocument(ctx, ReadKYCDocumentInput{AdminID: idfixture.Admin(9), ApplicationID: a.ID, Position: pos})
		return err
	}
	for name, c := range map[string]struct {
		app KYCApplication
		pos int
	}{"個人賣家沒有公司文件": {individualSub, 0}, "沒有這個位置": {sub, 2}, "位置超出範圍": {sub, 10}, "負的順序": {sub, -1}} {
		if err := read(c.app, c.pos); apperr.KindOf(err) != apperr.KindNotFound {
			t.Fatalf("%s：%v", name, err)
		}
	}
	if f.count(t, "SELECT count(*) FROM seller.kyc_document_accesses") != 0 || f.readSecureCalls() != 0 {
		t.Fatal("找不到的位置不能留下紀錄或問媒體")
	}

	_, err := f.db.Conn(ctx).Exec(ctx, "ALTER TABLE seller.kyc_document_accesses ADD CONSTRAINT test_no_writes CHECK (false) NOT VALID")
	must(t, err)
	got, err := f.module.ReadKYCDocument(ctx, ReadKYCDocumentInput{AdminID: idfixture.Admin(9), ApplicationID: sub.ID, Position: 0})
	if err == nil || got.Body != nil || f.readSecureCalls() != 0 {
		t.Fatalf("紀錄寫不進去就不能讀：err=%v mediaCalls=%d", err, f.readSecureCalls())
	}
	_, err = f.db.Conn(ctx).Exec(ctx, "ALTER TABLE seller.kyc_document_accesses DROP CONSTRAINT test_no_writes")
	must(t, err)

	f.media.SetFailRead(errors.New("media down"))
	if err := read(sub, 0); err == nil {
		t.Fatal("media 失敗要回錯誤")
	}
	if n := f.count(t, "SELECT count(*) FROM seller.kyc_document_accesses"); n != 1 || f.readSecureCalls() != 1 {
		t.Fatalf("accesses=%d mediaCalls=%d", n, f.readSecureCalls())
	}
	f.media.SetFailRead(nil)
	if err := read(sub, 0); err != nil {
		t.Fatal(err)
	}
	if err := read(sub, 1); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, "SELECT count(*) FROM seller.kyc_document_accesses WHERE application_id = $1 AND admin_id = '00000000-0000-7000-8000-000000000009'", sub.ID); n != 3 {
		t.Fatalf("三次嘗試各一列：%d", n)
	}
}

func TestSellerReadsOwnKYCDocumentsOnly(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _, sub := f.submittedWithDocuments(t)
	for pos := range 2 {
		got, err := f.module.ReadOwnKYCDocument(ctx, ReadOwnKYCDocumentInput{AccountID: accountID, Position: pos})
		must(t, err)
		if !bytes.Equal(fileData(t, got), docBytes(pos)) || got.ContentType != "application/pdf" {
			t.Fatalf("位置 %d：type=%s", pos, got.ContentType)
		}
	}
	for name, in := range map[string]ReadOwnKYCDocumentInput{
		"沒有這個位置": {AccountID: accountID, Position: 2}, "位置超出範圍": {AccountID: accountID, Position: 10}, "負的位置": {AccountID: accountID, Position: -1},
	} {
		if _, err := f.module.ReadOwnKYCDocument(ctx, in); apperr.KindOf(err) != apperr.KindNotFound {
			t.Fatalf("%s：%v", name, err)
		}
	}
	otherAccount, _ := f.open(t)
	if _, err := f.module.ReadOwnKYCDocument(ctx, ReadOwnKYCDocumentInput{AccountID: otherAccount, Position: 0}); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("別的帳號（沒有申請）：%v", err)
	}
	if _, err := f.module.ReadOwnKYCDocument(ctx, ReadOwnKYCDocumentInput{AccountID: f.account(t), Position: 0}); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("沒有店的帳號：%v", err)
	}
	if n := f.count(t, "SELECT count(*) FROM seller.kyc_document_accesses WHERE application_id = $1", sub.ID); n != 0 {
		t.Fatalf("賣家讀自己的證件不寫後台的讀取紀錄：%d", n)
	}
	_, err := f.module.CancelKYC(ctx, CancelKYCInput{AccountID: accountID, ExpectedVersion: sub.Version, Reason: "改天再申請"})
	must(t, err)
	if _, err := f.module.ReadOwnKYCDocument(ctx, ReadOwnKYCDocumentInput{AccountID: accountID, Position: 0}); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("取消之後：%v", err)
	}
}

func TestKYCDocumentAccessOfAPurgedApplicationIsNotFound(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _, sub := f.submittedWithDocuments(t)
	_, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	f.now = f.now.Add(retention.Period(retention.StoreClosure) + time.Second)
	n, err := f.module.PurgePII(ctx)
	must(t, err)
	if n != 1 {
		t.Fatalf("purged=%d", n)
	}
	_, err = f.module.ReadKYCDocument(ctx, ReadKYCDocumentInput{AdminID: idfixture.Admin(9), ApplicationID: sub.ID, Position: 0})
	if apperr.KindOf(err) != apperr.KindNotFound || f.readSecureCalls() != 0 || f.count(t, "SELECT count(*) FROM seller.kyc_document_accesses") != 0 {
		t.Fatalf("purged：err=%v", err)
	}
}

func TestKYCAuditListsPageAndCheckTheParent(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, _, sub := f.submittedWithDocuments(t)
	for i := range 3 {
		f.now = f.now.Add(time.Minute)
		if _, err := f.module.ReadKYCDocument(ctx, ReadKYCDocumentInput{AdminID: idfixture.Admin(int64(9 + i)), ApplicationID: sub.ID, Position: i % 2}); err != nil {
			t.Fatal(err)
		}
	}
	accesses := f.accessPages(t, sub.ID)
	if len(accesses) != 3 || accesses[0].AdminID != idfixture.Admin(11) || accesses[2].AdminID != idfixture.Admin(9) {
		t.Fatalf("accesses=%+v", accesses)
	}
	for i := 1; i < len(accesses); i++ {
		if !accesses[i-1].AccessedAt.After(accesses[i].AccessedAt) {
			t.Fatalf("不是新到舊：%+v", accesses)
		}
	}
	admin, err := f.module.AdminKYCApplication(ctx, sub.ID)
	must(t, err)
	if len(admin.Reviews) != 1 {
		t.Fatalf("reviews=%+v", admin.Reviews)
	}
	big, err := f.module.ListKYCDocumentAccesses(ctx, KYCAuditListInput{ApplicationID: sub.ID})
	if err != nil || len(big.Items) != 3 || big.Next != nil {
		t.Fatalf("預設頁大小：%+v err=%v", big, err)
	}
	if _, err := f.module.ListKYCDocumentAccesses(ctx, KYCAuditListInput{ApplicationID: sub.ID, PageSize: -1}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("負的頁大小：%v", err)
	}
	accountID, _ := f.open(t)
	draft := f.savedDraft(t, kycDraft(accountID))
	for name, id := range map[string]uuid.UUID{"unknown": uuid.NewV7(), "draft": draft.ID} {
		if _, err := f.module.ListKYCDocumentAccesses(ctx, KYCAuditListInput{ApplicationID: id}); apperr.KindOf(err) != apperr.KindNotFound {
			t.Fatalf("%s accesses：%v", name, err)
		}
	}
}

func TestApproveAndRejectReturnTheAdminViewIncludingTheirOwnReview(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, _, a := f.submitted(t)
	_, _, b := f.submitted(t)
	approved, err := f.module.ApproveKYC(ctx, ApproveKYCInput{ApplicationID: a.ID, ExpectedVersion: a.Version, AdminID: idfixture.Admin(9), Comment: "齊全"})
	must(t, err)
	if approved.Status != KYCStatusApproved || approved.Version != a.Version+1 || len(approved.Reviews) != 2 || approved.Reviews[1].Action != ReviewApprove ||
		*approved.Reviews[1].ReviewerAdminID != idfixture.Admin(9) {
		t.Fatalf("approved=%+v", approved)
	}
	rejected, err := f.module.RejectKYC(ctx, RejectKYCInput{ApplicationID: b.ID, ExpectedVersion: b.Version, AdminID: idfixture.Admin(9), Reason: "資料不完整", Issues: []KYCIssue{{Field: "product_type", Code: IssueMismatch, Message: "類別不符"}}})
	must(t, err)
	if rejected.Status != KYCStatusRejected || len(rejected.Reviews) != 2 || rejected.Reviews[1].Action != ReviewReject || rejected.LastRejection == nil {
		t.Fatalf("rejected=%+v", rejected)
	}
}

func TestKYCDocumentsMustBeSecureAssets(t *testing.T) {
	t.Parallel()
	f := setup(t)
	accountID, _ := f.open(t)
	publicToken, publicAsset := f.stagePublic(t, media.Uploader{AccountID: accountID})
	in := companyDraft(accountID, taxIDOne)
	in.CompanyDocuments = &[]KYCDocumentRef{{StagedToken: publicToken}}
	_, err := f.module.SaveKYCDraft(context.Background(), in)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindInvalidInput || len(ae.FieldViolations()) == 0 || !strings.HasPrefix(ae.FieldViolations()[0].Field, "CompanyDocuments") {
		t.Fatalf("err=%v", err)
	}
	if n := f.count(t, "SELECT count(*) FROM seller.kyc_applications"); n != 0 {
		t.Fatalf("被拒絕的草稿不能留下申請：%d", n)
	}
	f.wantAsset(t, publicAsset, "STAGED")
	secureTokens, secureAssets := f.stageDocs(t, accountID, 1)
	in.CompanyDocuments = &[]KYCDocumentRef{{StagedToken: secureTokens[0]}}
	if _, err := f.module.SaveKYCDraft(context.Background(), in); err != nil {
		t.Fatalf("機敏的文件可以存：%v", err)
	}
	f.wantAsset(t, secureAssets[0], "ACTIVE")
}

func TestKYCDocumentReadFailuresAreDistinguished(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, _, sub := f.submittedWithDocuments(t)
	read := func() error {
		_, err := f.module.ReadKYCDocument(ctx, ReadKYCDocumentInput{AdminID: idfixture.Admin(9), ApplicationID: sub.ID, Position: 0})
		return err
	}
	if err := read(); err != nil {
		t.Fatalf("正常讀取：%v", err)
	}
	docAsset, err := ids.Parse[ids.AssetID](sub.Documents[0].AssetID)
	must(t, err)
	f.markAssetDeleted(t, ctx, docAsset)
	if err := read(); !errors.Is(err, ErrFileMissing) {
		t.Fatalf("media 說沒有：%v", err)
	}
	f.media.SetFailRead(media.ErrNotSecure)
	if err := read(); !errors.Is(err, media.ErrNotSecure) || errors.Is(err, ErrFileMissing) || apperr.KindOf(err) == apperr.KindNotFound {
		t.Fatalf("不是機敏資產：%v", err)
	}
	f.media.SetFailRead(nil)
	if n := f.count(t, "SELECT count(*) FROM seller.kyc_document_accesses"); n != 3 {
		t.Fatalf("三次嘗試都要有紀錄：%d", n)
	}
}

func TestAdminKYCQueueVariantsFilterIdentically(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	type seed struct {
		name   string
		action string
	}
	seeds := []seed{{"甲", "none"}, {"乙", "approve"}, {"丙", "none"}, {"丁", "reject"}, {"戊", "cancel"}, {"己", "none"}}
	for _, sd := range seeds {
		accountID, s := f.open(t)
		_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.stores SET store_name = $1 WHERE store_id = $2", sd.name+"小明", s.StoreID)
		must(t, err)
		in := kycDraft(accountID)
		if sd.name == "丙" {
			in = companyDraft(accountID, taxIDOne)
		}
		d := f.savedDraft(t, in)
		f.now = f.now.Add(time.Minute)
		sub, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: d.Version})
		must(t, err)
		switch sd.action {
		case "approve":
			_, err = f.module.ApproveKYC(ctx, ApproveKYCInput{ApplicationID: sub.ID, ExpectedVersion: sub.Version, AdminID: idfixture.Admin(9)})
		case "reject":
			_, err = f.module.RejectKYC(ctx, RejectKYCInput{ApplicationID: sub.ID, ExpectedVersion: sub.Version, AdminID: idfixture.Admin(9), Issues: anIssue(), Reason: "x"})
		case "cancel":
			_, err = f.module.CancelKYC(ctx, CancelKYCInput{AccountID: accountID, ExpectedVersion: sub.Version})
		}
		must(t, err)
	}
	draftAccount, _ := f.open(t)
	f.savedDraft(t, kycDraft(draftAccount))
	ids := func(items []KYCApplication) []uuid.UUID {
		out := make([]uuid.UUID, len(items))
		for i, item := range items {
			out[i] = item.ID
		}
		return out
	}
	for _, query := range []string{"", "小明", "丙", taxIDOne, "範例小農", "不存在", "%", "_"} {
		oldest := ids(collectKYC(t, f, KYCListInput{Status: ptr(KYCStatusSubmitted), Query: query, PageSize: 2}))
		var fromAll []uuid.UUID
		for _, item := range collectKYC(t, f, KYCListInput{Query: query, PageSize: 2}) {
			if item.Status == KYCStatusSubmitted {
				fromAll = append(fromAll, item.ID)
			}
		}
		slices.Reverse(fromAll)
		if !slices.Equal(oldest, fromAll) {
			t.Errorf("query %q：舊到新 %v 與新到舊反過來 %v 不一致", query, oldest, fromAll)
		}
	}
	if got := collectKYC(t, f, KYCListInput{Status: ptr(KYCStatusSubmitted)}); len(got) != 3 {
		t.Fatalf("審核中 = %d，要 3（甲、丙、己）", len(got))
	}
}

func TestCancelledApplicationHasNoReadableDocuments(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _, sub := f.submittedWithDocuments(t)
	_, err := f.module.CancelKYC(ctx, CancelKYCInput{AccountID: accountID, ExpectedVersion: sub.Version, Reason: "改天再申請"})
	must(t, err)
	if f.count(t, "SELECT count(*) FROM seller.kyc_documents WHERE application_id=$1", sub.ID) == 0 {
		t.Fatal("前提：取消之後 kyc_documents 的列還在")
	}
	before := f.count(t, "SELECT count(*) FROM seller.kyc_document_accesses")
	_, err = f.module.ReadKYCDocument(ctx, ReadKYCDocumentInput{AdminID: idfixture.Admin(9), ApplicationID: sub.ID, Position: 0})
	if apperr.KindOf(err) != apperr.KindNotFound || f.readSecureCalls() != 0 || f.count(t, "SELECT count(*) FROM seller.kyc_document_accesses") != before {
		t.Fatalf("取消之後：err=%v mediaCalls=%d", err, f.readSecureCalls())
	}
}

func TestKYCRejectedUploadPointsAtTheDocumentPosition(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _ := f.open(t)
	tokens, _ := f.stageDocs(t, accountID, 1)
	d := f.savedDraft(t, companyDraft(accountID, taxIDOne))
	fields := func(err error) []string {
		var ae *apperr.Error
		if !errors.As(err, &ae) || ae.Kind() != apperr.KindInvalidInput {
			return nil
		}
		var out []string
		for _, fv := range ae.FieldViolations() {
			out = append(out, fv.Field)
		}
		return out
	}
	company := &[]KYCDocumentRef{{AssetID: uuid.NewV7().String()}, {StagedToken: tokens[0]}, {StagedToken: "gone"}}
	_, err := f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: accountID, ExpectedVersion: d.Version, CompanyDocuments: company})
	if got := fields(err); !slices.Equal(got, []string{"CompanyDocuments[2]"}) {
		t.Fatalf("公司文件的欄位 = %v（%v）", got, err)
	}
	if err == nil || !strings.Contains(err.Error(), "CompanyDocuments[2]") {
		t.Fatalf("缺少 media 的原因：%v", err)
	}
	only := &[]KYCDocumentRef{{StagedToken: "gone"}}
	_, err = f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: accountID, ExpectedVersion: d.Version, CompanyDocuments: only})
	if got := fields(err); !slices.Equal(got, []string{"CompanyDocuments[0]"}) {
		t.Fatalf("單張清單的欄位 = %v（%v）", got, err)
	}
}

func TestKYCReportsEveryRejectedUploadAtOnce(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _ := f.open(t)
	tokens, assets := f.stageDocs(t, accountID, 1)
	d := f.savedDraft(t, companyDraft(accountID, taxIDOne))
	company := &[]KYCDocumentRef{{StagedToken: "gone1"}, {StagedToken: tokens[0]}, {StagedToken: "gone2"}}
	_, err := f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: accountID, ExpectedVersion: d.Version, CompanyDocuments: company})
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindInvalidInput {
		t.Fatalf("err = %v", err)
	}
	var got []string
	for _, v := range ae.FieldViolations() {
		got = append(got, v.Field)
	}
	if want := []string{"CompanyDocuments[0]", "CompanyDocuments[2]"}; !slices.Equal(got, want) {
		t.Fatalf("欄位 = %v，預期 %v", got, want)
	}
	f.wantAsset(t, assets[0], "STAGED")
}

func TestKYCCompanyDocumentElementProblemsAreIndexed(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, _ := f.open(t)
	d := f.savedDraft(t, companyDraft(accountID, taxIDOne))
	fields := func(docs []KYCDocumentRef) []string {
		_, err := f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: accountID, ExpectedVersion: d.Version, CompanyDocuments: &docs})
		var ae *apperr.Error
		if !errors.As(err, &ae) || ae.Kind() != apperr.KindInvalidInput {
			t.Fatalf("err = %v", err)
		}
		var out []string
		for _, v := range ae.FieldViolations() {
			out = append(out, v.Field)
		}
		return out
	}
	for name, c := range map[string]struct {
		docs []KYCDocumentRef
		want string
	}{
		"資產與 token 同時指定": {[]KYCDocumentRef{{StagedToken: "a"}, {AssetID: "x", StagedToken: "b"}}, "CompanyDocuments[1]"},
		"空白":             {[]KYCDocumentRef{{StagedToken: "a"}, {}}, "CompanyDocuments[1]"},
		"重複的 token":      {[]KYCDocumentRef{{StagedToken: "a"}, {StagedToken: "b"}, {StagedToken: "a"}}, "CompanyDocuments[2]"},
		"不是目前證件的圖片":      {[]KYCDocumentRef{{AssetID: "nope"}}, "CompanyDocuments[0]"},
		"張數上限":           {make([]KYCDocumentRef, 50), "CompanyDocuments"},
	} {
		if got := fields(c.docs); !slices.Equal(got, []string{c.want}) {
			t.Errorf("%s：欄位 = %v，預期 %s", name, got, c.want)
		}
	}
}

func editStore(f *fixture, t *testing.T, storeID ids.StoreID, in UpdateProfileInput) (Store, error) {
	t.Helper()
	cur, err := f.module.Store(context.Background(), storeID)
	must(t, err)
	in.StoreID, in.ExpectedVersion = storeID, cur.Version
	return f.module.UpdateProfile(context.Background(), in, nil)
}

func hasField(e *apperr.Error, field string) bool {
	for _, v := range e.FieldViolations() {
		if v.Field == field {
			return true
		}
	}
	return false
}

func TestRequiredStoreFieldsCannotBeClearedWhileTheApplicationIsSubmittedOrApproved(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	restore := UpdateProfileInput{SupportEmail: ptr("owner@example.com"), Address: &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"測試路一號"}}}
	clearRequired := func(label string) {
		t.Helper()
		for name, tc := range map[string]struct {
			in    UpdateProfileInput
			field string
		}{
			"客服信箱": {UpdateProfileInput{SupportEmail: ptr("")}, "SupportEmail"},
			"整個地址": {UpdateProfileInput{Address: &postaladdr.Address{}}, "address"},
			"地址明細": {UpdateProfileInput{Address: &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050"}}, "address"},
		} {
			_, err := editStore(f, t, s.StoreID, tc.in)
			var ae *apperr.Error
			if apperr.KindOf(err) != apperr.KindInvalidInput || !errors.As(err, &ae) || !hasField(ae, tc.field) {
				t.Errorf("%s %s：err=%v", label, name, err)
			}
		}
		cur, err := f.module.Store(ctx, s.StoreID)
		must(t, err)
		if deref(cur.SupportEmail) != "owner@example.com" || cur.Address == nil || len(cur.Address.Lines) == 0 {
			t.Fatalf("%s：被拒絕的修改不該寫入：%+v", label, cur)
		}
	}
	clearOptional := func(label string) {
		t.Helper()
		if _, err := editStore(f, t, s.StoreID, UpdateProfileInput{ContactName: ptr(""), ContactMobile: ptr(" ")}); err != nil {
			t.Fatalf("%s：聯絡人姓名與手機應該可以清：%v", label, err)
		}
		if _, err := editStore(f, t, s.StoreID, UpdateProfileInput{ContactName: ptr("王小明"), ContactMobile: ptr("0912345678")}); err != nil {
			t.Fatal(err)
		}
	}
	clearOptional("沒有申請")
	if _, err := editStore(f, t, s.StoreID, UpdateProfileInput{SupportEmail: ptr(""), Address: &postaladdr.Address{}}); err != nil {
		t.Fatalf("沒有申請時應該可以清：%v", err)
	}
	if _, err := editStore(f, t, s.StoreID, restore); err != nil {
		t.Fatal(err)
	}
	d := f.savedDraft(t, kycDraft(accountID))
	clearOptional("草稿")
	sub, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: d.Version})
	must(t, err)
	clearRequired("審核中")
	clearOptional("審核中")
	must(t, approve(f, sub))
	clearRequired("已核准")
	clearOptional("已核准")
	if _, err := editStore(f, t, s.StoreID, UpdateProfileInput{SupportEmail: ptr("new@example.com"), ContactPhone: ptr("")}); err != nil {
		t.Fatal(err)
	}
}

func TestStoreContactLimitsAndRejectedApplicationAreEnforcedByTheDatabase(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	emailOfLen := func(n int) string {
		label := strings.Repeat("b", 60)
		e := strings.Repeat("a", 64) + "@" + label + "." + label + "." + label + "." + strings.Repeat("c", n-(64+1+3*61))
		if len(e) != n {
			t.Fatalf("test email length = %d, want %d", len(e), n)
		}
		return e
	}
	name50, name51 := strings.Repeat("王", 50), strings.Repeat("王", 51)
	email254, email255 := emailOfLen(254), emailOfLen(255)
	if _, err := editStore(f, t, s.StoreID, UpdateProfileInput{ContactName: ptr(name50), SupportEmail: ptr(email254)}); err != nil {
		t.Fatalf("50 字姓名與 254 長度信箱應該可以寫入：%v", err)
	}
	cur, err := f.module.Store(ctx, s.StoreID)
	must(t, err)
	if deref(cur.ContactName) != name50 || deref(cur.SupportEmail) != email254 {
		t.Fatalf("寫入後讀不回來：%+v", cur)
	}
	for name, in := range map[string]UpdateProfileInput{
		"51 字姓名":   {ContactName: ptr(name51)},
		"255 長度信箱": {SupportEmail: ptr(email255)},
	} {
		if _, err := editStore(f, t, s.StoreID, in); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s 應該被拒絕：%v", name, err)
		}
	}
	if _, err := editStore(f, t, s.StoreID, UpdateProfileInput{Address: &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"測試路一號"}}}); err != nil {
		t.Fatal(err)
	}
	d := f.savedDraft(t, kycDraft(accountID))
	sub, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: d.Version})
	must(t, err)
	if _, err := editStore(f, t, s.StoreID, UpdateProfileInput{ContactName: ptr(""), ContactMobile: ptr("")}); err != nil {
		t.Fatalf("審核中應該可以清聯絡人姓名與手機：%v", err)
	}
	if _, err := f.module.RejectKYC(ctx, RejectKYCInput{ApplicationID: sub.ID, ExpectedVersion: sub.Version, AdminID: idfixture.Admin(9), Issues: anIssue(), Reason: "請確認"}); err != nil {
		t.Fatal(err)
	}
	if _, err := editStore(f, t, s.StoreID, UpdateProfileInput{SupportEmail: ptr(""), Address: &postaladdr.Address{}}); err != nil {
		t.Fatalf("已退回時應該可以清地址與客服信箱：%v", err)
	}
	cur, err = f.module.Store(ctx, s.StoreID)
	must(t, err)
	if cur.SupportEmail != nil || cur.Address != nil {
		t.Fatalf("清除後仍有值：%+v", cur)
	}
}

func TestSavingAndSubmittingDependOnlyOnTheApplicationStatus(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s, sub := f.submitted(t)
	save := func(a KYCApplication) error {
		_, err := f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: accountID, ExpectedVersion: a.Version, ProductType: ptr("水果")})
		return err
	}
	submit := func(a KYCApplication) error {
		_, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: a.Version})
		return err
	}
	statusAndVersion := func() (string, int64) {
		var status string
		var version int64
		must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT status, version FROM seller.kyc_applications WHERE store_id=$1 AND status <> 'CANCELLED'", s.StoreID).Scan(&status, &version))
		return status, version
	}
	blocked := func(label string, err error) {
		t.Helper()
		if apperr.KindOf(err) != apperr.KindFailedPrecondition {
			t.Errorf("%s：要 failed_precondition，得到 %v", label, err)
		}
	}
	blocked("審核中儲存", save(sub))
	blocked("審核中送出", submit(sub))
	if status, version := statusAndVersion(); status != "SUBMITTED" || version != sub.Version {
		t.Fatalf("審核中被擋下之後：%s v%d，要 SUBMITTED v%d", status, version, sub.Version)
	}
	must(t, approve(f, sub))
	_, approvedVersion := statusAndVersion()
	approved, err := f.module.MyKYC(ctx, accountID)
	must(t, err)
	blocked("已核准儲存", save(approved))
	blocked("已核准送出", submit(approved))
	if status, version := statusAndVersion(); status != "APPROVED" || version != approvedVersion {
		t.Fatalf("已核准被擋下之後：%s v%d，要 APPROVED v%d", status, version, approvedVersion)
	}
	otherAccount, _, other := f.submitted(t)
	_, err = f.module.RejectKYC(ctx, RejectKYCInput{ApplicationID: other.ID, ExpectedVersion: other.Version, AdminID: idfixture.Admin(9), Issues: anIssue(), Reason: "請確認"})
	must(t, err)
	rejected, err := f.module.MyKYC(ctx, otherAccount)
	must(t, err)
	edited, err := f.module.SaveKYCDraft(ctx, KYCDraftInput{AccountID: otherAccount, ExpectedVersion: rejected.Version, ProductType: ptr("水果")})
	must(t, err)
	if edited.Status != KYCStatusDraft {
		t.Fatalf("已退回編輯之後 status=%s", edited.Status)
	}
	if _, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: otherAccount, ExpectedVersion: edited.Version}); err != nil {
		t.Fatalf("草稿重送：%v", err)
	}
}

func TestStoreNameAndDescriptionStayEditableWhileSubmittedAndAfterApproval(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s, sub := f.submitted(t)
	if got, err := editStore(f, t, s.StoreID, UpdateProfileInput{StoreName: ptr("審核中的新店名"), Description: ptr("審核中的介紹")}); err != nil || got.StoreName != "審核中的新店名" {
		t.Fatalf("審核中改店名：%+v err=%v", got, err)
	}
	must(t, approve(f, sub))
	got, err := editStore(f, t, s.StoreID, UpdateProfileInput{StoreName: ptr("核准後的新店名"), Description: ptr("核准後的介紹")})
	if err != nil || got.StoreName != "核准後的新店名" || deref(got.Description) != "核准後的介紹" {
		t.Fatalf("核准後改店名：%+v err=%v", got, err)
	}
	if cur, err := f.module.Store(ctx, s.StoreID); err != nil || cur.StoreName != "核准後的新店名" {
		t.Fatalf("讀回：%+v err=%v", cur, err)
	}
}

func fileData(t *testing.T, c FileContent) []byte {
	t.Helper()
	return sellerfixture.FileData(t, c)
}

func TestKYCDocumentRejectsAPublicTokenWithTheMediaVisibilityMismatch(t *testing.T) {
	t.Parallel()
	f := setup(t)
	accountID, _ := f.open(t)
	fake := mediatest.NewFake()
	fake.Staged = map[string]media.Visibility{"public-doc": media.VisibilityPublic, "secure-doc": media.VisibilitySecure}
	m := NewForTest(Ports{
		Preservation: preservation.New(preservation.Deps{DB: f.db, Now: func() time.Time { return f.now }}),
		Parties:      partyfixture.DB(f.db), DB: f.db, Events: f.bus, Jobs: f.jobs, Identity: f.identity, Media: fake, Buyer: f.buyers, KYCMAC: sealtest.MAC(t), Payment: f.payments, Registry: f.registry,
		Now: func() time.Time { return f.now }, Logger: slog.New(slog.DiscardHandler),
	})
	in := companyDraft(accountID, taxIDOne)
	in.CompanyDocuments = &[]KYCDocumentRef{{StagedToken: "public-doc"}}
	_, err := m.SaveKYCDraft(context.Background(), in)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindInvalidInput || len(ae.FieldViolations()) != 1 || ae.FieldViolations()[0].Field != "CompanyDocuments[0]" {
		t.Fatalf("公開 token 放進證件位置要是 CompanyDocuments[0] 的欄位錯誤：%v", err)
	}
	in.CompanyDocuments = &[]KYCDocumentRef{{StagedToken: "secure-doc"}}
	if d, err := m.SaveKYCDraft(context.Background(), in); err != nil || len(d.Documents) != 1 {
		t.Fatalf("機敏 token：%+v %v", d, err)
	}
}

func TestAddressWithoutAreaOrLinesIsStoredAsNotFilled(t *testing.T) {
	t.Parallel()
	f := setup(t)
	accountID, s := f.open(t)
	var version int64
	for name, a := range map[string]*postaladdr.Address{
		"region only":       {RegionCode: "TW"},
		"region and postal": {RegionCode: "TW", PostalCode: "100"},
		"blank lines":       {RegionCode: "TW", Lines: []string{"", "  "}},
		"empty value":       {},
	} {
		updated, err := editStore(f, t, s.StoreID, UpdateProfileInput{Address: a})
		if err != nil || updated.Address != nil {
			t.Fatalf("store %s: address=%+v err=%v", name, updated.Address, err)
		}
		draft := companyDraft(accountID, taxIDOne)
		draft.CompanyAddress = a
		draft.ExpectedVersion = version
		saved := f.savedDraft(t, draft)
		version = saved.Version
		if saved.CompanyAddress != nil {
			t.Fatalf("draft %s: company address=%+v", name, saved.CompanyAddress)
		}
	}
	if _, err := editStore(f, t, s.StoreID, UpdateProfileInput{Address: &postaladdr.Address{RegionCode: "TW", Lines: []string{"路"}}}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("lines without locality: %v", err)
	}
}

func (f *fixture) reconcile(t *testing.T) {
	t.Helper()
	_, err := f.module.ReconcileSuspensions(context.Background())
	must(t, err)
}
