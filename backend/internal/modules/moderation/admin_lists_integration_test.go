//go:build integration

package moderation

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (f *fixture) caseIDs(t *testing.T, filter CaseFilter, size int32) []ids.CaseID {
	t.Helper()
	var ids []ids.CaseID
	for _, c := range f.allUnifiedCases(t, filter, size) {
		ids = append(ids, c.ID)
	}
	return ids
}

func sameIDSet[I interface {
	comparable
	Compare(I) int
}](got, want []I) bool {
	compare := func(a, b I) int { return a.Compare(b) }
	got, want = slices.Clone(got), slices.Clone(want)
	slices.SortFunc(got, compare)
	slices.SortFunc(want, compare)
	return slices.Equal(got, want)
}

func TestCasesFilterByEveryReportsCategoryAndBySeverity(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	first, _ := f.newBuyer(t)
	second, _ := f.newBuyer(t)
	f.submit(t, first, commentTarget(w.comment), policy.Spam)
	f.advance(time.Minute)
	f.submit(t, second, commentTarget(w.comment), policy.Harassment)
	f.submit(t, first, commentTarget(w.comment), policy.Spam)
	f.submit(t, first, Target{Kind: TargetPost, ContentID: w.post.ID}, policy.Spam)

	all := f.allUnifiedCases(t, CaseFilter{}, 10)
	if len(all) != 2 {
		t.Fatalf("案件 = %+v", all)
	}
	comment, post := all[0], all[1]
	if comment.Target.Kind != TargetComment {
		comment, post = post, comment
	}
	if !slices.Equal(comment.Categories, []policy.Category{policy.Harassment, policy.Spam}) || comment.ReportCount != 2 || comment.SupplementCount != 1 {
		t.Fatalf("留言案件 = %+v", comment)
	}
	for _, tc := range []struct {
		name   string
		filter CaseFilter
		want   []ids.CaseID
	}{
		{"第二筆檢舉的類別", CaseFilter{Categories: []policy.Category{policy.Harassment}}, []ids.CaseID{comment.ID}},
		{"共同的類別", CaseFilter{Categories: []policy.Category{policy.Spam}}, []ids.CaseID{comment.ID, post.ID}},
		{"多個類別是或", CaseFilter{Categories: []policy.Category{policy.Harassment, policy.Spam}}, []ids.CaseID{comment.ID, post.ID}},
		{"類別與嚴重度是且", CaseFilter{Categories: []policy.Category{policy.Spam}, Severities: []policy.Severity{policy.SeverityLow}}, []ids.CaseID{post.ID}},
		{"多個嚴重度", CaseFilter{Severities: []policy.Severity{policy.SeverityLow, policy.SeverityHigh}}, []ids.CaseID{comment.ID, post.ID}},
		{"沒有符合的", CaseFilter{Categories: []policy.Category{policy.Fraud}}, nil},
	} {
		for _, order := range []CaseOrder{CaseOrderCreateTime, CaseOrderDueTime} {
			tc.filter.Order = order
			tc.filter.State = CaseOpen
			if got := f.caseIDs(t, tc.filter, 1); !sameIDSet(got, tc.want) {
				t.Errorf("%s（%s）= %v，期望 %v", tc.name, order, got, tc.want)
			}
		}
	}
}

func TestCasePagingKeepsSameTimeRowsWhileNewCasesArrive(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	reporter, _ := f.newBuyer(t)
	report := func(body string) ids.CaseID {
		c := f.comment(t, w.post.ID, w.author, body)
		return f.submit(t, reporter, commentTarget(c), policy.Spam).Report.CaseID
	}
	want := []ids.CaseID{report("一"), report("二"), report("三"), report("四")}
	for _, order := range []CaseOrder{CaseOrderCreateTime, CaseOrderDueTime} {
		page, err := f.module.Cases(context.Background(), CaseFilter{State: CaseOpen, Order: order}, nil, int32(len(want)))
		must(t, err)
		if len(page.Cases) != len(want) || page.Next != nil {
			t.Fatalf("%s 恰好一頁 = %+v", order, page)
		}
		if got := f.caseIDs(t, CaseFilter{State: CaseOpen, Order: order}, 1); !sameIDSet(got, want) {
			t.Fatalf("%s 同時間換頁 = %v，期望 %v", order, got, want)
		}
	}
	first, err := f.module.Cases(context.Background(), CaseFilter{}, nil, 2)
	must(t, err)
	f.advance(time.Hour)
	report("五")
	rest, err := f.module.Cases(context.Background(), CaseFilter{}, first.Next, 10)
	must(t, err)
	got := []ids.CaseID{first.Cases[0].ID, first.Cases[1].ID}
	for _, c := range rest.Cases {
		got = append(got, c.ID)
	}
	if !sameIDSet(got, want) || rest.Next != nil {
		t.Fatalf("換頁途中有新案件 = %v，期望 %v", got, want)
	}
}

