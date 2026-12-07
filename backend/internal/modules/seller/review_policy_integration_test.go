//go:build integration

package seller_test

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
)

var reviewKinds = []struct{ kind, fn string }{
	{"REPORT_TRIAGE", "review_report_triage"},
	{"CASE_DECISION", "review_case_decision"},
	{"CASE_INQUIRY_OVERDUE", "review_case_inquiry_overdue"},
	{"AUTHORITY_ORDER", "review_authority_order"},
	{"AUTHORITY_TARGET_NOTICE", "review_authority_target_notice"},
	{"MEASURE_APPEAL", "review_measure_appeal"},
	{"MEASURE_LIFT_REQUEST", "review_measure_lift_request"},
	{"MEASURE_REVIEW", "review_measure_review"},
	{"KYC_APPLICATION", "review_kyc_application"},
	{"SHARED_BANK_ACCOUNT", "review_shared_bank_account"},
	{"CONTENT_MATCH", "review_content_match"},
}

type reviewRow struct {
	Kind, ItemID                               string
	ReportID, CaseID, InquiryID, OrderID       *uuid.UUID
	Position                                   *int16
	AccountID                                  *int64
	MeasureID, RequestID, KYCID, MatchReviewID *uuid.UUID
	StoreID                                    *int64
	StoreName                                  *string
	Start, Due                                 *time.Time
}

func (f *fixture) reviewOf(t *testing.T, fn string, at time.Time) []reviewRow {
	t.Helper()
	ctx := context.Background()
	rows, err := f.db.Conn(ctx).Query(ctx, `SELECT kind, item_id, report_id, case_id, inquiry_id, authority_order_id, target_position, account_id,
		measure_id, request_id, kyc_application_id, match_review_id, store_id, store_name, start_at, due_at
		FROM seller.`+fn+`($1::timestamptz) ORDER BY item_id COLLATE "C"`, at)
	must(t, err)
	defer rows.Close()
	var out []reviewRow
	for rows.Next() {
		var r reviewRow
		must(t, rows.Scan(&r.Kind, &r.ItemID, &r.ReportID, &r.CaseID, &r.InquiryID, &r.OrderID, &r.Position, &r.AccountID,
			&r.MeasureID, &r.RequestID, &r.KYCID, &r.MatchReviewID, &r.StoreID, &r.StoreName, &r.Start, &r.Due))
		out = append(out, r)
	}
	must(t, rows.Err())
	return out
}

type span struct {
	start, due time.Time
	store      int64
}

func (f *fixture) reviewSet(t *testing.T, fn string, at time.Time) map[string]reviewRow {
	t.Helper()
	out := map[string]reviewRow{}
	for _, r := range f.reviewOf(t, fn, at) {
		if _, dup := out[r.ItemID]; dup {
			t.Fatalf("%s：item_id %s 重複", fn, r.ItemID)
		}
		out[r.ItemID] = r
	}
	return out
}

func (f *fixture) storeNameOf(t *testing.T, storeID int64) string {
	t.Helper()
	var name *string
	ctx := context.Background()
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT store_name FROM seller.stores WHERE store_id = $1", storeID).Scan(&name))
	if name == nil {
		return ""
	}
	return *name
}

func (f *fixture) wantReview(t *testing.T, kind, fn string, at time.Time, want map[string]span) {
	t.Helper()
	got := f.reviewSet(t, fn, at)
	for id, w := range want {
		r, ok := got[id]
		if !ok {
			t.Errorf("%s：%s 應該在 %v 的結果裡", fn, id, at)
			continue
		}
		if r.Kind != kind {
			t.Errorf("%s：%s 的種類 %q，預期 %q", fn, id, r.Kind, kind)
		}
		if r.Start == nil || !r.Start.Equal(w.start) {
			t.Errorf("%s：%s 的開始 %v，預期 %v", fn, id, fmtTime(r.Start), w.start)
		}
		if r.Due == nil || !r.Due.Equal(w.due) {
			t.Errorf("%s：%s 的期限 %v，預期 %v", fn, id, fmtTime(r.Due), w.due)
		}
		switch {
		case w.store == 0 && (r.StoreID != nil || r.StoreName != nil):
			t.Errorf("%s：%s 沒有單一店家，卻有 store_id=%v store_name=%v", fn, id, r.StoreID, r.StoreName)
		case w.store != 0 && (r.StoreID == nil || *r.StoreID != w.store):
			t.Errorf("%s：%s 的店家 %v，預期 %d", fn, id, r.StoreID, w.store)
		case w.store != 0 && (r.StoreName == nil || *r.StoreName != f.storeNameOf(t, w.store)):
			t.Errorf("%s：%s 的店名 %v，預期 %q", fn, id, r.StoreName, f.storeNameOf(t, w.store))
		}
	}
	for id := range got {
		if _, ok := want[id]; !ok {
			t.Errorf("%s：%s 不該在 %v 的結果裡（差一點不是的反例進來了）", fn, id, at)
		}
	}
}

func fmtTime(t *time.Time) string {
	if t == nil {
		return "NULL"
	}
	return t.Format(time.RFC3339Nano)
}

