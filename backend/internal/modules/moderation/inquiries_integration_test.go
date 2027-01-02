//go:build integration

package moderation

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

var (
	inquiryCreator  = idfixture.Admin(21)
	inquiryRecorder = idfixture.Admin(22)
	inquiryWithdraw = idfixture.Admin(23)
)

const inquiryAction = "/test/Inquiry"

type storeSubjectCase struct {
	Case
	storeID ids.StoreID
	account ids.AccountID
}

func (f *fixture) caseNow(t *testing.T, id ids.CaseID) Case {
	t.Helper()
	d, err := f.module.Case(context.Background(), id)
	must(t, err)
	return d.Case
}

func (f *fixture) storeSubject(t *testing.T) (storeID ids.StoreID, accountID ids.AccountID) {
	t.Helper()
	storeID, accountID = f.exposableStore(t)
	f.everExposed(t, storeID)
	return storeID, accountID
}

func (f *fixture) reportTarget(t *testing.T, target Target, category policy.Category) SubmitResult {
	t.Helper()
	reporter, _ := f.newBuyer(t)
	return mustV[SubmitResult](t)(f.module.SubmitReport(context.Background(), SubmitInput{
		RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: target, Category: category, Description: "請查明",
	}))
}

func (f *fixture) storeCase(t *testing.T, category policy.Category) storeSubjectCase {
	t.Helper()
	storeID, accountID := f.storeSubject(t)
	r := f.reportTarget(t, storeTarget(storeID), category)
	return storeSubjectCase{Case: f.caseNow(t, r.Case.ID), storeID: storeID, account: accountID}
}

func (f *fixture) foodCase(t *testing.T) storeSubjectCase {
	t.Helper()
	return f.storeCase(t, policy.FoodSafety)
}

func (f *fixture) inquire(t *testing.T, caseID ids.CaseID, kind InquiryKind, message string) (CreateInquiryResult, error) {
	t.Helper()
	return f.module.CreateCaseInquiry(context.Background(), CreateCaseInquiryInput{CaseID: caseID, AdminID: inquiryCreator, Action: inquiryAction, Kind: kind, Message: message})
}

func (f *fixture) mustInquire(t *testing.T, caseID ids.CaseID) CreateInquiryResult {
	t.Helper()
	r, err := f.inquire(t, caseID, InquiryKindRecords, "請提供這批商品的來源與進貨紀錄")
	must(t, err)
	return r
}

func (f *fixture) reply(t *testing.T, inquiryID ids.CaseInquiryID, receivedAt time.Time, tokens ...string) (RecordInquiryReplyResult, error) {
	t.Helper()
	return f.module.RecordCaseInquiryReply(context.Background(), RecordCaseInquiryReplyInput{
		InquiryID: inquiryID, AdminID: inquiryRecorder, Action: inquiryAction, Channel: InquiryChannelPhone, ReceivedAt: receivedAt,
		Body: "賣家電話回覆：已附上進貨單", EvidenceTokens: tokens,
	})
}

func (f *fixture) withdraw(t *testing.T, inquiryID ids.CaseInquiryID) (WithdrawInquiryResult, error) {
	t.Helper()
	return f.module.WithdrawCaseInquiry(context.Background(), WithdrawCaseInquiryInput{InquiryID: inquiryID, AdminID: inquiryWithdraw, Action: inquiryAction})
}

func (f *fixture) secureFiles(t *testing.T, uploader sellerfixture.Uploader, names ...string) []string {
	t.Helper()
	tokens := make([]string, len(names))
	for i, name := range names {
		data := sellerfixture.EvidencePDF(name)
		put, err := f.media.PutSecure(context.Background(), uploader, bytes.NewReader(data), int64(len(data)))
		must(t, err)
		tokens[i] = put.Token
	}
	return tokens
}

func (f *fixture) decideNone(t *testing.T, c Case) (CaseDetail, error) {
	t.Helper()
	return f.module.DecideCase(context.Background(), f.chosen(DecideInput{
		CaseID: c.ID, Version: c.Version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(10), Action: "/test/Decide"}, Decision: DecisionNoViolation,
	}))
}

func (f *fixture) inquiriesOf(t *testing.T, caseID ids.CaseID) []AdminInquiry {
	t.Helper()
	var out []AdminInquiry
	var after *InquiryCursor
	for {
		page, err := f.module.CaseInquiries(context.Background(), CaseInquiryListInput{CaseID: caseID, PageSize: 2, After: after})
		must(t, err)
		out = append(out, page.Items...)
		if page.Next == nil {
			return out
		}
		after = page.Next
	}
}

func (f *fixture) caseAuditRows(t *testing.T, caseID ids.CaseID) int {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM adminaudit.records WHERE target_type = 'moderation_case' AND target_id = $1", caseID.String())
}

