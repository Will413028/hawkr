//go:build integration

package moderation

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (f *fixture) allUnifiedCases(t *testing.T, filter CaseFilter, size int32) []Case {
	t.Helper()
	var out []Case
	var after *CaseCursor
	for {
		page, err := f.module.Cases(context.Background(), filter, after, size)
		must(t, err)
		out = append(out, page.Cases...)
		if page.Next == nil {
			return out
		}
		after = page.Next
	}
}

func (f *fixture) markReport(t *testing.T, c Case, reportID ids.ReportID, mark ReportMark) (CaseDetail, error) {
	t.Helper()
	in := MarkReportInput{ReportID: reportID, Version: c.Version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(31), Action: "/test/Mark"}}
	if mark != "" {
		in.Mark = &mark
	}
	return f.module.MarkReport(context.Background(), in)
}

func (f *fixture) mustMark(t *testing.T, c Case, reportID ids.ReportID, mark ReportMark) reportedCase {
	t.Helper()
	d, err := f.markReport(t, c, reportID, mark)
	must(t, err)
	return f.withReports(t, d)
}

type reportedCase struct {
	CaseDetail
	Reports []Report
}

func (f *fixture) withReports(t *testing.T, d CaseDetail) reportedCase {
	t.Helper()
	out := reportedCase{CaseDetail: d}
	in := CaseReportListInput{CaseID: d.Case.ID, PageSize: 7}
	for {
		page, err := f.module.CaseReports(context.Background(), in)
		must(t, err)
		out.Reports = append(out.Reports, page.Items...)
		if page.Next == nil {
			return out
		}
		in.After = page.Next
	}
}

func (f *fixture) changeSeverity(t *testing.T, c Case, severity policy.Severity, note string) (Case, error) {
	t.Helper()
	return f.module.ChangeCaseSeverity(context.Background(), ChangeSeverityInput{
		CaseID: c.ID, Version: c.Version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(11), Action: "/test/Severity"}, Severity: severity, Note: note,
	})
}

func reportOfCase(t *testing.T, d reportedCase, reportID ids.ReportID) int {
	t.Helper()
	i := slices.IndexFunc(d.Reports, func(r Report) bool { return r.ID == reportID })
	if i < 0 {
		t.Fatalf("案件沒有檢舉 %s", reportID)
	}
	return i
}

func (f *fixture) caseDetail(t *testing.T, id ids.CaseID) reportedCase {
	t.Helper()
	d, err := f.module.Case(context.Background(), id)
	must(t, err)
	return f.withReports(t, d)
}

func (f *fixture) reporterOutcome(t *testing.T, reporter ids.BuyerID, reportID ids.ReportID) Outcome {
	t.Helper()
	r, err := f.module.MyReport(context.Background(), reporter, reportID)
	must(t, err)
	return r.Item.Report.Outcome
}

type markedCase struct {
	Case
	storeID  ids.StoreID
	reporter ids.BuyerID
	report   ids.ReportID
}

func (f *fixture) markedCase(t *testing.T) markedCase {
	t.Helper()
	storeID, _ := f.storeSubject(t)
	reporter, _ := f.newBuyer(t)
	r := mustV[SubmitResult](t)(f.module.SubmitReport(context.Background(), SubmitInput{
		RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: storeTarget(storeID), Category: policy.Fraud, Description: "第一次",
	}))
	return markedCase{Case: f.caseNow(t, r.Case.ID), storeID: storeID, reporter: reporter, report: r.Report.ID}
}

func (f *fixture) supplementAs(t *testing.T, reporter ids.BuyerID, storeID ids.StoreID, description string) (SubmitResult, error) {
	t.Helper()
	return f.module.SubmitReport(context.Background(), SubmitInput{
		RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: storeTarget(storeID), Category: policy.Fraud, Description: description,
	})
}