func (f *fixture) submitKYCFor(t *testing.T, accountID int64) KYCApplication {
	t.Helper()
	d := f.savedDraft(t, kycDraft(accountID))
	a, err := f.module.SubmitKYC(context.Background(), SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: d.Version})
	must(t, err)
	return a
}

func (f *fixture) tick(d time.Duration) time.Time {
	f.now = f.now.Add(d)
	return f.now
}

type reviewWorld struct {
	f    *fixture
	at   time.Time
	want map[string]map[string]span

	openInquiry     uuid.UUID
	openInquiryDue  time.Time
	openInquiryCase uuid.UUID
	withheld        struct {
		order    uuid.UUID
		position int
		recheck  time.Time
		store    int64
	}
	risks            []riskMember
	reviewSoon       riskMember
	reviewLater      riskMember
	appealID, liftID uuid.UUID
	appealMeasure    uuid.UUID
	liftMeasure      uuid.UUID
	mootMeasure      uuid.UUID
}

type riskMember struct {
	id       uuid.UUID
	store    int64
	reviewBy time.Time
}

func newReviewWorld(t *testing.T, f *fixture) *reviewWorld {
	t.Helper()
	ctx := context.Background()
	w := &reviewWorld{f: f, want: map[string]map[string]span{}}
	for _, k := range reviewKinds {
		w.want[k.kind] = map[string]span{}
	}
	add := func(kind, id string, store int64, start, due time.Time) {
		w.want[kind][id] = span{start: start, due: due, store: store}
	}
	const (
		hour = time.Hour
		day  = 24 * time.Hour
	)

	_, sR := f.open(t)
	ra := f.reportBy(t, sR.StoreID, policy.Fraud)
	add("REPORT_TRIAGE", ra.ID.String(), sR.StoreID, f.now, f.now.Add(72*hour))
	f.tick(hour)
	rb := f.reportBy(t, sR.StoreID, policy.FoodSafety)
	add("REPORT_TRIAGE", rb.ID.String(), sR.StoreID, f.now, f.now.Add(4*hour))
	f.tick(hour)
	f.mustResolve(t, f.reportBy(t, sR.StoreID, policy.Fraud).ID, OutcomeNoViolation)

	_, sK := f.open(t)
	severityDue := map[Severity]time.Duration{
		SeverityCritical: 24 * hour, SeverityHigh: 72 * hour, SeverityMedium: 7 * day, SeverityLow: 14 * day,
	}
	severityCategory := map[Severity]policy.Category{
		SeverityCritical: policy.Fraud, SeverityHigh: policy.Privacy, SeverityMedium: policy.MisleadingInfo, SeverityLow: policy.Counterfeit,
	}
	for _, sev := range SeverityValues() {
		due, ok := severityDue[sev]
		if !ok {
			t.Fatalf("嚴重度 %s 沒有預期的決定期限：審閱政策（seller.review_case_decision 的 CASE）與這張表要一起補", sev)
		}
		category, ok := severityCategory[sev]
		if !ok {
			category = policy.Fraud
		}
		f.tick(hour)
		opened, _ := f.newCase(t, sK.StoreID, category, sev, 1)
		add("CASE_DECISION", opened.ID.String(), sK.StoreID, f.now, f.now.Add(due))
	}
	closed, _ := f.newCase(t, sK.StoreID, policy.ProhibitedGoods, SeverityHigh, 1)
	_, err := f.decide(t, closed.ID, DecisionNoAction, "")
	must(t, err)

	_, sQ := f.open(t)
	f.tick(hour)
	open, _ := f.newCase(t, sQ.StoreID, policy.ProhibitedGoods, SeverityHigh, 1)
	openInquiry := f.mustInquire(t, open.ID)
	w.openInquiry, w.openInquiryCase, w.openInquiryDue = openInquiry.Inquiry.ID, open.ID, openInquiry.Inquiry.DueAt
	f.tick(hour)
	replied, _ := f.newCase(t, sQ.StoreID, policy.UnlicensedSale, SeverityHigh, 1)
	repliedInquiry := f.mustInquire(t, replied.ID)
	f.tick(2 * hour)
	received := f.now.Add(-time.Hour)
	_, err = f.reply(t, repliedInquiry.Inquiry.ID, received)
	must(t, err)
	add("CASE_DECISION", replied.ID.String(), sQ.StoreID, received, received.Add(72*hour))
	f.tick(hour)
	withdrawn, _ := f.newCase(t, sQ.StoreID, policy.FakeCertification, SeverityMedium, 1)
	withdrawnInquiry := f.mustInquire(t, withdrawn.ID)
	f.tick(90 * time.Minute)
	_, err = f.module.WithdrawCaseInquiry(ctx, WithdrawCaseInquiryInput{InquiryID: withdrawnInquiry.Inquiry.ID, AdminID: 9})
	must(t, err)
	add("CASE_DECISION", withdrawn.ID.String(), sQ.StoreID, f.now, f.now.Add(7*day))

	accountA, sA := f.open(t)
	accountB, _ := f.open(t)
	accountC, _ := f.open(t)
	f.tick(hour)
	open1 := f.createOrder(t, f.orderIn(AuthorityDataRequest, AuthorityTargetInput{AccountID: accountA}))
	add("AUTHORITY_ORDER", open1.ID.String(), 0, f.now, f.now.Add(72*hour))
	f.tick(hour)
	revoked := f.createOrder(t, f.orderIn(AuthorityDataRequest, AuthorityTargetInput{AccountID: accountB}))
	_, err = f.module.RevokeAuthorityOrder(ctx, RevokeAuthorityOrderInput{ID: revoked.ID, AdminID: 9, ExpectedVersion: revoked.Version, Reason: "登記錯誤"})
	must(t, err)
	f.tick(hour)
	done := f.createOrder(t, f.orderIn(AuthorityDataRequest, AuthorityTargetInput{AccountID: accountA, StoreID: &sA.StoreID}, AuthorityTargetInput{AccountID: accountC}, AuthorityTargetInput{AccountID: accountB}))
	recheck, later := day2026(10, 5), day2026(10, 8)
	notified := f.now
	_, err = f.completeOrder(done, nil, []TargetNoticeInput{
		{Position: 0, Notice: AuthorityNoticeInput{Kind: AuthorityNoticeWithheld, RecheckOn: &recheck, Note: "偵查不公開"}},
		{Position: 1, Notice: AuthorityNoticeInput{Kind: AuthorityNoticeWithheld, RecheckOn: &later}},
		{Position: 2, Notice: AuthorityNoticeInput{Kind: AuthorityNoticeNotified, NotifiedAt: &notified, Note: "電話告知"}},
	})
	must(t, err)
	w.withheld.order, w.withheld.position, w.withheld.recheck, w.withheld.store = done.ID, 0, recheck, sA.StoreID

	f.tick(hour)
	appealAccount, sAppeal, appealMeasure := f.appealable(t)
	appealed := f.appeal(t, appealAccount, appealMeasure, "不成立")
	w.appealMeasure, w.appealID = appealMeasure.ID, appealed.Pending().ID
	add("MEASURE_APPEAL", w.appealID.String(), sAppeal.StoreID, f.now, f.now.Add(7*day))
	f.tick(hour)
	liftAccount, sLift, liftMeasure := f.remediable(t)
	w.risks = append(w.risks, riskOf(liftMeasure))
	lifted, err := f.module.RequestRemediation(ctx, f.remediationInput(t, liftAccount, liftMeasure.ID, "已改善"))
	must(t, err)
	w.liftMeasure, w.liftID = liftMeasure.ID, lifted.Pending().ID
	add("MEASURE_LIFT_REQUEST", w.liftID.String(), sLift.StoreID, f.now, f.now.Add(7*day))
	f.tick(hour)
	mootAccount, sMoot := f.open(t)
	mootEnds := f.now.Add(2 * hour)
	mootMeasure := f.riskMeasure(t, sMoot.StoreID, &mootEnds)
	_, err = f.module.RequestRemediation(ctx, f.remediationInput(t, mootAccount, mootMeasure.ID, "已改善"))
	must(t, err)
	w.mootMeasure = mootMeasure.ID

	reviewRisk := func(in time.Duration) riskMember {
		_, s := f.open(t)
		review := f.now.Add(in)
		r, err := f.module.CreateMeasure(ctx, CreateMeasureInput{
			AdminID: 7, StoreID: s.StoreID, Kind: MeasureSuspension, StatementToSeller: "疑似詐欺", Note: "內部紀錄", ReviewBy: &review, Risk: &RiskBasis{Ground: RiskFraud},
		})
		must(t, err)
		m := riskOf(r.Measure)
		w.risks = append(w.risks, m)
		return m
	}
	f.tick(hour)
	w.reviewSoon, w.reviewLater = reviewRisk(20*hour), reviewRisk(60*hour)
	add("MEASURE_REVIEW", w.reviewSoon.id.String(), w.reviewSoon.store, w.reviewSoon.reviewBy.Add(-24*hour), w.reviewSoon.reviewBy)

	f.tick(hour)
	accountK1, sK1 := f.open(t)
	k1 := f.submitKYCFor(t, accountK1)
	add("KYC_APPLICATION", k1.ID.String(), sK1.StoreID, f.now, f.now.Add(7*day))
	accountK2, _ := f.open(t)
	k2 := f.submitKYCFor(t, accountK2)
	f.reject(t, k2, anIssue()...)
	accountK3, _ := f.open(t)
	f.savedDraft(t, kycDraft(accountK3))

	f.tick(hour)
	_, sBankS := f.approvedWithFingerprints(t, fpShared)
	f.approvedWithFingerprints(t, fpShared)
	f.tick(hour)
	bankMeasure := f.terminate(t, sBankS.StoreID, GroundFraud)
	f.tick(hour)
	accountBankO, sBankO := f.approvedWithFingerprints(t, fpShared)
	f.approvedWithFingerprints(t, fpOther)
	bankStart := f.firstFingerprintAt(t, sBankO.StoreID)
	add("SHARED_BANK_ACCOUNT", bankMeasure.ID.String()+"/"+strconv.FormatInt(accountBankO, 10), sBankO.StoreID, bankStart, bankStart.Add(168*hour))

	f.tick(hour)
	matchReviewID := uuid.NewV7()
	matchReviewDue := f.now.Add(24 * hour)
	_, err = f.db.Conn(ctx).Exec(ctx, `INSERT INTO seller.match_reviews (
    id, match_event_id, store_id, account_id, source_measure_id, content_kind, content_id, status, opened_at, due_at, created_at, updated_at
) VALUES ($1, $2, $3, $4, $5, 'PRODUCT', $6, 'OPEN', $7, $8, $7, $7)`,
		matchReviewID, uuid.NewV7(), sBankO.StoreID, accountBankO, bankMeasure.ID, uuid.NewV7(), f.now, matchReviewDue)
	must(t, err)
	add("CONTENT_MATCH", matchReviewID.String(), sBankO.StoreID, f.now, matchReviewDue)
	w.at = f.now
	return w
}