func TestCreateInquiryStartsTheWaitAndAllowsOnlyOneOpenInquiry(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	c := f.storeCase(t, policy.Fraud)
	if !c.Open() || c.AwaitingSeller || !c.CanCreateInquiry() || c.PausedAt != nil {
		t.Fatalf("發詢問之前：%+v", c.Case)
	}
	f.advance(time.Hour)
	r, err := f.inquire(t, c.ID, InquiryKindExplanation, "  請說明這批商品的保存方式  ")
	must(t, err)
	i := r.Inquiry
	if r.Replayed || i.State() != InquiryStateOpen || i.Kind != InquiryKindExplanation || i.Message != "請說明這批商品的保存方式" || i.CaseID != c.ID || i.StoreID != c.storeID ||
		i.CreatedByAdminID != inquiryCreator || !i.CreatedAt.Equal(f.clock()) || !i.DueAt.Equal(f.clock().Add(InquiryDefaultDue)) ||
		len(i.Availability.RecordReply) != 0 || len(i.Availability.Withdraw) != 0 {
		t.Fatalf("inquiry=%+v", i)
	}
	got := r.Case
	if !got.AwaitingSeller || got.Version != c.Version+1 || got.CanCreateInquiry() || got.PausedAt == nil || !got.PausedAt.Equal(f.clock()) || !got.DueAt.Equal(c.DueAt) {
		t.Fatalf("case=%+v", got)
	}
	if n := f.caseAuditRows(t, c.ID); n != 1 {
		t.Fatalf("稽核 %d 筆", n)
	}

	_, err = f.inquire(t, c.ID, InquiryKindRecords, "再問一次")
	wantBlocked(t, err, "這個案件已有一筆詢問在等賣家回覆。")
	if f.count(t, "SELECT count(*) FROM moderation.case_inquiries WHERE case_id = $1", c.ID) != 1 {
		t.Fatal("被擋下的詢問寫入了")
	}

	other := f.storeCase(t, policy.Fraud)
	due := func(d time.Duration) *time.Time { v := f.clock().Add(d); return &v }
	for name, tt := range map[string]struct {
		in    CreateCaseInquiryInput
		field string
	}{
		"沒選種類":      {CreateCaseInquiryInput{Message: "x"}, "Kind"},
		"種類不認得":     {CreateCaseInquiryInput{Kind: "PHONE", Message: "x"}, "Kind"},
		"說明是空白":     {CreateCaseInquiryInput{Kind: InquiryKindRecords, Message: " \n "}, "Message"},
		"說明太長":      {CreateCaseInquiryInput{Kind: InquiryKindRecords, Message: strings.Repeat("字", 2001)}, "Message"},
		"期限早於 1 天":  {CreateCaseInquiryInput{Kind: InquiryKindRecords, Message: "x", DueAt: due(24*time.Hour - time.Second)}, "DueAt"},
		"期限晚於 14 天": {CreateCaseInquiryInput{Kind: InquiryKindRecords, Message: "x", DueAt: due(14*24*time.Hour + time.Second)}, "DueAt"},
		"期限是過去":     {CreateCaseInquiryInput{Kind: InquiryKindRecords, Message: "x", DueAt: due(-time.Hour)}, "DueAt"},
	} {
		tt.in.CaseID, tt.in.AdminID, tt.in.Action = other.ID, inquiryCreator, inquiryAction
		_, err := f.module.CreateCaseInquiry(ctx, tt.in)
		if fields := invalidFields(t, err); !slices.Equal(fields, []string{tt.field}) {
			t.Errorf("%s：欄位=%v err=%v", name, fields, err)
		}
	}
	if _, err := f.module.CreateCaseInquiry(ctx, CreateCaseInquiryInput{CaseID: other.ID, Kind: InquiryKindRecords, Message: "x"}); err == nil {
		t.Error("沒有管理員的指令要被擋下")
	}
	if f.count(t, "SELECT count(*) FROM moderation.case_inquiries WHERE case_id = $1", other.ID) != 0 {
		t.Fatal("不合法的輸入寫入了")
	}
	for _, d := range []time.Duration{24 * time.Hour, 14 * 24 * time.Hour} {
		c2 := f.storeCase(t, policy.Fraud)
		in := CreateCaseInquiryInput{CaseID: c2.ID, AdminID: inquiryCreator, Action: inquiryAction, Kind: InquiryKindRecords, Message: "x", DueAt: due(d)}
		r, err := f.module.CreateCaseInquiry(ctx, in)
		must(t, err)
		if !r.Inquiry.DueAt.Equal(*in.DueAt) {
			t.Errorf("期限 %v：%v", d, r.Inquiry.DueAt)
		}
	}
	_, err = f.inquire(t, ids.New[ids.CaseID](uuid.NewV7), InquiryKindRecords, "x")
	wantKind(t, err, apperr.KindNotFound)
}

func TestInquiryPausesTheDeadlineAndReplyOrWithdrawalResumesIt(t *testing.T) {
	t.Parallel()
	f := setup(t)
	replied, withdrawn := f.storeCase(t, policy.Fraud), f.storeCase(t, policy.Fraud)
	f.advance(time.Hour)
	first, second := f.mustInquire(t, replied.ID), f.mustInquire(t, withdrawn.ID)
	f.advance(5 * time.Hour)
	got, err := f.reply(t, first.Inquiry.ID, f.clock())
	must(t, err)
	if got.Case.PausedAt != nil || got.Case.AwaitingSeller || !got.Case.DueAt.Equal(replied.DueAt.Add(5*time.Hour)) {
		t.Fatalf("回覆後要把暫停的時間加回期限：%+v（原期限 %v）", got.Case, replied.DueAt)
	}
	w, err := f.withdraw(t, second.Inquiry.ID)
	must(t, err)
	if w.Case.PausedAt != nil || !w.Case.DueAt.Equal(withdrawn.DueAt.Add(5*time.Hour)) {
		t.Fatalf("撤回後要把暫停的時間加回期限：%+v", w.Case)
	}
}