func TestMarkReportIsAuditedVersionedAndClearable(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.markedCase(t)
	d := f.mustMark(t, c.Case, c.report, MarkDuplicate)
	got := d.Reports[reportOfCase(t, d, c.report)]
	if got.Mark != MarkDuplicate || got.MarkedByAdmin != idfixture.Admin(31) || got.MarkedAt == nil || !got.MarkedAt.Equal(f.clock()) || d.Case.Version != c.Version+1 || f.caseAuditRows(t, c.ID) != 1 {
		t.Fatalf("標記：%+v %+v", got, d.Case)
	}
	if same := f.mustMark(t, d.Case, c.report, MarkDuplicate); same.Case.Version != d.Case.Version || f.caseAuditRows(t, c.ID) != 1 {
		t.Fatalf("同一個標記不寫入：%+v", same.Case)
	}
	_, err := f.markReport(t, c.Case, c.report, MarkAbusive)
	wantKind(t, err, apperr.KindVersionConflict)
	cleared := f.mustMark(t, d.Case, c.report, "")
	if got := cleared.Reports[reportOfCase(t, cleared, c.report)]; got.Mark != "" || got.MarkedAt != nil || got.MarkedByAdmin != idfixture.Admin(0) {
		t.Fatalf("清除：%+v", got)
	}
	_, err = f.markReport(t, cleared.Case, c.report, ReportMark("SPAM"))
	wantKind(t, err, apperr.KindInvalidInput)
	_, err = f.markReport(t, cleared.Case, ids.New[ids.ReportID](uuid.NewV7), MarkAbusive)
	wantKind(t, err, apperr.KindNotFound)
	decided, err := f.decideNone(t, cleared.Case)
	must(t, err)
	_, err = f.markReport(t, decided.Case, c.report, MarkAbusive)
	wantKind(t, err, apperr.KindVersionConflict)
}

func TestInsufficientShowsImmediatelyAndASupplementClearsIt(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.markedCase(t)
	f.mustMark(t, c.Case, c.report, MarkInsufficient)
	if got := f.reporterOutcome(t, c.reporter, c.report); got != CaseOutcomeInsufficient {
		t.Fatalf("內容不足要立即看得到：%q", got)
	}
	f.advance(time.Minute)
	if _, err := f.supplementAs(t, c.reporter, c.storeID, "補充內容"); err != nil {
		t.Fatal(err)
	}
	if got := f.reporterOutcome(t, c.reporter, c.report); got != OutcomeNone {
		t.Fatalf("補充後要回到沒有結果：%q", got)
	}
	d := f.caseDetail(t, c.ID)
	if got := d.Reports[reportOfCase(t, d, c.report)]; got.Mark != "" {
		t.Fatalf("補充後標記要清除：%+v", got)
	}
}

func TestOnlyANewInsufficientMarkPublishesAtOnce(t *testing.T) {
	t.Parallel()
	f := setup(t)
	marked := record[ReportMarkedInsufficient](f)
	c := f.markedCase(t)
	d := f.mustMark(t, c.Case, c.report, MarkDuplicate)
	d = f.mustMark(t, d.Case, c.report, MarkAbusive)
	if got := marked.all(); len(got) != 0 {
		t.Fatalf("重複與濫用不立即發：%+v", got)
	}
	d = f.mustMark(t, d.Case, c.report, MarkInsufficient)
	f.mustMark(t, d.Case, c.report, MarkInsufficient)
	got := marked.all()
	if len(got) != 1 || got[0].ReportID != c.report || got[0].SubmissionSeq != 0 || got[0].ReporterBuyerID != c.reporter || !got[0].ReporterStoreID.IsZero() || !got[0].OccurredAt.Equal(f.clock()) {
		t.Fatalf("標記內容不足立即發一次，重送不發：%+v", got)
	}
	f.mustMark(t, d.Case, c.report, "")
	f.advance(time.Minute)
	_, err := f.supplementAs(t, c.reporter, c.storeID, "補充內容")
	must(t, err)
	f.mustMark(t, f.caseNow(t, c.ID), c.report, MarkInsufficient)
	if got := marked.all(); len(got) != 2 || got[1].SubmissionSeq != 1 || got[1].EventID == got[0].EventID {
		t.Fatalf("補充後再次標記帶新的送出序號：%+v", got)
	}
}

