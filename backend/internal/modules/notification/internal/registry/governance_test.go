package registry

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func entryOf(t *testing.T, name string) Entry {
	t.Helper()
	e, ok := Lookup(name)
	if !ok {
		t.Fatalf("沒有型別 %s", name)
	}
	return e
}

func TestCaseClosedFanoutTellsMarkedReportersApartAndKeepsTheCaseResult(t *testing.T) {
	caseID := exampleCaseID
	refs := []ReporterRef{}
	for i, mark := range []string{"", ReportOutcomeInsufficient, ReportOutcomeDuplicate, ReportOutcomeAbusive} {
		refs = append(refs, ReporterRef{Principal: BuyerPrincipal(idfixture.Buyer(int64(i + 1))), ReportID: exampleReportID, Mark: mark})
	}
	r := fakeResolver{reporters: map[ids.CaseID]map[model.Audience][]ReporterRef{caseID: {model.AudienceBuyer: refs}}}
	for decision, result := range map[string]string{ModerationOutcomeViolation: ReportOutcomeActionTaken, ModerationOutcomeNoViolation: ReportOutcomeNoViolation} {
		page, err := entryOf(t, "moderation_case_closed_buyers").Spawn(context.Background(), r,
			mustJSON(t, ModerationCaseClosedParams{CaseID: caseID, Outcome: decision, OccurredAt: exampleAt}), PageRequest{Limit: 10, OccurredAt: exampleAt})
		if err != nil || len(page.Items) != 4 {
			t.Fatalf("%s：%d 件，%v", decision, len(page.Items), err)
		}
		want := [][2]string{{result, ""}, {ReportOutcomeInsufficient, ""}, {ReportOutcomeDuplicate, result}, {ReportOutcomeAbusive, result}}
		for i, it := range page.Items {
			var p ReportResolvedParams
			if err := json.Unmarshal(it.Params, &p); err != nil {
				t.Fatal(err)
			}
			if got := [2]string{p.Outcome, p.CaseOutcome}; got != want[i] {
				t.Errorf("%s 第 %d 位檢舉人 %v，預期 %v", decision, i, got, want[i])
			}
		}
	}
	bad := fakeResolver{reporters: map[ids.CaseID]map[model.Audience][]ReporterRef{caseID: {model.AudienceBuyer: {{Principal: BuyerPrincipal(idfixture.Buyer(1)), ReportID: exampleReportID, Mark: "OTHER"}}}}}
	if _, err := entryOf(t, "moderation_case_closed_buyers").Spawn(context.Background(), bad,
		mustJSON(t, ModerationCaseClosedParams{CaseID: caseID, Outcome: ModerationOutcomeViolation, OccurredAt: exampleAt}), PageRequest{Limit: 10, OccurredAt: exampleAt}); err == nil {
		t.Error("不認得的標記要失敗")
	}
}