func TestAPausedCaseLeavesTheReviewQueueUntilItResumes(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.storeCase(t, policy.Fraud)
	queued := func() (time.Time, bool) {
		t.Helper()
		row, ok := f.reviewSet(t, "review_moderation_case", f.clock())[c.ID.String()]
		if !ok {
			return time.Time{}, false
		}
		return *row.Due, true
	}
	if due, ok := queued(); !ok || !due.Equal(c.DueAt) {
		t.Fatalf("進行中的案件照期限列出：%v %v", due, ok)
	}
	f.advance(time.Hour)
	inquiry := f.mustInquire(t, c.ID)
	if due, ok := queued(); ok {
		t.Fatalf("等賣家回覆時不列：%v", due)
	}
	f.advance(5 * time.Hour)
	_, err := f.reply(t, inquiry.Inquiry.ID, f.clock())
	must(t, err)
	if due, ok := queued(); !ok || !due.Equal(c.DueAt.Add(5*time.Hour)) {
		t.Fatalf("恢復後帶新期限回到待辦：%v %v", due, ok)
	}
}

func TestFoodSafetyCaseIsNotPausedByAnInquiry(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.foodCase(t)
	f.advance(time.Hour)
	r := f.mustInquire(t, c.ID)
	if r.Case.PausedAt != nil || !r.Case.AwaitingSeller || !r.Case.DueAt.Equal(c.DueAt) {
		t.Fatalf("食安不暫停：%+v", r.Case)
	}
}

func TestANewSubmissionResumesAPausedCase(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.storeCase(t, policy.Fraud)
	f.advance(time.Hour)
	r := f.mustInquire(t, c.ID)
	f.advance(3 * time.Hour)
	f.reportTarget(t, storeTarget(c.storeID), policy.Fraud)
	got := f.caseNow(t, c.ID)
	if got.PausedAt != nil || !got.AwaitingSeller {
		t.Fatalf("有新的送出就回到待辦，詢問照樣開著：%+v", got)
	}
	if want := f.clock().Add(c.DueAt.Sub(c.OpenedAt)); got.DueAt.After(c.DueAt.Add(3*time.Hour)) || got.DueAt.After(want) {
		t.Fatalf("期限=%v", got.DueAt)
	}
	after, err := f.reply(t, r.Inquiry.ID, f.clock())
	must(t, err)
	if !after.Case.DueAt.Equal(got.DueAt) {
		t.Fatalf("已經回到待辦的案件，回覆不再加時間：%v → %v", got.DueAt, after.Case.DueAt)
	}
}

func TestOnlyStoreSubjectCasesCanBeInquired(t *testing.T) {
	t.Parallel()
	f := setup(t)
	reported, _ := f.newBuyer(t)
	c := f.reportTarget(t, Target{Kind: TargetBuyer, BuyerID: reported}, policy.Harassment).Case
	_, err := f.inquire(t, c.ID, InquiryKindRecords, "x")
	wantKind(t, err, apperr.KindFailedPrecondition)
	storeID, _ := f.storeSubject(t)
	_, err = f.db.Conn(context.Background()).Exec(context.Background(), `INSERT INTO moderation.case_inquiries (id, case_id, store_id, kind, message, created_at, created_by_admin_id, due_at)
		VALUES (uuidv7(), $1, $2, 'RECORDS', 'x', now(), '00000000-0000-7000-8000-000000000001', now() + interval '1 day')`, c.ID, storeID)
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.ConstraintName != "case_inquiries_case_fkey" {
		t.Fatalf("買家主體的案件要被外鍵擋下：%v", err)
	}
}

func TestCreateInquiryIsBlockedOnAClosedCase(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.foodCase(t)
	_, err := f.decideNone(t, c.Case)
	must(t, err)
	_, err = f.inquire(t, c.ID, InquiryKindRecords, "x")
	wantBlocked(t, err, "案件已結案。")
	if f.count(t, "SELECT count(*) FROM moderation.case_inquiries") != 0 {
		t.Fatal("已結案的案件寫入了詢問")
	}
}

func TestCreateInquiryIsBlockedOnlyOnceTheStoreWasPurged(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	waiting := f.foodCase(t)
	open := f.mustInquire(t, waiting.ID)
	product := f.listedProduct(t, waiting.storeID, "蜂蜜")
	idle := f.reportTarget(t, productTarget(product), policy.Fraud).Case

	_, err := sellerfixture.Close(ctx, f.db, f.seller, waiting.account)
	must(t, err)
	if got := f.caseNow(t, idle.ID); !got.CanCreateInquiry() || !f.caseNow(t, waiting.ID).AwaitingSeller {
		t.Fatalf("只是關店不擋：%+v", got)
	}
	r, err := f.inquire(t, idle.ID, InquiryKindRecords, "店家已關閉，帳號還在")
	must(t, err)
	_, err = f.withdraw(t, r.Inquiry.ID)
	must(t, err)

	f.advance(retention.Period(retention.StoreClosure) + time.Second)
	n, err := f.seller.PurgePII(ctx)
	must(t, err)
	if n != 1 || !f.purged(t, waiting.storeID) {
		t.Fatalf("purged=%d", n)
	}
	_, err = f.inquire(t, idle.ID, InquiryKindRecords, "x")
	wantBlocked(t, err, "店家資料已依保留期限清除，沒有聯絡資料可以詢問賣家。")
	if got := f.caseNow(t, idle.ID); got.CanCreateInquiry() {
		t.Fatal("已清理的店家，案件不能發詢問（can_create_inquiry 要是 false）")
	}
	still := f.inquiriesOf(t, waiting.ID)
	if len(still) != 1 || still[0].State() != InquiryStateOpen || len(still[0].Availability.RecordReply) != 0 || len(still[0].Availability.Withdraw) != 0 {
		t.Fatalf("清理之後仍開著的詢問：%+v", still)
	}
	if open.Inquiry.DueAt.Add(time.Second).Before(still[0].DueAt) {
		t.Fatal("逾期照常")
	}
}