func TestDuplicateAndAbusiveStayHiddenUntilTheCaseIsDecidedAndSurviveSupplements(t *testing.T) {
	t.Parallel()
	for mark, outcome := range map[ReportMark]Outcome{MarkDuplicate: CaseOutcomeDuplicate, MarkAbusive: CaseOutcomeAbusive} {
		f := setup(t)
		c := f.markedCase(t)
		f.mustMark(t, c.Case, c.report, mark)
		if _, err := f.supplementAs(t, c.reporter, c.storeID, "補充內容"); err != nil {
			t.Fatal(err)
		}
		d := f.caseDetail(t, c.ID)
		if d.Reports[reportOfCase(t, d, c.report)].Mark != mark || f.reporterOutcome(t, c.reporter, c.report) != OutcomeNone {
			t.Fatalf("%s：結案前不通知，補充不清除", mark)
		}
		_, err := f.decideNone(t, d.Case)
		must(t, err)
		if got := f.reporterOutcome(t, c.reporter, c.report); got != outcome {
			t.Fatalf("%s：結案後的結果 %q", mark, got)
		}
	}
}

func TestMarkingEveryReportDoesNotCloseTheCase(t *testing.T) {
	t.Parallel()
	f := setup(t)
	c := f.markedCase(t)
	f.reportTarget(t, storeTarget(c.storeID), policy.Fraud)
	d := f.caseDetail(t, c.ID)
	for _, r := range d.Reports {
		d = f.mustMark(t, d.Case, r.ID, MarkAbusive)
	}
	if len(d.Reports) != 2 || !d.Case.Open() {
		t.Fatalf("全部被標記也不自動結案：%+v", d.Case)
	}
}

func TestMyReportsKeepTheNamesFrozenAtSubmissionAndHideTheNoteUntilDecided(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	storeID, _ := f.storeSubject(t)
	f.exec(t, "UPDATE seller.stores SET store_name = '舊店名' WHERE store_id = $1", storeID)
	product := f.listedProduct(t, storeID, "舊商品名")
	reporter, _ := f.newBuyer(t)
	submit := func(target Target) SubmitResult {
		return mustV[SubmitResult](t)(f.module.SubmitReport(ctx, SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: target, Category: policy.Fraud, Description: "請查明"}))
	}
	ofProduct, ofStore := submit(productTarget(product)), submit(storeTarget(storeID))
	f.exec(t, "UPDATE seller.stores SET store_name = '新店名' WHERE store_id = $1", storeID)
	f.exec(t, "UPDATE catalog.products SET title = '新商品名' WHERE id = $1", product)

	items := func() map[ids.ReportID]ReportItem {
		page, err := f.module.MyReports(ctx, reporter, nil, 10)
		must(t, err)
		out := map[ids.ReportID]ReportItem{}
		for _, it := range page.Items {
			out[it.Report.ID] = it
		}
		return out
	}
	got := items()
	if p, s := got[ofProduct.Report.ID], got[ofStore.Report.ID]; p.ProductName != "舊商品名" || p.StoreName != "舊店名" || s.ProductName != "" || s.StoreName != "舊店名" {
		t.Fatalf("名稱要是送出當時的：%+v %+v", p, s)
	}
	one, err := f.module.MyReport(ctx, reporter, ofProduct.Report.ID)
	must(t, err)
	if one.Item.ProductName != "舊商品名" || one.Item.StoreName != "舊店名" {
		t.Fatalf("單筆：%+v", one.Item)
	}

	c := f.caseNow(t, ofStore.Case.ID)
	if _, err := f.module.CreateCaseNote(ctx, CreateCaseNoteInput{CaseID: c.ID, AdminID: idfixture.Admin(12), Action: "/test/Note", Body: "內部註記"}); err != nil {
		t.Fatal(err)
	}
	if got := items()[ofStore.Report.ID]; got.DecisionNote != "" {
		t.Fatalf("未結案不回說明：%q", got.DecisionNote)
	}
	_, err = f.module.DecideCase(ctx, f.chosen(DecideInput{
		CaseID: c.ID, Version: c.Version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionNoViolation, Note: "給檢舉人的說明",
	}))
	must(t, err)
	if got := items()[ofStore.Report.ID]; got.DecisionNote != "給檢舉人的說明" {
		t.Fatalf("結案後回給檢舉人的說明，不回內部註記：%q", got.DecisionNote)
	}
	one, err = f.module.MyReport(ctx, reporter, ofStore.Report.ID)
	must(t, err)
	if one.Item.DecisionNote != "給檢舉人的說明" {
		t.Fatalf("單筆：%q", one.Item.DecisionNote)
	}
}