func TestReportEntriesFilterAndPageByReport(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	ctx := context.Background()
	empty, err := f.module.ReportEntries(ctx, ReportEntryFilter{}, nil, 10)
	must(t, err)
	if len(empty.Items) != 0 || empty.Next != nil {
		t.Fatalf("沒有檢舉 = %+v", empty)
	}
	first, _ := f.newBuyer(t)
	second, _ := f.newBuyer(t)
	a := f.submit(t, first, commentTarget(w.comment), policy.Spam).Report
	b := f.submit(t, second, commentTarget(w.comment), policy.Spam).Report
	f.submit(t, second, commentTarget(w.comment), policy.Harassment)
	f.advance(time.Minute)
	c := f.submit(t, first, Target{Kind: TargetPost, ContentID: w.post.ID}, policy.Spam).Report
	f.mustMark(t, f.caseDetail(t, a.CaseID).Case, a.ID, MarkInsufficient)

	list := func(filter ReportEntryFilter, size int32) []ids.ReportID {
		var ids []ids.ReportID
		var after *ReportCursor
		for {
			page, err := f.module.ReportEntries(ctx, filter, after, size)
			must(t, err)
			for _, r := range page.Items {
				ids = append(ids, r.ID)
			}
			if page.Next == nil {
				return ids
			}
			after = page.Next
		}
	}
	if got := list(ReportEntryFilter{}, 1); len(got) != 3 || got[0] != c.ID || !sameIDSet(got, []ids.ReportID{a.ID, b.ID, c.ID}) {
		t.Fatalf("送出時間新到舊 = %v", got)
	}
	exact, err := f.module.ReportEntries(ctx, ReportEntryFilter{}, nil, 3)
	must(t, err)
	if len(exact.Items) != 3 || exact.Next != nil {
		t.Fatalf("恰好一頁 = %+v", exact)
	}
	for _, tc := range []struct {
		name   string
		filter ReportEntryFilter
		want   []ids.ReportID
	}{
		{"補充的類別", ReportEntryFilter{Categories: []policy.Category{policy.Harassment}}, []ids.ReportID{b.ID}},
		{"標記", ReportEntryFilter{Marks: []ReportMark{MarkInsufficient}}, []ids.ReportID{a.ID}},
		{"對象種類", ReportEntryFilter{TargetKinds: []TargetKind{TargetPost}}, []ids.ReportID{c.ID}},
		{"案件狀態", ReportEntryFilter{State: CaseClosed}, nil},
		{"合併條件", ReportEntryFilter{State: CaseOpen, TargetKinds: []TargetKind{TargetComment}, Categories: []policy.Category{policy.Spam}}, []ids.ReportID{a.ID, b.ID}},
	} {
		if got := list(tc.filter, 10); !sameIDSet(got, tc.want) {
			t.Errorf("%s = %v，期望 %v", tc.name, got, tc.want)
		}
	}
	page, err := f.module.ReportEntries(ctx, ReportEntryFilter{}, nil, 1)
	must(t, err)
	f.advance(time.Minute)
	f.submit(t, second, Target{Kind: TargetPost, ContentID: w.post.ID}, policy.Spam)
	rest, err := f.module.ReportEntries(ctx, ReportEntryFilter{}, page.Next, 10)
	must(t, err)
	if len(rest.Items) != 2 || rest.Next != nil {
		t.Fatalf("換頁途中有新檢舉 = %+v", rest)
	}
}