func TestCaseClosedFanoutReadsOnlyItsSideAndPagesFromTheCursor(t *testing.T) {
	caseID := exampleCaseID
	r := fakeResolver{reporters: map[ids.CaseID]map[model.Audience][]ReporterRef{caseID: {
		model.AudienceBuyer: {
			{Principal: BuyerPrincipal(idfixture.Buyer(7)), ReportID: ids.MustParse[ids.ReportID]("0190a000-0000-7000-8000-0000000000a1")},
			{Principal: BuyerPrincipal(idfixture.Buyer(8)), ReportID: ids.MustParse[ids.ReportID]("0190a000-0000-7000-8000-0000000000a4")},
			{Principal: BuyerPrincipal(idfixture.Buyer(12)), ReportID: ids.MustParse[ids.ReportID]("0190a000-0000-7000-8000-0000000000a6")},
		},
		model.AudienceStore: {
			{Principal: StorePrincipal(idfixture.Store(21)), ReportID: ids.MustParse[ids.ReportID]("0190a000-0000-7000-8000-0000000000a2")},
			{Principal: StorePrincipal(idfixture.Store(22)), ReportID: ids.MustParse[ids.ReportID]("0190a000-0000-7000-8000-0000000000a3")},
		},
	}}}
	params := mustJSON(t, ModerationCaseClosedParams{CaseID: caseID, Outcome: ModerationOutcomeViolation, OccurredAt: exampleAt})
	collect := func(parent string, store bool) (idList []uuid.UUID, cursors []uuid.UUID) {
		e := entryOf(t, parent)
		var after uuid.UUID
		for {
			cursors = append(cursors, after)
			page, err := e.Spawn(context.Background(), r, params, PageRequest{After: after, Limit: 2, OccurredAt: exampleAt})
			if err != nil {
				t.Fatalf("%s：%v", parent, err)
			}
			for _, it := range page.Items {
				idList = append(idList, it.ID)
				var p ReportResolvedParams
				if err := json.Unmarshal(it.Params, &p); err != nil {
					t.Fatal(err)
				}
				if p.Outcome != ReportOutcomeActionTaken || (store && p.StoreID.UUID() != it.ID) || (!store && p.BuyerID.UUID() != it.ID) {
					t.Fatalf("%s 的子參數 %+v", parent, p)
				}
			}
			if page.Done {
				return idList, cursors
			}
			after = page.Next
		}
	}
	if idList, cursors := collect("moderation_case_closed_buyers", false); !slices.Equal(idList, []uuid.UUID{idfixture.Buyer(7).UUID(), idfixture.Buyer(8).UUID(), idfixture.Buyer(12).UUID()}) || !slices.Equal(cursors, []uuid.UUID{uuid.Nil(), idfixture.Buyer(8).UUID()}) {
		t.Errorf("買家檢舉人 %v，游標 %v", idList, cursors)
	}
	if idList, cursors := collect("moderation_case_closed_stores", true); !slices.Equal(idList, []uuid.UUID{idfixture.Store(21).UUID(), idfixture.Store(22).UUID()}) || !slices.Equal(cursors, []uuid.UUID{uuid.Nil(), idfixture.Store(22).UUID()}) {
		t.Errorf("店家檢舉人 %v，游標 %v", idList, cursors)
	}
}

func TestCaseClosedFanoutRejectsAnUnknownOutcomeAndANonIncreasingReporter(t *testing.T) {
	caseID := exampleCaseID
	r := fakeResolver{reporters: map[ids.CaseID]map[model.Audience][]ReporterRef{caseID: {model.AudienceBuyer: {{Principal: BuyerPrincipal(idfixture.Buyer(7)), ReportID: exampleReportID}}}}}
	e := entryOf(t, "moderation_case_closed_buyers")
	bad := mustJSON(t, ModerationCaseClosedParams{CaseID: caseID, Outcome: "OTHER", OccurredAt: exampleAt})
	if _, err := e.Spawn(context.Background(), r, bad, PageRequest{Limit: 10}); !errors.Is(err, ErrBadParams) {
		t.Errorf("不認得的案件結果要是永久錯誤：%v", err)
	}
	good := mustJSON(t, ModerationCaseClosedParams{CaseID: caseID, Outcome: ModerationOutcomeViolation, OccurredAt: exampleAt})
	if _, err := e.Spawn(context.Background(), r, good, PageRequest{Limit: 10}); err != nil {
		t.Errorf("第一頁：%v", err)
	}
	if _, err := e.Spawn(context.Background(), staleReporters{r}, good, PageRequest{After: idfixture.Buyer(7).UUID(), Limit: 10}); err == nil {
		t.Error("檢舉人號碼沒有大於游標要回錯誤")
	}
}

type staleReporters struct{ fakeResolver }

func (s staleReporters) CaseReporters(ctx context.Context, caseID ids.CaseID, audience model.Audience, _ uuid.UUID, limit int) ([]ReporterRef, error) {
	return s.fakeResolver.CaseReporters(ctx, caseID, audience, uuid.Nil(), limit)
}