func riskOf(m Measure) riskMember {
	if m.ReviewBy == nil {
		panic("RISK 措施沒有 review_by")
	}
	return riskMember{id: m.ID, store: m.StoreID, reviewBy: *m.ReviewBy}
}

func day2026(m time.Month, d int) time.Time { return time.Date(2026, m, d, 0, 0, 0, 0, time.UTC) }

// 每一種函式一張表：成員集合、開始、期限與店家，反例（差一點不是）不在結果裡。時長的字面值寫在 newReviewWorld，不從 SQL 或 Go 常數讀：
// mutation——任一分支的時長（食安 4 小時、其他 72 小時、四個嚴重度、詢問逾期 24 小時、7 天）改掉，這裡就失敗。
func TestReviewFunctionsReturnTheDesignedMembersStartsAndDeadlines(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := newReviewWorld(t, f)
	for _, k := range reviewKinds {
		t.Run(k.kind, func(t *testing.T) {
			f.wantReview(t, k.kind, k.fn, w.at, w.want[k.kind])
		})
	}
	for _, k := range reviewKinds {
		if len(w.want[k.kind]) == 0 && k.kind != "CASE_INQUIRY_OVERDUE" && k.kind != "AUTHORITY_TARGET_NOTICE" {
			t.Errorf("%s：世界裡沒有成員，反例沒有對照", k.kind)
		}
	}
}