func TestEnforcedBuyersListOnlyActiveRestrictionsAndSuspensions(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	timed, _ := f.newBuyer(t)
	open, _ := f.newBuyer(t)
	warned, _ := f.newBuyer(t)
	revoked, _ := f.newBuyer(t)
	end := f.clock().Add(time.Hour)
	f.buyerMeasure(t, timed, BuyerRestriction, BuyerMeasurePeriod{EndsAt: &end})
	f.buyerMeasure(t, open, BuyerRestriction, BuyerMeasurePeriod{UntilLifted: true})
	f.buyerMeasure(t, open, AccountSuspension, BuyerMeasurePeriod{UntilLifted: true})
	f.buyerMeasure(t, warned, BuyerWarning, BuyerMeasurePeriod{})
	f.revokeBuyerMeasure(t, f.buyerMeasure(t, revoked, BuyerRestriction, BuyerMeasurePeriod{UntilLifted: true}))

	list := func(filter EnforcedBuyerFilter) ([]EnforcedBuyer, int64) {
		var out []EnforcedBuyer
		var after *EnforcedBuyerCursor
		for {
			page, err := f.module.EnforcedBuyers(ctx, filter, after, 1)
			must(t, err)
			out = append(out, page.Items...)
			if page.Next == nil {
				return out, page.Total
			}
			after = page.Next
		}
	}
	got, total := list(EnforcedBuyerFilter{})
	if total != 2 || len(got) != 2 || got[0].BuyerID != open || len(got[0].Measures) != 2 || got[1].BuyerID != timed {
		t.Fatalf("受限與停權中 = %d %+v", total, got)
	}
	if got, total = list(EnforcedBuyerFilter{Kinds: []BuyerMeasureKind{AccountSuspension}}); total != 1 || len(got) != 1 || got[0].BuyerID != open || len(got[0].Measures) != 2 {
		t.Fatalf("只列停權中 = %d %+v", total, got)
	}
	f.advance(time.Hour - time.Microsecond)
	if _, total = list(EnforcedBuyerFilter{}); total != 2 {
		t.Fatalf("到期前一刻 = %d", total)
	}
	f.advance(time.Microsecond)
	if got, total = list(EnforcedBuyerFilter{}); total != 1 || len(got) != 1 || got[0].BuyerID != open {
		t.Fatalf("到期當下不列 = %d %+v", total, got)
	}
}

func TestAdminReadsBuyerMeasuresAndTheirNotes(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	buyerID, _ := f.newBuyer(t)
	end := f.clock().Add(time.Hour)
	restriction := f.buyerMeasure(t, buyerID, BuyerRestriction, BuyerMeasurePeriod{EndsAt: &end})
	warning := f.buyerMeasure(t, buyerID, BuyerWarning, BuyerMeasurePeriod{})
	other, _ := f.newBuyer(t)
	f.buyerMeasure(t, other, BuyerWarning, BuyerMeasurePeriod{})

	list := func(state *MeasureState) []ids.MeasureID {
		page, err := f.module.AdminMeasures(ctx, AdminMeasureListInput{BuyerID: buyerID, State: state, PageSize: 10})
		must(t, err)
		var out []ids.MeasureID
		for _, m := range page.Items {
			if m.BuyerID != buyerID || !m.StoreID.IsZero() || len(m.Findings) != 1 {
				t.Fatalf("措施 = %+v", m)
			}
			out = append(out, m.ID)
		}
		return out
	}
	if got := list(nil); !sameIDSet(got, []ids.MeasureID{restriction.ID, warning.ID}) {
		t.Fatalf("這位買家的措施 = %v", got)
	}
	if got := list(new(StateActive)); !sameIDSet(got, []ids.MeasureID{restriction.ID}) {
		t.Fatalf("生效中 = %v", got)
	}
	f.advance(time.Hour)
	if got := list(new(StateActive)); len(got) != 0 {
		t.Fatalf("到期後生效中 = %v", got)
	}
	if got := list(new(StateEnded)); !sameIDSet(got, []ids.MeasureID{restriction.ID}) {
		t.Fatalf("已結束 = %v", got)
	}
	_, err := f.module.CreateMeasureNote(ctx, CreateMeasureNoteInput{MeasureID: warning.ID, AdminID: idfixture.Admin(3), Action: "/test/CreateMeasureNote", Body: "買家措施的註記"})
	must(t, err)
	notes, err := f.module.MeasureNotes(ctx, MeasureNoteListInput{MeasureID: warning.ID})
	must(t, err)
	if len(notes.Items) != 1 || notes.Items[0].Body != "買家措施的註記" {
		t.Fatalf("註記 = %+v", notes.Items)
	}
}