func TestModerationOutcomesMapToTheReportOutcomeCategories(t *testing.T) {
	caseID := exampleCaseID
	r := fakeResolver{reporters: map[ids.CaseID]map[model.Audience][]ReporterRef{caseID: {model.AudienceBuyer: {{Principal: BuyerPrincipal(idfixture.Buyer(7)), ReportID: exampleReportID}}}}}
	e := entryOf(t, "moderation_case_closed_buyers")
	for outcome, want := range map[string]string{ModerationOutcomeViolation: ReportOutcomeActionTaken, ModerationOutcomeNoViolation: ReportOutcomeNoViolation} {
		page, err := e.Spawn(context.Background(), r, mustJSON(t, ModerationCaseClosedParams{CaseID: caseID, Outcome: outcome, OccurredAt: exampleAt}), PageRequest{Limit: 10})
		if err != nil || len(page.Items) != 1 {
			t.Fatalf("%s：%+v %v", outcome, page, err)
		}
		var p ReportResolvedParams
		if err := json.Unmarshal(page.Items[0].Params, &p); err != nil || p.Outcome != want {
			t.Errorf("%s 對到 %q，預期 %q（%v）", outcome, p.Outcome, want, err)
		}
	}
}

func TestStoreSideTypesResolveTheStoreOwner(t *testing.T) {
	r := fakeResolver{stores: map[ids.StoreID]ids.AccountID{idfixture.Store(11): idfixture.Account(501)}}
	e := entryOf(t, "store_suspended")
	x, ok, err := e.Expand(context.Background(), r, mustJSON(t, StoreSuspendedParams{StoreID: idfixture.Store(11), MeasureID: exampleMeasureID, OccurredAt: exampleAt}))
	if err != nil || !ok || x.Recipient != (Recipient{AccountID: idfixture.Account(501), StoreID: idfixture.Store(11)}) {
		t.Fatalf("存活的店：%+v %v %v", x, ok, err)
	}
	if _, ok, err := e.Expand(context.Background(), r, mustJSON(t, StoreSuspendedParams{StoreID: idfixture.Store(12), MeasureID: exampleMeasureID, OccurredAt: exampleAt})); err != nil || ok {
		t.Errorf("已關閉或不存在的店沒有收件人：ok=%v %v", ok, err)
	}
	if _, _, err := e.Expand(context.Background(), r, mustJSON(t, StoreSuspendedParams{StoreID: ids.StoreID{}, MeasureID: exampleMeasureID, OccurredAt: exampleAt})); !errors.Is(err, ErrBadParams) {
		t.Errorf("店家號碼不合法要是永久錯誤：%v", err)
	}
}

func TestReportNoticesSkipReportersWhoAreGone(t *testing.T) {
	r := fakeResolver{buyers: map[ids.BuyerID]ids.AccountID{idfixture.Buyer(42): idfixture.Account(4)}, stores: map[ids.StoreID]ids.AccountID{idfixture.Store(11): idfixture.Account(1)}}
	for name, gone := range map[string]ReportSubmissionParams{
		"report_insufficient":       {ReportID: exampleReportID, BuyerID: idfixture.Buyer(43), OccurredAt: exampleAt},
		"store_report_insufficient": {ReportID: exampleReportID, StoreID: idfixture.Store(12), OccurredAt: exampleAt},
	} {
		if _, ok, err := entryOf(t, name).Expand(context.Background(), r, mustJSON(t, gone)); err != nil || ok {
			t.Errorf("%s：已刪帳號或已關閉的檢舉人沒有收件人：ok=%v %v", name, ok, err)
		}
	}
}