// 邊界 ±1µs：詢問逾期（due_at 當下進入）、告知被指名者（確認日期的台北 00:00 進入）、複審（review_by 前 24 小時進入）、解除請求（措施的 ends_at 當下離開）。
// mutation：把 <= 改成 <、台北日改成 UTC 日、24 小時改成 23 小時 59 分，各自讓一個斷言失敗。
func TestReviewBoundariesAreExactToTheMicrosecond(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	w := newReviewWorld(t, f)
	us := time.Microsecond
	member := func(fn string, at time.Time, id string) (reviewRow, bool) {
		r, ok := f.reviewSet(t, fn, at)[id]
		return r, ok
	}

	due := w.openInquiryDue
	id := w.openInquiry.String()
	if _, ok := member("review_case_inquiry_overdue", due.Add(-us), id); ok {
		t.Errorf("詢問逾期：due_at 前 1µs 不該進入")
	}
	if _, ok := member("review_case_inquiry_overdue", w.at, id); ok {
		t.Errorf("詢問逾期：還沒到 due_at（%v）不該進入", due)
	}
	for _, at := range []time.Time{due, due.Add(us)} {
		r, ok := member("review_case_inquiry_overdue", at, id)
		if !ok || !r.Start.Equal(due) || !r.Due.Equal(due.Add(24*time.Hour)) || r.CaseID == nil || *r.CaseID != w.openInquiryCase || r.InquiryID == nil {
			t.Errorf("詢問逾期：%v 應進入，開始 %v、期限 %v（預期 %v、%v）：%+v", at, fmtTime(r.Start), fmtTime(r.Due), due, due.Add(24*time.Hour), r)
		}
	}

	midnight := time.Date(2026, 10, 5, 0, 0, 0, 0, twtime.Taipei)
	item := fmt.Sprintf("%s/%05d", w.withheld.order, w.withheld.position)
	for _, tt := range []struct {
		at   time.Time
		want bool
	}{
		{midnight.Add(-us), false},
		{midnight, true},
		{midnight.Add(us), true},
		{time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC), true},
		{time.Date(2026, 10, 4, 15, 59, 59, 999999000, time.UTC), false},
	} {
		r, ok := member("review_authority_target_notice", tt.at, item)
		if ok != tt.want {
			t.Errorf("告知：%v 進入=%v，預期 %v", tt.at, ok, tt.want)
		}
		if ok && (!r.Start.Equal(midnight) || !r.Due.Equal(midnight.Add(72*time.Hour)) || r.Position == nil || *r.Position != 0 ||
			r.StoreID == nil || *r.StoreID != w.withheld.store || r.AccountID == nil || r.OrderID == nil || *r.OrderID != w.withheld.order) {
			t.Errorf("告知：%v 的開始 %v、期限 %v（預期 %v、%v）：%+v", tt.at, fmtTime(r.Start), fmtTime(r.Due), midnight, midnight.Add(72*time.Hour), r)
		}
	}
	second := fmt.Sprintf("%s/%05d", w.withheld.order, 1)
	secondMidnight := time.Date(2026, 10, 8, 0, 0, 0, 0, twtime.Taipei)
	if _, ok := member("review_authority_target_notice", secondMidnight.Add(-us), second); ok {
		t.Errorf("告知：位置 1 在 10-08 前不該進入")
	}
	if r, ok := member("review_authority_target_notice", secondMidnight, second); !ok || r.StoreID != nil || r.StoreName != nil || r.AccountID == nil {
		t.Errorf("告知：位置 1 在 10-08 進入，沒有指名店家時 store 是 NULL、帳號有值：%+v", r)
	}
	if _, ok := member("review_authority_target_notice", secondMidnight.Add(240*time.Hour), fmt.Sprintf("%s/%05d", w.withheld.order, 2)); ok {
		t.Errorf("告知：已告知的對象不該進入")
	}

	risk := w.reviewLater
	start := risk.reviewBy.Add(-24 * time.Hour)
	rid := risk.id.String()
	if _, ok := member("review_measure_review", start.Add(-us), rid); ok {
		t.Errorf("複審：進入時間前 1µs 不該進入")
	}
	for _, at := range []time.Time{start, start.Add(us), risk.reviewBy, risk.reviewBy.Add(us), risk.reviewBy.Add(48 * time.Hour)} {
		r, ok := member("review_measure_review", at, rid)
		if !ok || !r.Start.Equal(start) || !r.Due.Equal(risk.reviewBy) || r.StoreID == nil || *r.StoreID != risk.store {
			t.Errorf("複審：%v 應在結果裡，開始 %v、期限 %v（預期 %v、%v）", at, fmtTime(r.Start), fmtTime(r.Due), start, risk.reviewBy)
		}
	}

	accountID, s := f.open(t)
	ends := f.now.Add(10 * 24 * time.Hour)
	m := f.riskMeasure(t, s.StoreID, &ends)
	submitted := f.now
	requested, err := f.module.RequestRemediation(ctx, f.remediationInput(t, accountID, m.ID, "已改善"))
	must(t, err)
	lid := requested.Pending().ID.String()
	for _, tt := range []struct {
		at   time.Time
		want bool
	}{{ends.Add(-us), true}, {ends, false}, {ends.Add(us), false}} {
		r, ok := member("review_measure_lift_request", tt.at, lid)
		if ok != tt.want {
			t.Errorf("解除請求：%v 在結果裡=%v，預期 %v", tt.at, ok, tt.want)
		}
		if ok && (!r.Start.Equal(submitted) || !r.Due.Equal(submitted.Add(7*24*time.Hour))) {
			t.Errorf("解除請求：開始 %v、期限 %v", fmtTime(r.Start), fmtTime(r.Due))
		}
	}
}