func TestChangeCaseSeverityWritesANoteAndOnlyWhileOpen(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	c := f.storeCase(t, policy.Fraud)
	f.advance(time.Hour)
	for name, tt := range map[string]struct {
		severity policy.Severity
		note     string
	}{"嚴重度沒變": {c.Severity, "原因"}, "沒有原因": {SeverityLow, " "}, "不認得的嚴重度": {"URGENT", "原因"}} {
		_, err := f.changeSeverity(t, c.Case, tt.severity, tt.note)
		if apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：%v", name, err)
		}
	}
	got, err := f.changeSeverity(t, c.Case, SeverityLow, "事實不同")
	must(t, err)
	limit, _ := SeverityLow.ResponseLimit()
	if got.Severity != SeverityLow || got.Version != c.Version+1 || !got.DueAt.Equal(f.clock().Add(limit)) || got.SeveritySetAt == nil || !got.SeveritySetAt.Equal(f.clock()) || f.caseAuditRows(t, c.ID) != 1 {
		t.Fatalf("改嚴重度：%+v", got)
	}
	_, err = f.changeSeverity(t, c.Case, SeverityCritical, "舊版本")
	wantKind(t, err, apperr.KindVersionConflict)
	notes, err := f.module.CaseNotes(ctx, CaseNoteListInput{CaseID: c.ID, PageSize: 10})
	must(t, err)
	if len(notes.Items) != 1 || notes.Items[0].Body != "事實不同" || notes.Items[0].SeverityChange == nil || notes.Items[0].SeverityChange.From != c.Severity || notes.Items[0].SeverityChange.To != SeverityLow {
		t.Fatalf("註記：%+v", notes.Items)
	}
	decided, err := f.decideNone(t, got)
	must(t, err)
	_, err = f.changeSeverity(t, decided.Case, SeverityHigh, "結案之後")
	wantKind(t, err, apperr.KindVersionConflict)
	if _, err := f.module.CreateCaseNote(ctx, CreateCaseNoteInput{CaseID: c.ID, AdminID: idfixture.Admin(12), Action: "/test/Note", Body: "結案之後的補記"}); err != nil {
		t.Fatalf("已結案的案件也可以寫註記：%v", err)
	}
	for _, sql := range []string{
		"INSERT INTO moderation.governance_notes (note_id, case_id, admin_id, body, severity_from, severity_to, created_at) VALUES (uuidv7(), $1, '00000000-0000-7000-8000-000000000001', 'x', 'LOW', 'LOW', now())",
		"INSERT INTO moderation.governance_notes (note_id, case_id, admin_id, body, severity_from, created_at) VALUES (uuidv7(), $1, '00000000-0000-7000-8000-000000000001', 'x', 'LOW', now())",
		"INSERT INTO moderation.governance_notes (note_id, case_id, admin_id, body, severity_from, severity_to, created_at) VALUES (uuidv7(), $1, '00000000-0000-7000-8000-000000000001', 'x', 'LOW', 'EXTREME', now())",
	} {
		if _, err := f.db.Conn(ctx).Exec(ctx, sql, c.ID); err == nil {
			t.Fatalf("DB accepted: %s", sql)
		}
	}
}