func TestExpandRejectsValuesThatHaveNoText(t *testing.T) {
	r := fakeResolver{buyers: map[ids.BuyerID]ids.AccountID{idfixture.Buyer(42): idfixture.Account(4)}, stores: map[ids.StoreID]ids.AccountID{idfixture.Store(11): idfixture.Account(1)}}
	for name, c := range map[string]struct {
		typ    string
		params any
	}{
		"措施種類":        {"store_measure_issued", StoreMeasureIssuedParams{StoreID: idfixture.Store(11), MeasureID: exampleMeasureID, Kind: MeasureKindSuspension, OccurredAt: exampleAt}},
		"請求種類":        {"store_measure_request_decided", StoreMeasureRequestDecidedParams{StoreID: idfixture.Store(11), MeasureID: exampleMeasureID, RequestID: exampleMeasureRequestID, RequestKind: "OTHER", OccurredAt: exampleAt}},
		"詢問種類":        {"store_case_inquiry", StoreCaseInquiryParams{StoreID: idfixture.Store(11), InquiryID: exampleInquiryID, Kind: "OTHER", DueAt: exampleDueAt, OccurredAt: exampleAt}},
		"補件檔位":        {"payout_account_deadline", PayoutAccountDeadlineParams{StoreID: idfixture.Store(11), Deadline: exampleDueAt, Tier: "OTHER", OccurredAt: exampleAt}},
		"重複沒有案件結果":    {"report_resolved", ReportResolvedParams{ReportID: exampleReportID, BuyerID: idfixture.Buyer(42), Outcome: ReportOutcomeDuplicate, OccurredAt: exampleAt}},
		"濫用的案件結果不認得":  {"report_resolved", ReportResolvedParams{ReportID: exampleReportID, BuyerID: idfixture.Buyer(42), Outcome: ReportOutcomeAbusive, CaseOutcome: "OTHER", OccurredAt: exampleAt}},
		"沒標記卻帶案件結果":   {"report_resolved", ReportResolvedParams{ReportID: exampleReportID, BuyerID: idfixture.Buyer(42), Outcome: ReportOutcomeActionTaken, CaseOutcome: ReportOutcomeActionTaken, OccurredAt: exampleAt}},
		"內容不足的店型別帶買家": {"store_report_insufficient", ReportSubmissionParams{ReportID: exampleReportID, BuyerID: idfixture.Buyer(42), StoreID: idfixture.Store(11), OccurredAt: exampleAt}},
		"結果類別":        {"report_resolved", ReportResolvedParams{ReportID: exampleReportID, BuyerID: idfixture.Buyer(42), Outcome: "OTHER", OccurredAt: exampleAt}},
		"買家型別帶店":      {"report_received", ReportSubmissionParams{ReportID: exampleReportID, BuyerID: idfixture.Buyer(42), StoreID: idfixture.Store(11), OccurredAt: exampleAt}},
		"店型別帶買家":      {"store_report_received", ReportSubmissionParams{ReportID: exampleReportID, BuyerID: idfixture.Buyer(42), StoreID: idfixture.Store(11), OccurredAt: exampleAt}},
	} {
		if _, _, err := entryOf(t, c.typ).Expand(context.Background(), r, mustJSON(t, c.params)); !errors.Is(err, ErrBadParams) {
			t.Errorf("%s：%v", name, err)
		}
	}
}

func TestHiddenNoticeNeedsItsEnforcementAndDeadline(t *testing.T) {
	hidden := entryOf(t, "content_hidden")
	good := ContentHiddenParams{
		EnforcementID: exampleBuyerMeasureID, BuyerID: idfixture.Buyer(42), Source: ContentSourceSocial, Category: policy.Spam,
		AppealDeadline: exampleAt, OccurredAt: exampleAt,
	}
	if _, err := hidden.Render(uitext.EN, mustJSON(t, good)); err != nil {
		t.Fatal(err)
	}
	noID, noDeadline := good, good
	noID.EnforcementID, noDeadline.AppealDeadline = ids.MeasureID{}, time.Time{}
	for name, p := range map[string]ContentHiddenParams{"缺認定 ID": noID, "缺期限": noDeadline} {
		if _, err := hidden.Render(uitext.EN, mustJSON(t, p)); err == nil {
			t.Errorf("%s 應該組字失敗", name)
		}
	}
}