func (f *fixture) goReviewSets(t *testing.T) (sets map[string]map[string]bool, decisionStarts map[string]time.Time) {
	t.Helper()
	ctx := context.Background()
	now := f.now
	sets = map[string]map[string]bool{}
	for _, k := range reviewKinds {
		sets[k.kind] = map[string]bool{}
	}
	decisionStarts = map[string]time.Time{}
	for _, r := range f.allReports(t, ReportListInput{}) {
		if r.State() == ReportStateAwaitingTriage {
			sets["REPORT_TRIAGE"][r.ID.String()] = true
		}
	}
	for _, c := range f.allCases(t, CaseListInput{}) {
		if c.Open() && !c.AwaitingSeller() {
			sets["CASE_DECISION"][c.ID.String()] = true
			start := c.OpenedAt
			for _, i := range f.inquiriesOf(t, c.ID) {
				if r := inquiryClockRestart(i); r != nil && r.After(start) {
					start = *r
				}
			}
			decisionStarts[c.ID.String()] = start
		}
		var after *InquiryCursor
		for {
			page, err := f.module.CaseInquiries(ctx, CaseInquiryListInput{CaseID: c.ID, PageSize: 2, After: after})
			must(t, err)
			for _, i := range page.Items {
				if i.Open() && !now.Before(i.DueAt) {
					sets["CASE_INQUIRY_OVERDUE"][i.ID.String()] = true
				}
			}
			if page.Next == nil {
				break
			}
			after = page.Next
		}
	}
	rows, err := f.db.Conn(ctx).Query(ctx, `SELECT id FROM seller.match_reviews WHERE status = 'OPEN' AND opened_at <= $1`, now)
	must(t, err)
	for rows.Next() {
		var id uuid.UUID
		must(t, rows.Scan(&id))
		sets["CONTENT_MATCH"][id.String()] = true
	}
	must(t, rows.Err())
	rows.Close()
	var afterOrder *AuthorityCursor
	for {
		page, err := f.module.AuthorityOrders(ctx, AuthorityOrderListInput{PageSize: 3, After: afterOrder})
		must(t, err)
		for _, o := range page.Items {
			if o.Open() {
				sets["AUTHORITY_ORDER"][o.ID.String()] = true
			}
			for _, target := range o.Targets {
				if n := target.Notice; n != nil && n.Kind == AuthorityNoticeWithheld && n.RecheckOn != nil && !n.RecheckOn.After(twtime.Day(now)) {
					sets["AUTHORITY_TARGET_NOTICE"][fmt.Sprintf("%s/%05d", o.ID, target.Position)] = true
				}
			}
		}
		if page.Next == nil {
			break
		}
		afterOrder = page.Next
	}
	var afterMeasure *MeasureCursor
	for {
		page, err := f.module.AdminMeasures(ctx, AdminMeasureListInput{PageSize: 3, After: afterMeasure})
		must(t, err)
		for _, m := range page.Items {
			if p := m.Pending(); p != nil && p.Kind == RequestKindAppeal {
				sets["MEASURE_APPEAL"][p.ID.String()] = true
			}
			if p := m.PendingRemediation(); p != nil {
				sets["MEASURE_LIFT_REQUEST"][p.ID.String()] = true
			}
		}
		if page.Next == nil {
			break
		}
		afterMeasure = page.Next
	}
	afterMeasure = nil
	for {
		page, err := f.module.AdminMeasures(ctx, AdminMeasureListInput{PageSize: 2, ReviewDue: true, After: afterMeasure})
		must(t, err)
		for _, m := range page.Items {
			sets["MEASURE_REVIEW"][m.ID.String()] = true
		}
		if page.Next == nil {
			break
		}
		afterMeasure = page.Next
	}
	afterMeasure = nil
	for {
		page, err := f.module.AdminMeasures(ctx, AdminMeasureListInput{PageSize: 3, After: afterMeasure})
		must(t, err)
		for _, m := range page.Items {
			for _, l := range f.measureOf(t, m.ID).LinkedAccounts {
				if l.SharedBankAccountPending {
					sets["SHARED_BANK_ACCOUNT"][m.ID.String()+"/"+strconv.FormatInt(l.AccountID, 10)] = true
				}
			}
		}
		if page.Next == nil {
			break
		}
		afterMeasure = page.Next
	}
	var afterKYC *KYCCursor
	for {
		page, err := f.module.AdminKYCApplications(ctx, KYCListInput{PageSize: 3, After: afterKYC})
		must(t, err)
		for _, a := range page.Items {
			if a.Status == KYCStatusSubmitted {
				sets["KYC_APPLICATION"][a.ID.String()] = true
			}
		}
		if page.Next == nil {
			break
		}
		afterKYC = page.Next
	}
	return sets, decisionStarts
}