func TestCreateInquiryRequestIDReplaysTheSameInquiry(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	c := f.foodCase(t)
	req := uuid.NewV4()
	in := CreateCaseInquiryInput{CaseID: c.ID, AdminID: inquiryCreator, Action: inquiryAction, Kind: InquiryKindRecords, Message: "提供紀錄", RequestID: &req}
	first, err := f.module.CreateCaseInquiry(ctx, in)
	must(t, err)
	again, err := f.module.CreateCaseInquiry(ctx, in)
	must(t, err)
	if !again.Replayed || again.Inquiry.ID != first.Inquiry.ID || f.count(t, "SELECT count(*) FROM moderation.case_inquiries") != 1 || f.caseAuditRows(t, c.ID) != 1 {
		t.Fatalf("again=%+v", again)
	}
	in.Message = "別的內容"
	_, err = f.module.CreateCaseInquiry(ctx, in)
	wantKind(t, err, apperr.KindInvalidInput)
}

func TestConcurrentInquiriesOnOneCaseLeaveExactlyOneOpen(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.foodCase(t)
	errs := make([]error, 6)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range errs {
		wg.Go(func() {
			<-start
			_, errs[i] = f.inquire(t, c.ID, InquiryKindRecords, fmt.Sprintf("第 %d 次", i))
		})
	}
	close(start)
	wg.Wait()
	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
			continue
		}
		wantKind(t, err, apperr.KindFailedPrecondition)
	}
	if ok != 1 || f.count(t, "SELECT count(*) FROM moderation.case_inquiries WHERE reply_received_at IS NULL AND withdrawn_at IS NULL") != 1 {
		t.Fatalf("成功 %d 次，errs=%v", ok, errs)
	}
}

func TestRecordInquiryReply(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	c := f.foodCase(t)
	i := f.mustInquire(t, c.ID).Inquiry
	f.advance(2 * time.Hour)
	for name, tt := range map[string]struct {
		in    RecordCaseInquiryReplyInput
		field string
	}{
		"管道不認得":   {RecordCaseInquiryReplyInput{Channel: "FAX", ReceivedAt: f.clock(), Body: "x"}, "Channel"},
		"不能用賣家中心": {RecordCaseInquiryReplyInput{Channel: InquiryChannelSellerCenter, ReceivedAt: f.clock(), Body: "x"}, "Channel"},
		"內容是空白":   {RecordCaseInquiryReplyInput{Channel: InquiryChannelPhone, ReceivedAt: f.clock(), Body: "  "}, "Body"},
		"收到時間在未來": {RecordCaseInquiryReplyInput{Channel: InquiryChannelPhone, ReceivedAt: f.clock().Add(time.Hour), Body: "x"}, "ReceivedAt"},
	} {
		tt.in.InquiryID, tt.in.AdminID, tt.in.Action = i.ID, inquiryRecorder, inquiryAction
		_, err := f.module.RecordCaseInquiryReply(ctx, tt.in)
		if fields := invalidFields(t, err); !slices.Equal(fields, []string{tt.field}) {
			t.Errorf("%s：欄位=%v err=%v", name, fields, err)
		}
	}
	tokens := f.secureFiles(t, sellerfixture.Uploader{AdminID: inquiryRecorder}, "m0", "m1")
	r, err := f.reply(t, i.ID, f.clock().Add(-time.Hour), tokens...)
	must(t, err)
	if r.AlreadyRecorded || r.Inquiry.State() != InquiryStateReplied || len(r.Inquiry.Reply.Evidence) != 2 || r.Inquiry.Reply.RecordedByAdminID != inquiryRecorder ||
		!r.Inquiry.Reply.ReceivedAt.Equal(f.clock().Add(-time.Hour)) || r.Case.AwaitingSeller {
		t.Fatalf("r=%+v", r)
	}
	again, err := f.reply(t, i.ID, f.clock())
	must(t, err)
	if !again.AlreadyRecorded || f.caseAuditRows(t, c.ID) != 2 {
		t.Fatalf("again=%+v audit=%d", again, f.caseAuditRows(t, c.ID))
	}
}