func TestEverySourceAndOutcomeHasText(t *testing.T) {
	for _, source := range []string{ContentSourceSocial, ContentSourceReview, ContentSourceMessage} {
		for _, l := range []uitext.Locale{uitext.ZhTW, uitext.EN} {
			if m, err := contentSourceLabel(l, source); err != nil || m.Lang() != l || m.String() == "" {
				t.Errorf("內容來源 %s/%s：%+v %v", source, l, m, err)
			}
		}
	}
	for _, outcome := range []string{ReportOutcomeActionTaken, ReportOutcomeNoViolation, ReportOutcomeInsufficient, ReportOutcomeDuplicate, ReportOutcomeAbusive} {
		for _, l := range []uitext.Locale{uitext.ZhTW, uitext.EN} {
			if m, err := reportOutcomeLabel(l, outcome); err != nil || m.Lang() != l || m.String() == "" {
				t.Errorf("檢舉結果 %s/%s：%+v %v", outcome, l, m, err)
			}
		}
	}
	if _, err := contentSourceLabel(uitext.EN, "OTHER"); err == nil {
		t.Error("不認得的來源要失敗")
	}
}

func TestConfirmationTypesAreEmailOnly(t *testing.T) {
	for _, name := range []string{"store_deletion_requested", "buyer_deletion_requested"} {
		spec := entryOf(t, name).Spec()
		if !slices.Equal(spec.Channels, []model.Channel{model.ChannelEmail}) || spec.Category != model.CategoryAccount {
			t.Errorf("%s 的渠道或分類：%+v", name, spec)
		}
	}
	for _, name := range []string{"store_suspended", "kyc_approved", "content_hidden", "report_received"} {
		if !slices.Contains(entryOf(t, name).Spec().Channels, model.ChannelInbox) {
			t.Errorf("%s 沒有收件匣", name)
		}
	}
}

func TestAResumedStoreThatIsStillSuspendedIsNotToldItCanTakeOrders(t *testing.T) {
	e := entryOf(t, "store_resumed")
	raw := []byte(`{"store_id":"00000000-0000-7000-800c-00000000000b","event_id":"0190a000-0000-7000-8000-000000000007","occurred_at":"2026-11-23T04:30:00Z"}`)
	for suspended, want := range map[bool]bool{true: false, false: true} {
		r := fakeResolver{stores: map[ids.StoreID]ids.AccountID{idfixture.Store(11): idfixture.Account(5)}, suspended: map[ids.StoreID]bool{idfixture.Store(11): suspended}}
		_, ok, err := e.Expand(context.Background(), r, raw)
		if err != nil || ok != want {
			t.Errorf("停權=%v：寄送=%v（%v），預期 %v", suspended, ok, err, want)
		}
	}
}

func TestStoreMeasureNoticesStateTheAppealDeadline(t *testing.T) {
	deadline := time.Date(2027, 5, 26, 2, 0, 0, 0, time.UTC)
	const sentence = "如有異議，可在 2027/05/26 10:00 前提出一次申覆。"
	for name, params := range map[string]any{
		"store_measure_issued":     StoreMeasureIssuedParams{StoreID: idfixture.Store(11), MeasureID: exampleMeasureID, Kind: MeasureKindWarning, OccurredAt: exampleAt, AppealDeadline: &deadline},
		"store_content_taken_down": StoreContentTakenDownParams{StoreID: idfixture.Store(11), MeasureID: exampleMeasureID, ItemCount: 1, OccurredAt: exampleAt, AppealDeadline: &deadline},
	} {
		e, ok := Lookup(name)
		if !ok {
			t.Fatalf("沒有 %s", name)
		}
		raw, err := json.Marshal(params)
		if err != nil {
			t.Fatal(err)
		}
		content, err := e.Render(uitext.ZhTW, raw)
		if err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		if body := content.Body; !strings.HasSuffix(body, sentence) {
			t.Errorf("%s 要寫出申覆期限：%q", name, body)
		}
	}
}