func TestCaseNotesAreAppendOnlyAndDoNotBumpTheCase(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	c := f.storeCase(t, policy.Fraud)
	var want []uuid.UUID
	for i := range 5 {
		f.advance(time.Minute)
		n, err := f.module.CreateCaseNote(ctx, CreateCaseNoteInput{CaseID: c.ID, AdminID: idfixture.Admin(int64(20 + i)), Action: "/test/Note", Body: "  第幾則  "})
		must(t, err)
		if n.Body != "第幾則" {
			t.Fatalf("body=%q", n.Body)
		}
		want = append(want, n.ID)
	}
	var got []uuid.UUID
	var cursor *NoteCursor
	for {
		page, err := f.module.CaseNotes(ctx, CaseNoteListInput{CaseID: c.ID, PageSize: 2, After: cursor})
		must(t, err)
		for _, n := range page.Items {
			got = append(got, n.ID)
		}
		if page.Next == nil {
			break
		}
		cursor = page.Next
	}
	sorted := func(list []uuid.UUID) []uuid.UUID {
		out := slices.Clone(list)
		slices.SortFunc(out, uuid.UUID.Compare)
		return out
	}
	if !slices.Equal(sorted(got), sorted(want)) || f.caseNow(t, c.ID).Version != c.Version || f.caseAuditRows(t, c.ID) != 5 {
		t.Fatalf("got=%v want=%v", got, want)
	}
	for _, body := range []string{" ", strings.Repeat("字", 2001)} {
		_, err := f.module.CreateCaseNote(ctx, CreateCaseNoteInput{CaseID: c.ID, AdminID: idfixture.Admin(1), Action: "/test/Note", Body: body})
		wantKind(t, err, apperr.KindInvalidInput)
	}
	_, err := f.module.CreateCaseNote(ctx, CreateCaseNoteInput{CaseID: ids.New[ids.CaseID](uuid.NewV7), AdminID: idfixture.Admin(1), Action: "/test/Note", Body: "x"})
	wantKind(t, err, apperr.KindNotFound)
	_, err = f.module.CaseNotes(ctx, CaseNoteListInput{CaseID: ids.New[ids.CaseID](uuid.NewV7)})
	wantKind(t, err, apperr.KindNotFound)
}

func TestCaseListPagesByDeadlineAndByOpeningWithoutGapsOrRepeats(t *testing.T) {
	t.Parallel()
	f := setup(t)
	var stores []ids.StoreID
	want := map[ids.CaseID]Case{}
	for i := range 7 {
		if i%3 != 0 {
			f.advance(time.Hour)
		}
		category := []policy.Category{policy.FoodSafety, policy.Fraud, policy.Counterfeit}[i%3]
		c := f.storeCase(t, category)
		stores = append(stores, c.storeID)
		want[c.ID] = c.Case
	}
	for _, order := range []CaseOrder{CaseOrderCreateTime, CaseOrderDueTime} {
		got := f.allUnifiedCases(t, CaseFilter{State: CaseOpen, Order: order}, 2)
		seen := map[ids.CaseID]bool{}
		for i, c := range got {
			if seen[c.ID] {
				t.Fatalf("%s：重複 %s", order, c.ID)
			}
			seen[c.ID] = true
			if i == 0 {
				continue
			}
			previous := got[i-1]
			if order == CaseOrderDueTime && c.DueAt.Before(previous.DueAt) {
				t.Errorf("期限排序錯：%v 在 %v 之後", c.DueAt, previous.DueAt)
			}
			if order == CaseOrderCreateTime && c.OpenedAt.After(previous.OpenedAt) {
				t.Errorf("開案排序錯：%v 在 %v 之後", c.OpenedAt, previous.OpenedAt)
			}
		}
		if len(seen) != len(want) {
			t.Fatalf("%s：%d 個案件，預期 %d", order, len(seen), len(want))
		}
	}
	one := f.allUnifiedCases(t, CaseFilter{StoreID: stores[2]}, 2)
	if len(one) != 1 || one[0].SubjectStoreID != stores[2] {
		t.Fatalf("store_id 篩選：%+v", one)
	}
	if got := f.allUnifiedCases(t, CaseFilter{TargetKinds: []TargetKind{TargetBuyer}}, 2); len(got) != 0 {
		t.Fatalf("target_kinds 篩選：%+v", got)
	}
}