func TestWithdrawInquiry(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.foodCase(t)
	i := f.mustInquire(t, c.ID).Inquiry
	f.advance(time.Hour)
	w, err := f.withdraw(t, i.ID)
	must(t, err)
	if w.AlreadyWithdrawn || w.Inquiry.State() != InquiryStateWithdrawn || w.Inquiry.Withdrawn.AdminID != inquiryWithdraw || w.Case.AwaitingSeller || !w.Case.CanCreateInquiry() {
		t.Fatalf("w=%+v", w)
	}
	again, err := f.withdraw(t, i.ID)
	must(t, err)
	if !again.AlreadyWithdrawn || f.caseAuditRows(t, c.ID) != 2 {
		t.Fatalf("again=%+v", again)
	}
	_, err = f.reply(t, i.ID, f.clock())
	wantBlocked(t, err, "這筆詢問已撤回。")
	_, err = f.withdraw(t, ids.New[ids.CaseInquiryID](uuid.NewV7))
	wantKind(t, err, apperr.KindNotFound)
}

func TestClosingTheCaseWithdrawsItsOpenInquiry(t *testing.T) {
	t.Parallel()
	f := setup(t)
	decided := f.storeCase(t, policy.Fraud)
	r := f.mustInquire(t, decided.ID)
	f.advance(time.Hour)
	closed, err := f.decideNone(t, r.Case)
	must(t, err)
	inquiries := f.inquiriesOf(t, decided.ID)
	w := inquiries[0].Withdrawn
	if len(inquiries) != 1 || inquiries[0].ID != r.Inquiry.ID || w == nil || w.Cause != InquiryWithdrawCaseClosed || w.AdminID != idfixture.Admin(10) || !w.At.Equal(f.clock()) {
		t.Fatalf("inquiries=%+v", inquiries)
	}
	if closed.Case.Open() || closed.Case.PausedAt != nil || closed.Case.AwaitingSeller {
		t.Fatalf("case=%+v", closed.Case)
	}

	replied := f.foodCase(t)
	ri := f.mustInquire(t, replied.ID)
	got, err := f.reply(t, ri.Inquiry.ID, f.clock())
	must(t, err)
	_, err = f.decideNone(t, got.Case)
	must(t, err)
	if got := f.inquiriesOf(t, replied.ID)[0]; got.State() != InquiryStateReplied {
		t.Fatalf("已回覆的詢問被動了：%+v", got)
	}
}

func TestDecideAndAConcurrentReplyNeverLeaveAnOpenInquiryOnAClosedCase(t *testing.T) {
	testdb.RequireStress(t)
	t.Parallel()
	f := setup(t)
	for range 100 {
		c := f.foodCase(t)
		r := f.mustInquire(t, c.ID)
		var wg sync.WaitGroup
		var decideErr, replyErr error
		wg.Go(func() { _, decideErr = f.decideNone(t, r.Case) })
		wg.Go(func() { _, replyErr = f.reply(t, r.Inquiry.ID, f.clock()) })
		wg.Wait()
		switch got := f.inquiriesOf(t, c.ID)[0]; got.State() {
		case InquiryStateOpen:
			t.Fatalf("結束之後詢問還開著：%+v decide=%v reply=%v", got, decideErr, replyErr)
		case InquiryStateReplied:
			if replyErr != nil {
				t.Fatalf("回覆成功了卻回錯誤：%v", replyErr)
			}
			if decideErr != nil {
				wantKind(t, decideErr, apperr.KindVersionConflict)
			}
		case InquiryStateWithdrawn:
			must(t, decideErr)
			wantBlocked(t, replyErr, "這筆詢問已撤回。")
		}
	}
}

func TestInquiryCommandsAdvanceTheCaseVersion(t *testing.T) {
	t.Parallel()
	f := setup(t)
	staleDecision := func(name string, c Case) {
		t.Helper()
		_, err := f.decideNone(t, c)
		if apperr.KindOf(err) != apperr.KindVersionConflict {
			t.Errorf("%s：用舊 etag 的決定要回版本衝突：%v", name, err)
		}
	}
	created := f.foodCase(t)
	f.mustInquire(t, created.ID)
	staleDecision("發詢問", created.Case)

	replied := f.foodCase(t)
	ir := f.mustInquire(t, replied.ID)
	_, err := f.reply(t, ir.Inquiry.ID, f.clock())
	must(t, err)
	staleDecision("記下回覆", ir.Case)

	withdrawn := f.foodCase(t)
	iw := f.mustInquire(t, withdrawn.ID)
	_, err = f.withdraw(t, iw.Inquiry.ID)
	must(t, err)
	staleDecision("撤回", iw.Case)
}