// 成員 ⇔ Go 判定式：同一份資料集，逐種比較函式與判定式的成員集合；世界建完的那一刻（at）與一週後（詢問逾期、告知、複審都進入）各比一次。
// 待決定的開始時間再與由開案與詢問的事實算出的值比（含管理員撤回、不含系統撤回）。
// mutation：任一支函式的條件（例如詢問逾期的 <=、商家認證的店家狀態、解除請求的生效中）改掉，那一種的集合就不等於判定式的集合。
func TestReviewMembersAgreeWithTheGoPredicates(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := newReviewWorld(t, f)
	for _, tt := range []struct {
		name string
		at   time.Time
	}{{"建完的那一刻", w.at}, {"一週後", w.at.Add(7 * 24 * time.Hour)}} {
		f.now = tt.at
		goSets, starts := f.goReviewSets(t)
		for _, k := range reviewKinds {
			got := f.reviewSet(t, k.fn, tt.at)
			if len(got) != len(goSets[k.kind]) {
				t.Errorf("%s／%s：函式 %d 個，判定式 %d 個", tt.name, k.kind, len(got), len(goSets[k.kind]))
			}
			for id := range got {
				if !goSets[k.kind][id] {
					t.Errorf("%s／%s：%s 在函式裡，判定式說不是", tt.name, k.kind, id)
				}
			}
			for id := range goSets[k.kind] {
				if _, ok := got[id]; !ok {
					t.Errorf("%s／%s：%s 判定式說是，函式裡沒有", tt.name, k.kind, id)
				}
			}
			if tt.name == "一週後" && len(got) == 0 {
				t.Errorf("%s／%s：資料集裡沒有成員，比對是空轉", tt.name, k.kind)
			}
		}
		for id, start := range starts {
			if r := f.reviewSet(t, "review_case_decision", tt.at)[id]; r.Start == nil || !r.Start.Equal(start) {
				t.Errorf("%s：案件 %s 待決定的開始 %v，事實算出 %v", tt.name, id, fmtTime(r.Start), start)
			}
		}
	}
}