func TestReadingAReportAttachmentLeavesARecordAndClearedOnesAreNotFound(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	storeID, _ := f.storeSubject(t)
	reporter, account := f.newBuyer(t)
	r := mustV[SubmitResult](t)(f.module.SubmitReport(ctx, SubmitInput{
		RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: storeTarget(storeID), Category: policy.Fraud, Description: "附圖",
		EvidenceTokens: f.secureFiles(t, sellerfixture.Uploader{AccountID: account}, "a0"),
	}))
	read, err := f.module.ReadEvidence(ctx, ReadEvidenceInput{AdminID: idfixture.Admin(9), Kind: EvidenceReport, RefID: r.Report.ID.UUID(), SubmissionSeq: 0, Position: 0})
	must(t, err)
	if read.ContentType != "application/pdf" {
		t.Fatalf("read=%s", read.ContentType)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.evidence_accesses WHERE report_id = $1 AND submission_seq = 0 AND position = 0 AND admin_id = '00000000-0000-7000-8000-000000000009'", r.Report.ID); n != 1 {
		t.Fatalf("讀取紀錄=%d", n)
	}
	for name, in := range map[string]ReadEvidenceInput{
		"沒有這次送出": {AdminID: idfixture.Admin(9), Kind: EvidenceReport, RefID: r.Report.ID.UUID(), SubmissionSeq: 1, Position: 0},
		"沒有這個位置": {AdminID: idfixture.Admin(9), Kind: EvidenceReport, RefID: r.Report.ID.UUID(), SubmissionSeq: 0, Position: 1},
		"沒有這筆檢舉": {AdminID: idfixture.Admin(9), Kind: EvidenceReport, RefID: uuid.NewV7(), SubmissionSeq: 0, Position: 0},
	} {
		if _, err := f.module.ReadEvidence(ctx, in); apperr.KindOf(err) != apperr.KindNotFound {
			t.Errorf("%s：%v", name, err)
		}
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.evidence_accesses"); n != 1 {
		t.Fatalf("找不到的附件不留紀錄：%d", n)
	}
	f.exec(t, "ALTER TABLE moderation.evidence_accesses ADD CONSTRAINT test_no_writes CHECK (false) NOT VALID")
	read, err = f.module.ReadEvidence(ctx, ReadEvidenceInput{AdminID: idfixture.Admin(9), Kind: EvidenceReport, RefID: r.Report.ID.UUID()})
	if err == nil || read.Body != nil {
		t.Fatalf("紀錄寫不進去就不能讀：%v", err)
	}
}

func TestConcurrentCaseCommandsNeverDeadlockOrLoseAVersion(t *testing.T) {
	t.Parallel()
	f := setup(t)
	type command struct {
		name string
		run  func(c markedCase) error
	}
	commands := []command{
		{"詢問", func(c markedCase) error {
			_, err := f.inquire(t, c.ID, InquiryKindRecords, "請提供紀錄")
			return err
		}},
		{"標記", func(c markedCase) error {
			_, err := f.markReport(t, f.caseNow(t, c.ID), c.report, MarkInsufficient)
			return err
		}},
		{"改嚴重度", func(c markedCase) error {
			_, err := f.changeSeverity(t, f.caseNow(t, c.ID), SeverityLow, "事實不同")
			return err
		}},
		{"補充", func(c markedCase) error {
			_, err := f.supplementAs(t, c.reporter, c.storeID, "並行的補充")
			return err
		}},
		{"決定", func(c markedCase) error {
			_, err := f.decideNone(t, f.caseNow(t, c.ID))
			return err
		}},
	}
	for i, a := range commands {
		for _, b := range commands[i:] {
			for range 3 {
				c := f.markedCase(t)
				ea, eb := race(func() error { return a.run(c) }, func() error { return b.run(c) })
				for _, err := range []error{ea, eb} {
					if isDeadlock(err) {
						t.Fatalf("%s／%s：死鎖 %v", a.name, b.name, err)
					}
					expected := []apperr.Kind{apperr.KindVersionConflict, apperr.KindFailedPrecondition, apperr.KindInvalidInput}
					if err != nil && !slices.Contains(expected, apperr.KindOf(err)) {
						t.Errorf("%s／%s：%v", a.name, b.name, err)
					}
				}
				got := f.caseNow(t, c.ID)
				if !got.Open() && (got.PausedAt != nil || got.AwaitingSeller) {
					t.Errorf("%s／%s：結案的案件還在等賣家：%+v", a.name, b.name, got)
				}
			}
		}
	}
}