func TestInquiryEvidenceReadIsRecordedBeforeTheRead(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	c := f.foodCase(t)
	i := f.mustInquire(t, c.ID).Inquiry
	_, err := f.reply(t, i.ID, f.clock(), f.secureFiles(t, sellerfixture.Uploader{AdminID: inquiryRecorder}, "m0", "m1")...)
	must(t, err)
	for name, in := range map[string]ReadEvidenceInput{
		"位置沒有附件":     {AdminID: idfixture.Admin(9), Kind: EvidenceInquiry, RefID: i.ID.UUID(), Position: 2},
		"負的位置":       {AdminID: idfixture.Admin(9), Kind: EvidenceInquiry, RefID: i.ID.UUID(), Position: -1},
		"位置超出上限":     {AdminID: idfixture.Admin(9), Kind: EvidenceInquiry, RefID: i.ID.UUID(), Position: 5},
		"不存在的詢問":     {AdminID: idfixture.Admin(9), Kind: EvidenceInquiry, RefID: uuid.NewV7(), Position: 0},
		"以案件 ID 讀":   {AdminID: idfixture.Admin(9), Kind: EvidenceInquiry, RefID: c.ID.UUID(), Position: 0},
		"以詢問 ID 讀通報": {AdminID: idfixture.Admin(9), Kind: EvidenceReport, RefID: i.ID.UUID(), Position: 0},
		"以詢問 ID 讀申覆": {AdminID: idfixture.Admin(9), Kind: EvidenceRequest, RefID: i.ID.UUID(), Position: 0},
	} {
		if _, err := f.module.ReadEvidence(ctx, in); apperr.KindOf(err) != apperr.KindNotFound {
			t.Fatalf("%s：%v", name, err)
		}
	}
	if f.count(t, "SELECT count(*) FROM moderation.evidence_accesses") != 0 {
		t.Fatal("找不到的附件不能留下紀錄")
	}
	read, err := f.module.ReadEvidence(ctx, ReadEvidenceInput{AdminID: idfixture.Admin(9), Kind: EvidenceInquiry, RefID: i.ID.UUID(), Position: 1})
	must(t, err)
	if !bytes.Equal(fileData(t, read), evidencePDF("m1")) || read.ContentType != "application/pdf" {
		t.Fatalf("read type=%s", read.ContentType)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.evidence_accesses WHERE inquiry_id = $1 AND report_id IS NULL AND request_id IS NULL AND position = 1 AND admin_id = '00000000-0000-7000-8000-000000000009' AND accessed_at = $2", i.ID, f.clock()); n != 1 {
		t.Fatalf("讀取紀錄=%d", n)
	}
	f.exec(t, "ALTER TABLE moderation.evidence_accesses ADD CONSTRAINT test_no_writes CHECK (false) NOT VALID")
	read, err = f.module.ReadEvidence(ctx, ReadEvidenceInput{AdminID: idfixture.Admin(9), Kind: EvidenceInquiry, RefID: i.ID.UUID(), Position: 0})
	if err == nil || read.Body != nil {
		t.Fatalf("紀錄寫不進去就不能讀：err=%v", err)
	}
}

func TestCaseListAwaitingSellerFollowsTheOpenInquiry(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	var waiting, others []ids.CaseID
	w := f.storeCase(t, policy.Fraud)
	f.mustInquire(t, w.ID)
	food := f.foodCase(t)
	f.mustInquire(t, food.ID)
	waiting = append(waiting, w.ID, food.ID)
	others = append(others, f.storeCase(t, policy.Fraud).ID)
	replied := f.storeCase(t, policy.Fraud)
	ri := f.mustInquire(t, replied.ID)
	_, err := f.reply(t, ri.Inquiry.ID, f.clock())
	must(t, err)
	others = append(others, replied.ID)
	resubmitted := f.storeCase(t, policy.Fraud)
	f.mustInquire(t, resubmitted.ID)
	f.reportTarget(t, storeTarget(resubmitted.storeID), policy.Fraud)
	waiting = append(waiting, resubmitted.ID)
	closed := f.storeCase(t, policy.Fraud)
	ci := f.mustInquire(t, closed.ID)
	_, err = f.decideNone(t, ci.Case)
	must(t, err)

	list := func(filter CaseFilter) []ids.CaseID {
		var out []ids.CaseID
		for _, c := range f.allUnifiedCases(t, filter, 2) {
			out = append(out, c.ID)
		}
		slices.SortFunc(out, ids.CaseID.Compare)
		return out
	}
	slices.SortFunc(waiting, ids.CaseID.Compare)
	if got := list(CaseFilter{AwaitingSeller: true}); !slices.Equal(got, waiting) {
		t.Fatalf("awaiting_seller=%v，預期 %v（等賣家看未回覆的詢問，不看暫停）", got, waiting)
	}
	all := f.allUnifiedCases(t, CaseFilter{}, 100)
	for _, c := range all {
		if c.AwaitingSeller != slices.Contains(waiting, c.ID) {
			t.Errorf("案件 %s awaiting=%v", c.ID, c.AwaitingSeller)
		}
	}
	if len(all) != len(waiting)+len(others)+1 {
		t.Fatalf("案件 %d 個", len(all))
	}
	_, err = f.module.Cases(ctx, CaseFilter{AwaitingSeller: true, State: CaseClosed}, nil, 10)
	must(t, err)
}

func TestListInquiriesIsOldestFirstAndPaged(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	c := f.foodCase(t)
	var want []ids.CaseInquiryID
	for range 5 {
		f.advance(time.Minute)
		r := f.mustInquire(t, c.ID)
		want = append(want, r.Inquiry.ID)
		f.advance(time.Minute)
		_, err := f.withdraw(t, r.Inquiry.ID)
		must(t, err)
	}
	var list []ids.CaseInquiryID
	for _, i := range f.inquiriesOf(t, c.ID) {
		list = append(list, i.ID)
	}
	if !slices.Equal(list, want) {
		t.Fatalf("ids=%v want=%v", list, want)
	}
	_, err := f.module.CaseInquiries(ctx, CaseInquiryListInput{CaseID: ids.New[ids.CaseID](uuid.NewV7)})
	wantKind(t, err, apperr.KindNotFound)
}