// 依 ID 批次讀的計畫：`WHERE <對象鍵> = ANY(ids)` 推進到底層表（函式是單一 SELECT、被內聯），在底層表的掃描節點上就是條件（Index Cond，或資料集小、
// planner 選了部分索引時的 Filter），而不是先算出全部再由外層過濾。函式沒有被內聯（Function Scan）或條件留在外層（Subquery Scan 的 Filter、
// Join Filter）時，底層表的節點上看不到 `= ANY`。EXPLAIN 不跑函式；計畫形狀與 TestExposableStoresJoinProbesMeasuresByAccount 同一個理由。
// mutation：把 review_report_triage 改成在函式內 UNION ALL 兩段、或改成 plpgsql，這裡失敗。
func TestReviewDeadlinePushdown(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := newReviewWorld(t, f)
	ctx := context.Background()
	for _, tt := range []struct{ fn, key, table, column string }{
		{"review_report_triage", "report_id", "reports", "id"},
		{"review_case_decision", "case_id", "cases", "id"},
		{"review_authority_order", "authority_order_id", "authority_orders", "id"},
		{"review_measure_appeal", "request_id", "measure_requests", "id"},
		{"review_measure_lift_request", "request_id", "measure_requests", "id"},
		{"review_measure_review", "measure_id", "measures", "id"},
		{"review_kyc_application", "kyc_application_id", "kyc_applications", "application_id"},
		{"review_content_match", "match_review_id", "match_reviews", "id"},
	} {
		var plan []byte
		err := f.db.InTx(ctx, func(ctx context.Context) error {
			ids := []uuid.UUID{uuid.NewV7()}
			return f.db.Conn(ctx).QueryRow(ctx, fmt.Sprintf(`EXPLAIN (FORMAT JSON) SELECT r.%s::uuid, r.start_at::timestamptz, r.due_at::timestamptz
				FROM seller.%s($1::timestamptz) r WHERE r.%s = ANY($2::uuid[])`, tt.key, tt.fn, tt.key), w.at, ids).Scan(&plan)
		})
		must(t, err)
		if strings.Contains(string(plan), "Function Scan") || strings.Contains(string(plan), "Subquery Scan") {
			t.Errorf("%s：函式沒有被內聯：\n%s", tt.fn, plan)
		}
		pushed := false
		for _, n := range planNodes(t, plan) {
			if n["Relation Name"] != tt.table {
				continue
			}
			for _, field := range []string{"Index Cond", "Filter"} {
				if cond, _ := n[field].(string); anyOn(tt.column).MatchString(cond) {
					pushed = true
				}
			}
		}
		if !pushed {
			t.Errorf("%s：`%s = ANY` 沒有推進到 %s 的掃描節點（Index Cond 或 Filter 沒有 %s = ANY）：\n%s", tt.fn, tt.key, tt.table, tt.column, plan)
		}
	}
}

func planNodes(t *testing.T, plan []byte) []map[string]any {
	t.Helper()
	var doc []struct {
		Plan map[string]any `json:"Plan"`
	}
	must(t, json.Unmarshal(plan, &doc))
	var out []map[string]any
	var walk func(n map[string]any)
	walk = func(n map[string]any) {
		out = append(out, n)
		children, _ := n["Plans"].([]any)
		for _, c := range children {
			if m, ok := c.(map[string]any); ok {
				walk(m)
			}
		}
	}
	for _, d := range doc {
		walk(d.Plan)
	}
	return out
}

func anyOn(column string) *regexp.Regexp {
	return regexp.MustCompile(`\(` + regexp.QuoteMeta(column) + ` = ANY \(`)
}

func wantDeadline(t *testing.T, label string, got *Deadline, start, due time.Time) {
	t.Helper()
	if got == nil {
		t.Errorf("%s：義務還在，期限要有值", label)
		return
	}
	if !got.Start.Equal(start) || !got.Due.Equal(due) {
		t.Errorf("%s：開始 %v、期限 %v，預期 %v、%v", label, got.Start, got.Due, start, due)
	}
}

func wantNoDeadline(t *testing.T, label string, got *Deadline) {
	t.Helper()
	if got != nil {
		t.Errorf("%s：義務已經結束，不該有期限：%+v", label, *got)
	}
}