func TestCreatableMeasureKindsFollowTheCaseSubject(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	w := f.world(t)
	reporter, _ := f.newBuyer(t)
	buyerCase := f.caseDetail(t, f.submit(t, reporter, commentTarget(w.comment), policy.Spam).Report.CaseID).Case
	storeCase := f.caseDetail(t, f.submit(t, reporter, Target{Kind: TargetPost, ContentID: w.post.ID}, policy.Spam).Report.CaseID).Case

	got, err := f.module.CreatableMeasureKinds(ctx, buyerCase)
	must(t, err)
	if !slices.Equal(got, []MeasureKind{MeasureWarning, MeasureBuyerRestriction, MeasureAccountSuspension}) {
		t.Fatalf("買家案件 = %v", got)
	}
	got, err = f.module.CreatableMeasureKinds(ctx, storeCase)
	must(t, err)
	if !slices.Equal(got, []MeasureKind{MeasureWarning, MeasureSuspension, MeasureContentTakedown, MeasureTermination}) {
		t.Fatalf("店家案件 = %v", got)
	}
	if _, err := f.module.DecideCase(ctx, f.chosen(DecideInput{CaseID: buyerCase.ID, Version: buyerCase.Version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: DecisionNoViolation})); err != nil {
		t.Fatal(err)
	}
	got, err = f.module.CreatableMeasureKinds(ctx, f.caseDetail(t, buyerCase.ID).Case)
	must(t, err)
	if len(got) != 0 {
		t.Fatalf("已結案 = %v", got)
	}
}

func TestTheCaseSubjectAccountIsGivenOnlyWhileTheAccountLives(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	w := f.world(t)
	reporter, _ := f.newBuyer(t)
	buyerCase := f.caseDetail(t, f.submit(t, reporter, commentTarget(w.comment), policy.Spam).Report.CaseID).Case
	storeCase := f.caseDetail(t, f.submit(t, reporter, Target{Kind: TargetPost, ContentID: w.post.ID}, policy.Spam).Report.CaseID).Case
	if !storeCase.SubjectBuyerID.IsZero() {
		t.Fatalf("店家案件沒有買家對象 = %+v", storeCase)
	}
	got, err := f.module.LiveBuyerAccountID(ctx, buyerCase.SubjectBuyerID)
	must(t, err)
	if got != w.authorAccount {
		t.Fatalf("帳號 = %s，期望 %s", got, w.authorAccount)
	}
	f.deleteComment(t, w.author, w.comment.ID)
	must(t, sellerfixture.RequestDeletion(ctx, f.db, f.identity, f.buyer, f.seller, w.authorAccount, false))
	got, err = f.module.LiveBuyerAccountID(ctx, buyerCase.SubjectBuyerID)
	must(t, err)
	if !got.IsZero() {
		t.Fatalf("已刪除的帳號 = %s", got)
	}
}

func TestEnforcedBuyersAreOrderedByTheLatestRestrictionStartNotByID(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	smallerID, _ := f.newBuyer(t)
	largerID, _ := f.newBuyer(t)
	forever := BuyerMeasurePeriod{UntilLifted: true}
	f.buyerMeasure(t, largerID, BuyerRestriction, forever)
	f.advance(time.Hour)
	f.buyerMeasure(t, smallerID, BuyerRestriction, forever)
	list := func(filter EnforcedBuyerFilter) []ids.BuyerID {
		var out []ids.BuyerID
		var after *EnforcedBuyerCursor
		for {
			page, err := f.module.EnforcedBuyers(ctx, filter, after, 1)
			must(t, err)
			for _, b := range page.Items {
				out = append(out, b.BuyerID)
			}
			if page.Next == nil {
				return out
			}
			after = page.Next
		}
	}
	if got := list(EnforcedBuyerFilter{}); !slices.Equal(got, []ids.BuyerID{smallerID, largerID}) {
		t.Fatalf("最近被限制的在前：%v", got)
	}
	f.advance(time.Hour)
	f.buyerMeasure(t, largerID, AccountSuspension, forever)
	if got := list(EnforcedBuyerFilter{}); !slices.Equal(got, []ids.BuyerID{largerID, smallerID}) {
		t.Fatalf("新增措施把買家移到最前面：%v", got)
	}
	if got := list(EnforcedBuyerFilter{Kinds: []BuyerMeasureKind{BuyerRestriction}}); !slices.Equal(got, []ids.BuyerID{largerID, smallerID}) {
		t.Fatalf("排序看全部生效中的措施，kinds 只決定列誰：%v", got)
	}
}