func TestCaseInquirySchemaConstraints(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	s := f.foodCase(t)
	other := f.foodCase(t)
	c, busy := s, other
	f.mustInquire(t, busy.ID)
	repliedCase := f.foodCase(t)
	repliedInquiry := f.mustInquire(t, repliedCase.ID).Inquiry
	_, err := f.reply(t, repliedInquiry.ID, f.clock(), f.secureFiles(t, sellerfixture.Uploader{AdminID: inquiryRecorder}, "e0")...)
	must(t, err)

	creator := idfixture.Admin(1).String()
	insert := func(caseID ids.CaseID, storeID ids.StoreID, admin, due string, extraColumns, extraValues string) string {
		return fmt.Sprintf("INSERT INTO moderation.case_inquiries (id, case_id, store_id, kind, message, created_at, created_by_admin_id, due_at%s) VALUES (uuidv7(), '%s', '%s', 'RECORDS', 'x', now(), '%s', %s%s)",
			extraColumns, caseID, storeID, admin, due, extraValues)
	}
	valid := func(extraColumns, extraValues string) string {
		return insert(c.ID, s.storeID, creator, "now() + interval '1 day'", extraColumns, extraValues)
	}
	replyColumns := ", reply_body, reply_channel, reply_received_at, reply_recorded_at, reply_recorded_by_admin_id"
	sellerReplyColumns := replyColumns + ", replied_by_account_id"
	accountReplyColumns := ", reply_body, reply_channel, reply_received_at, reply_recorded_at, replied_by_account_id"
	withdrawColumns := ", withdrawn_at, withdrawn_by_admin_id, withdraw_cause"
	for _, v := range []struct{ name, constraint, sql string }{
		{"店家不是案件的店家", "case_inquiries_case_fkey", insert(c.ID, other.storeID, creator, "now() + interval '1 day'", "", "")},
		{"種類不認得", "case_inquiries_kind_check", strings.Replace(valid("", ""), "'RECORDS'", "'PHONE'", 1)},
		{"說明是空字串", "case_inquiries_message_check", strings.Replace(valid("", ""), "'x'", "''", 1)},
		{"說明超過 2000 字", "case_inquiries_message_check", strings.Replace(valid("", ""), "'x'", "repeat('字', 2001)", 1)},
		{"期限不晚於建立", "case_inquiries_due_check", insert(c.ID, s.storeID, creator, "now()", "", "")},
		{"只有 request_id", "case_inquiries_request_check", valid(", request_id", ", uuidv7()")},
		{"只有 request_hash", "case_inquiries_request_check", valid(", request_hash", ", '\\x01'")},
		{"回覆只有內容", "case_inquiries_reply_check", valid(", reply_body", ", 'x'")},
		{"回覆管道不認得", "case_inquiries_reply_check", valid(replyColumns, ", 'x', 'SMS', now(), now(), '00000000-0000-7000-8000-000000000001'")},
		{"回覆內容超過 4000 字", "case_inquiries_reply_check", valid(replyColumns, ", repeat('字', 4001), 'PHONE', now(), now(), '00000000-0000-7000-8000-000000000001'")},
		{"收到早於建立", "case_inquiries_reply_check", valid(replyColumns, ", 'x', 'PHONE', now() - interval '1 day', now(), '00000000-0000-7000-8000-000000000001'")},
		{"記下早於收到", "case_inquiries_reply_check", valid(replyColumns, ", 'x', 'PHONE', now() + interval '1 hour', now(), '00000000-0000-7000-8000-000000000001'")},
		{"撤回只有時間", "case_inquiries_withdraw_check", valid(", withdrawn_at", ", now()")},
		{"撤回原因不認得", "case_inquiries_withdraw_check", valid(withdrawColumns, ", now(), '00000000-0000-7000-8000-000000000001', 'OTHER'")},
		{"撤回早於建立", "case_inquiries_withdraw_check", valid(withdrawColumns, ", now() - interval '1 day', '00000000-0000-7000-8000-000000000001', 'ADMIN'")},
		{"賣家中心的回覆沒有帳號", "case_inquiries_reply_check", valid(replyColumns, ", 'x', 'SELLER_CENTER', now(), now(), '00000000-0000-7000-8000-000000000001'")},
		{"賣家中心的回覆同時有管理員與帳號", "case_inquiries_reply_check", valid(sellerReplyColumns, ", 'x', 'SELLER_CENTER', now(), now(), '00000000-0000-7000-8000-000000000001', '00000000-0000-7000-800a-000000000005'")},
		{"管理員記下的回覆同時有帳號", "case_inquiries_reply_check", valid(sellerReplyColumns, ", 'x', 'PHONE', now(), now(), '00000000-0000-7000-8000-000000000001', '00000000-0000-7000-800a-000000000005'")},
		{"系統外管道的回覆由帳號作者", "case_inquiries_reply_check", valid(accountReplyColumns, ", 'x', 'PHONE', now(), now(), '00000000-0000-7000-800a-000000000005'")},
		{"只有回覆的帳號", "case_inquiries_reply_check", valid(", replied_by_account_id", ", '00000000-0000-7000-800a-000000000005'")},
		{"回覆與撤回同時存在", "case_inquiries_terminal_check", valid(replyColumns+withdrawColumns, ", 'x', 'PHONE', now(), now(), '00000000-0000-7000-8000-000000000001', now(), '00000000-0000-7000-8000-000000000001', 'ADMIN'")},
		{"同一個案件第二筆還沒結束的詢問", "case_inquiries_one_open", insert(busy.ID, other.storeID, creator, "now() + interval '1 day'", "", "")},
		{"附件位置超過 4", "case_inquiry_reply_evidence_position_check", fmt.Sprintf("INSERT INTO moderation.case_inquiry_reply_evidence (inquiry_id, position, asset_id, object_key) VALUES ('%s', 5, '019c0000-0000-7000-8000-0000000000a1', 'k')", repliedInquiry.ID)},
		{"附件的 object key 是空字串", "case_inquiry_reply_evidence_asset_check", fmt.Sprintf("INSERT INTO moderation.case_inquiry_reply_evidence (inquiry_id, position, asset_id, object_key) VALUES ('%s', 4, '019c0000-0000-7000-8000-0000000000a1', '')", repliedInquiry.ID)},
		{"附件掛在不存在的詢問", "case_inquiry_reply_evidence_inquiry_id_fkey", "INSERT INTO moderation.case_inquiry_reply_evidence (inquiry_id, position, asset_id, object_key) VALUES (uuidv7(), 0, '019c0000-0000-7000-8000-0000000000a1', 'k')"},
		{"讀取紀錄沒有擁有者", "evidence_accesses_owner_check", "INSERT INTO moderation.evidence_accesses (access_id, position, admin_id, accessed_at) VALUES (uuidv7(), 0, '00000000-0000-7000-8000-000000000001', now())"},
		{"讀取紀錄指向不存在的附件", "evidence_accesses_inquiry_fkey", fmt.Sprintf("INSERT INTO moderation.evidence_accesses (access_id, inquiry_id, position, admin_id, accessed_at) VALUES (uuidv7(), '%s', 4, '00000000-0000-7000-8000-000000000001', now())", repliedInquiry.ID)},
	} {
		f.wantViolates(t, v.name, v.constraint, v.sql)
	}
	_, err = f.db.Conn(ctx).Exec(ctx, fmt.Sprintf("INSERT INTO moderation.case_inquiry_reply_evidence (inquiry_id, position, asset_id, object_key) VALUES ('%s', 0, '019c0000-0000-7000-8000-0000000000a1', 'k')", repliedInquiry.ID))
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.ConstraintName != "case_inquiry_reply_evidence_pkey" {
		t.Errorf("附件位置重複要被主鍵擋下：%v", err)
	}
	req := "'0199aaaa-0000-4000-8000-000000000002'"
	_, err = f.db.Conn(ctx).Exec(ctx, valid(", request_id, request_hash", ", "+req+", '\\x01'"))
	must(t, err)
	duplicate := func(admin string) string {
		return insert(c.ID, s.storeID, admin, "now() + interval '1 day'", withdrawColumns+", request_id, request_hash", ", now(), '00000000-0000-7000-8000-000000000001', 'ADMIN', "+req+", '\\x01'")
	}
	f.wantViolates(t, "同一位管理員重複 request_id", "case_inquiries_request_key", duplicate(creator))
	_, err = f.db.Conn(ctx).Exec(ctx, duplicate(idfixture.Admin(2).String()))
	must(t, err)
}