// 資源的 *_deadline 在義務還在時有值（開始與期限等於設計 §1.2 的值），義務結束後沒有；清單與單筆讀同一份。
func TestResourceDeadlinesExistWhileTheObligationDoes(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	const hour = time.Hour

	_, sR := f.open(t)
	food := f.reportBy(t, sR.StoreID, policy.FoodSafety)
	fraud := f.reportBy(t, sR.StoreID, policy.Fraud)
	created := f.now
	wantDeadline(t, "食安通報", f.reportOf(t, food.ID).TriageDeadline, created, created.Add(4*hour))
	wantDeadline(t, "其他類別通報", f.reportOf(t, fraud.ID).TriageDeadline, created, created.Add(72*hour))
	for _, r := range f.allReports(t, ReportListInput{}) {
		switch r.ID {
		case food.ID:
			wantDeadline(t, "清單的食安通報", r.TriageDeadline, created, created.Add(4*hour))
		case fraud.ID:
			wantDeadline(t, "清單的其他類別通報", r.TriageDeadline, created, created.Add(72*hour))
		}
	}
	f.tick(hour)
	triaged := f.mustTriage(t, food.ID, policy.FoodSafety, severityPtr(SeverityHigh))
	wantNoDeadline(t, "分案後的通報", f.reportOf(t, food.ID).TriageDeadline)
	wantNoDeadline(t, "分案後的通報（分案的回應）", triaged.TriageDeadline)
	opened := f.now

	c := f.caseOf(t, *triaged.CaseID)
	wantDeadline(t, "待決定", c.DecideDeadline, opened, opened.Add(72*hour))
	f.tick(hour)
	inquiry := f.mustInquire(t, c.ID)
	wantNoDeadline(t, "等賣家的案件（詢問的回應）", inquiry.Case.DecideDeadline)
	wantNoDeadline(t, "等賣家的案件", f.caseOf(t, c.ID).DecideDeadline)
	wantDeadline(t, "詢問的回覆期限", &Deadline{Start: inquiry.Inquiry.CreatedAt, Due: inquiry.Inquiry.DueAt}, f.now, f.now.Add(InquiryDefaultDue))
	f.tick(2 * hour)
	received := f.now.Add(-hour)
	_, err := f.reply(t, inquiry.Inquiry.ID, received)
	must(t, err)
	wantDeadline(t, "回覆後的待決定", f.caseOf(t, c.ID).DecideDeadline, received, received.Add(72*hour))
	f.riskFromCase(t, sR.StoreID, c.ID)
	f.tick(hour)
	decided, err := f.decide(t, c.ID, DecisionActionTaken, "")
	must(t, err)
	wantNoDeadline(t, "結案後的決定期限", decided.DecideDeadline)

	accountA, _ := f.open(t)
	f.tick(hour)
	order := f.createOrder(t, f.orderIn(AuthorityDataRequest, AuthorityTargetInput{AccountID: accountA}))
	wantDeadline(t, "處理中的來函", order.Deadline, order.ReceivedAt, order.DueAt)
	wantDeadline(t, "處理中的來函（固定值）", order.Deadline, f.now, f.now.Add(72*hour))
	done, err := f.completeOrder(order, nil, f.notifyAll(order))
	must(t, err)
	wantNoDeadline(t, "完成的來函", done.Deadline)
	wantNoDeadline(t, "完成的來函（重讀）", f.orderOf(t, order.ID).Deadline)

	f.tick(hour)
	appealAccount, _, appealable := f.appealable(t)
	f.appeal(t, appealAccount, appealable, "不成立")
	submitted := f.now
	admin, err := f.module.Measure(ctx, appealable.ID)
	must(t, err)
	wantDeadline(t, "待處理的申覆", admin.Pending().DecideDeadline, submitted, submitted.Add(7*24*hour))
	wantNoDeadline(t, "申覆的措施沒有複審", admin.ReviewDeadline)
	f.tick(hour)
	_, err = f.module.DecideAppeal(ctx, DecideAppealInput{MeasureID: appealable.ID, AdminID: 9, ExpectedVersion: admin.Version, Outcome: RequestRejected, Reason: "維持"})
	must(t, err)
	after, err := f.module.Measure(ctx, appealable.ID)
	must(t, err)
	for _, r := range after.Requests {
		wantNoDeadline(t, "裁定後的申覆", r.DecideDeadline)
	}

	_, sRisk := f.open(t)
	review := f.now.Add(30 * hour)
	risk, err := f.module.CreateMeasure(ctx, CreateMeasureInput{
		AdminID: 7, StoreID: sRisk.StoreID, Kind: MeasureSuspension, StatementToSeller: "疑似詐欺", Note: "內部紀錄", ReviewBy: &review, Risk: &RiskBasis{Ground: RiskFraud},
	})
	must(t, err)
	wantNoDeadline(t, "review_by 前 24 小時以前", risk.Measure.ReviewDeadline)
	wantNoDeadline(t, "review_by 前 24 小時以前（重讀）", f.measureOf(t, risk.Measure.ID).ReviewDeadline)
	f.tick(7 * hour)
	wantDeadline(t, "進入複審", f.measureOf(t, risk.Measure.ID).ReviewDeadline, review.Add(-24*hour), review)
	ended, err := f.lift(ctx, risk.Measure)
	must(t, err)
	wantNoDeadline(t, "結束的措施沒有複審期限", ended.ReviewDeadline)
	wantNoDeadline(t, "結束的措施沒有複審期限（重讀）", f.measureOf(t, risk.Measure.ID).ReviewDeadline)

	f.tick(hour)
	accountK, sK := f.open(t)
	kyc := f.submitKYCFor(t, accountK)
	submittedKYC := f.now
	wantDeadline(t, "審核中的商家認證（送出的回應不帶，重讀）", mustStoreKYC(t, f, sK.StoreID).DecideDeadline, submittedKYC, submittedKYC.Add(7*24*hour))
	f.tick(hour)
	must(t, approve(f, kyc))
	wantNoDeadline(t, "核准後的商家認證", mustStoreKYC(t, f, sK.StoreID).DecideDeadline)
}

func mustStoreKYC(t *testing.T, f *fixture, storeID int64) KYCApplication {
	t.Helper()
	a, ok, err := f.module.StoreKYC(context.Background(), storeID)
	must(t, err)
	if !ok {
		t.Fatalf("店家 %d 沒有商家認證", storeID)
	}
	return a
}

func inquiryClockRestart(i AdminInquiry) *time.Time {
	switch {
	case i.Reply != nil:
		t := i.Reply.ReceivedAt
		return &t
	case i.Withdrawn != nil && i.Withdrawn.Cause == InquiryWithdrawAdmin:
		t := i.Withdrawn.At
		return &t
	}
	return nil
}