func TestCreateInquiryPublishesCaseInquiryCreatedOnceInTheSameTransaction(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	c := f.foodCase(t)
	accountID, s := c.account, c
	created := record[CaseInquiryCreated](f)
	req := uuid.NewV4()
	due := f.clock().Add(25 * time.Hour)
	in := CreateCaseInquiryInput{CaseID: c.ID, AdminID: inquiryCreator, Action: inquiryAction, Kind: InquiryKindRecords, Message: "提供紀錄", DueAt: &due, RequestID: &req}
	first, err := f.module.CreateCaseInquiry(ctx, in)
	must(t, err)
	got := created.all()
	if len(got) != 1 {
		t.Fatalf("events=%d", len(got))
	}
	e := got[0]
	if e.InquiryID != first.Inquiry.ID || e.CaseID != c.ID || e.StoreID != s.storeID || e.AccountID != accountID || e.Kind != InquiryKindRecords ||
		!e.DueAt.Equal(first.Inquiry.DueAt) || e.EventID == uuid.Nil() || e.OccurredAt.IsZero() {
		t.Fatalf("event=%+v inquiry=%+v", e, first.Inquiry)
	}
	again, err := f.module.CreateCaseInquiry(ctx, in)
	must(t, err)
	if !again.Replayed || len(created.all()) != 1 {
		t.Fatalf("重送不得再發事件：replayed=%v events=%d", again.Replayed, len(created.all()))
	}
}

func TestCreateInquiryEventFailureRollsBackTheInquiry(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.foodCase(t)
	events.Subscribe(f.bus, func(context.Context, CaseInquiryCreated) error { return errors.New("reject") })
	if _, err := f.inquire(t, c.ID, InquiryKindRecords, "提供紀錄"); err == nil {
		t.Fatal("event failure lost")
	}
	if n := f.countRows(t, "SELECT count(*) FROM moderation.case_inquiries"); n != 0 {
		t.Fatalf("inquiries=%d", n)
	}
}
