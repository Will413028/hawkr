package intake

import (
	"encoding/json"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var pureHelpers = []string{
	"measureCreatedIntent", "requestDecidedIntent", "measureRevokedNotified", "measureEndedNotified", "buyerMeasureEndedNotified", "buyerMeasureCreatedIntent", "buyerMeasureEndedIntent", "moderationReportReceivedIntent", "reporterNotice", "socialAuthorBuyer", "messageAuthorBuyer", "delegationEndKind", "string",
}

func TestGovernanceSubscribersOnlyAccept(t *testing.T) {
	fns, imports := funcs(t, "subscribers_governance.go")
	if len(fns) < 23 {
		t.Fatalf("subscribers_governance.go 只有 %d 個訂閱者，預期至少 23 個", len(fns))
	}
	for _, fn := range fns {
		accepts := 0
		for _, c := range calls(fn, imports) {
			switch {
			case c == ".Accept":
				accepts++
			case !slices.Contains(pureHelpers, c):
				t.Errorf("%s 呼叫了 %s；治理訂閱者只准呼叫 Accept 與純函式 %v", fn.Name.Name, c, pureHelpers)
			}
		}
		if accepts != 1 {
			t.Errorf("%s 有 %d 處 Accept，預期剛好 1 處", fn.Name.Name, accepts)
		}
	}
}

func TestGovernanceIntentHelpersArePure(t *testing.T) {
	allowed := []string{"len", "string", "fmt.Errorf", ".Revokes", "reporterNotice", "contentSource", "uuid.Nil", ".IsZero"}
	fns, imports := funcs(t, "governance_intents.go")
	for _, fn := range fns {
		for _, c := range calls(fn, imports) {
			if !slices.Contains(allowed, c) {
				t.Errorf("%s 呼叫了 %s，純函式只准 %v", fn.Name.Name, c, allowed)
			}
		}
	}
}

func TestRegistryValuesMatchTheOwnersEnums(t *testing.T) {
	for _, c := range []struct{ got, want string }{
		{registry.MeasureKindWarning, string(moderation.MeasureWarning)},
		{registry.MeasureKindTermination, string(moderation.MeasureTermination)},
		{registry.MeasureKindSuspension, string(moderation.MeasureSuspension)},
		{registry.MeasureKindTakedown, string(moderation.MeasureContentTakedown)},
		{registry.RequestKindAppeal, string(moderation.RequestKindAppeal)},
		{registry.RequestKindRemediation, string(moderation.RequestKindRemediation)},
		{registry.RequestOutcomeAccepted, string(moderation.RequestAccepted)},
		{registry.RequestOutcomeRejected, string(moderation.RequestRejected)},
		{registry.InquiryKindRecords, string(moderation.InquiryKindRecords)},
		{registry.InquiryKindExplanation, string(moderation.InquiryKindExplanation)},
		{registry.DeadlineTierSevenDays, string(payment.DeadlineSevenDays)},
		{registry.DeadlineTierOneDay, string(payment.DeadlineOneDay)},
		{registry.ReportOutcomeInsufficient, string(moderation.MarkInsufficient)},
		{registry.ReportOutcomeDuplicate, string(moderation.MarkDuplicate)},
		{registry.ReportOutcomeAbusive, string(moderation.MarkAbusive)},
		{registry.ModerationOutcomeViolation, string(moderation.OutcomeViolation)},
		{registry.ModerationOutcomeNoViolation, string(moderation.OutcomeNoViolation)},
	} {
		if c.got != c.want {
			t.Errorf("註冊表的值 %q 與擁有模組的值 %q 不同", c.got, c.want)
		}
	}
}

func render(t *testing.T, typ string, params any, l uitext.Locale) error {
	t.Helper()
	e, ok := registry.Lookup(typ)
	if !ok {
		t.Fatalf("沒有型別 %s", typ)
	}
	raw, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.Render(l, raw)
	return err
}

func TestEveryOwnerEnumValueRenders(t *testing.T) {
	at := time.Date(2026, 11, 23, 4, 30, 0, 0, time.UTC)
	id := uuid.MustParse("0190a000-0000-7000-8000-000000000002")
	for _, l := range []uitext.Locale{uitext.ZhTW, uitext.EN} {
		for _, k := range []moderation.MeasureKind{moderation.MeasureWarning, moderation.MeasureTermination} {
			if err := render(t, "store_measure_issued", registry.StoreMeasureIssuedParams{StoreID: idfixture.Store(1), MeasureID: ids.From[ids.MeasureID](id), Kind: string(k), OccurredAt: at}, l); err != nil {
				t.Errorf("措施 %s/%s：%v", k, l, err)
			}
		}
		for _, k := range moderation.RequestKindValues() {
			for _, o := range []moderation.RequestState{moderation.RequestAccepted, moderation.RequestRejected} {
				p := registry.StoreMeasureRequestDecidedParams{StoreID: idfixture.Store(1), MeasureID: ids.From[ids.MeasureID](id), RequestID: ids.From[ids.MeasureRequestID](id), RequestKind: string(k), Outcome: string(o), OccurredAt: at}
				if err := render(t, "store_measure_request_decided", p, l); err != nil {
					t.Errorf("請求 %s/%s/%s：%v", k, o, l, err)
				}
			}
		}
		for _, k := range moderation.InquiryKindValues() {
			if err := render(t, "store_case_inquiry", registry.StoreCaseInquiryParams{StoreID: idfixture.Store(1), InquiryID: ids.From[ids.CaseInquiryID](id), Kind: string(k), DueAt: at, OccurredAt: at}, l); err != nil {
				t.Errorf("詢問 %s/%s：%v", k, l, err)
			}
		}
		for _, o := range []string{registry.ReportOutcomeActionTaken, registry.ReportOutcomeNoViolation, registry.ReportOutcomeInsufficient, registry.ReportOutcomeDuplicate, registry.ReportOutcomeAbusive} {
			p := registry.ReportResolvedParams{ReportID: ids.From[ids.ReportID](id), BuyerID: idfixture.Buyer(1), Outcome: o, OccurredAt: at}
			if o == registry.ReportOutcomeDuplicate || o == registry.ReportOutcomeAbusive {
				p.CaseOutcome = registry.ReportOutcomeActionTaken
			}
			if err := render(t, "report_resolved", p, l); err != nil {
				t.Errorf("檢舉結果 %s/%s：%v", o, l, err)
			}
		}
	}
}

func TestMeasureCreatedIntentPicksTheTypeByKind(t *testing.T) {
	id := ids.MustParse[ids.MeasureID]("0190a000-0000-7000-8000-000000000002")
	e := moderation.MeasureCreated{MeasureID: id, StoreID: idfixture.Store(11), Kind: moderation.MeasureWarning}
	if name, _, ok := measureCreatedIntent(e); !ok || name != "store_measure_issued" {
		t.Errorf("警告：%q %v", name, ok)
	}
	e.Kind = moderation.MeasureTermination
	if name, _, ok := measureCreatedIntent(e); !ok || name != "store_measure_issued" {
		t.Errorf("終止：%q %v", name, ok)
	}
	e.Kind = moderation.MeasureSuspension
	name, params, ok := measureCreatedIntent(e)
	if p, isSuspended := params.(registry.StoreSuspendedParams); !ok || name != "store_suspended" || !isSuspended || p.MeasureID != id || p.AppealDeadline == nil {
		t.Errorf("停權措施：%q %+v %v", name, params, ok)
	}
	e.Kind = moderation.MeasureContentTakedown
	e.Contents = make([]contentkind.ContentRef, 3)
	name, params, ok = measureCreatedIntent(e)
	if p, isTakedown := params.(registry.StoreContentTakenDownParams); !ok || name != "store_content_taken_down" || !isTakedown || p.ItemCount != 3 {
		t.Errorf("內容下架：%q %+v %v", name, params, ok)
	}
}

func TestRequestDecidedIntentRegistersEveryDecisionAsRequestDecided(t *testing.T) {
	id := ids.MustParse[ids.MeasureID]("0190a000-0000-7000-8000-000000000002")
	req := ids.MustParse[ids.MeasureRequestID]("0190a000-0000-7000-8000-000000000003")
	for _, kind := range moderation.RequestKindValues() {
		for _, outcome := range []moderation.RequestState{moderation.RequestAccepted, moderation.RequestRejected} {
			name, params, err := requestDecidedIntent(moderation.MeasureRequestDecided{MeasureID: id, RequestID: req, Kind: kind, Outcome: outcome, StoreID: idfixture.Store(11)})
			p, ok := params.(registry.StoreMeasureRequestDecidedParams)
			if err != nil || name != "store_measure_request_decided" || !ok || p.Outcome != string(outcome) || p.RequestKind != string(kind) {
				t.Errorf("%s/%s：%q %+v %v", kind, outcome, name, params, err)
				continue
			}
			e, _ := registry.Lookup(name)
			raw, _ := json.Marshal(params)
			if key, err := e.IdempotencyKey(raw); err != nil || key != name+":"+req.String() {
				t.Errorf("%s/%s 的冪等鍵 %q（%v）", kind, outcome, key, err)
			}
		}
	}
	if _, _, err := requestDecidedIntent(moderation.MeasureRequestDecided{MeasureID: id, Kind: moderation.RequestKindAppeal, Outcome: moderation.RequestClosed}); err == nil {
		t.Error("CLOSED 不是裁定結果，要回錯誤而不是靜默略過")
	}
}

func TestMeasureRevokedAndEndedSkipTheAcceptedRequestDisposition(t *testing.T) {
	for _, r := range moderation.RevokeReasonValues() {
		if got, want := measureRevokedNotified(moderation.MeasureRevoked{Reason: r}), r != moderation.RevokeAppealAccepted; got != want {
			t.Errorf("撤銷原因 %s：notified=%v", r, got)
		}
	}
	if measureRevokedNotified(moderation.MeasureRevoked{Reason: moderation.RevokeAdminCorrection, ReplacedByMeasureID: ids.MustParse[ids.MeasureID]("0190a000-0000-7000-8000-000000000004")}) {
		t.Error("被新處分取代不是解除，不發措施已撤銷")
	}
	if measureEndedNotified(moderation.MeasureEnded{RequestID: ids.MustParse[ids.MeasureRequestID]("0190a000-0000-7000-8000-000000000003")}) {
		t.Error("接受解除請求的結束不另發")
	}
	if !measureEndedNotified(moderation.MeasureEnded{}) {
		t.Error("管理員直接結束要通知")
	}
}

func TestReportMarkedInsufficientNoticeSplitsBuyerAndStoreReporters(t *testing.T) {
	id := ids.MustParse[ids.ReportID]("0190a000-0000-7000-8000-000000000004")
	for want, got := range map[string][2]uuid.UUID{"report_insufficient": {idfixture.Buyer(7).UUID(), uuid.Nil()}, "store_report_insufficient": {uuid.Nil(), idfixture.Store(7).UUID()}} {
		if name, err := reporterNotice(id, ids.From[ids.BuyerID](got[0]), ids.From[ids.StoreID](got[1]), "report_insufficient", "store_report_insufficient"); err != nil || name != want {
			t.Errorf("%s：%q %v", want, name, err)
		}
	}
}

func TestModerationReportReceivedIntentSplitsBuyerAndStoreReporters(t *testing.T) {
	id := ids.MustParse[ids.ReportID]("0190a000-0000-7000-8000-000000000004")
	if name, _, err := moderationReportReceivedIntent(moderation.ReportReceived{ReportID: id, ReporterBuyerID: idfixture.Buyer(7)}); err != nil || name != "report_received" {
		t.Errorf("買家：%q %v", name, err)
	}
	if name, _, err := moderationReportReceivedIntent(moderation.ReportReceived{ReportID: id, ReporterStoreID: idfixture.Store(7)}); err != nil || name != "store_report_received" {
		t.Errorf("店家：%q %v", name, err)
	}
	for _, e := range []moderation.ReportReceived{{ReportID: id}, {ReportID: id, ReporterBuyerID: idfixture.Buyer(7), ReporterStoreID: idfixture.Store(7)}} {
		if _, _, err := moderationReportReceivedIntent(e); err == nil {
			t.Errorf("檢舉人不是恰好一個要回錯誤：%+v", e)
		}
	}
}

func TestDelegationEndKindSplitsExpiredAndRevoked(t *testing.T) {
	for _, c := range []struct {
		reason delegation.EndReason
		want   string
	}{
		{delegation.EndedByOperator, registry.DelegationEndKindEnded},
		{delegation.OperatorSignedOut, registry.DelegationEndKindEnded},
		{delegation.StoreUnavailable, registry.DelegationEndKindEnded},
		{delegation.EndExpired, registry.DelegationEndKindExpired},
		{delegation.EndIdleExpired, registry.DelegationEndKindExpired},
		{delegation.EndRevoked, registry.DelegationEndKindRevoked},
		{delegation.OperatorDeauthorized, registry.DelegationEndKindRevoked},
		{delegation.StoreAuthorizationRevoke, registry.DelegationEndKindRevoked},
	} {
		if got := delegationEndKind(c.reason); got != c.want {
			t.Errorf("%s 應為 %s，得到 %s", c.reason, c.want, got)
		}
	}
}

func TestAcceptedAppealsAreNotAlsoReportedAsEndedOrRestored(t *testing.T) {
	for name, tt := range map[string]struct {
		event moderation.BuyerMeasureEnded
		want  bool
	}{
		"到期":     {moderation.BuyerMeasureEnded{Cause: moderation.BuyerMeasureExpired}, true},
		"撤銷":     {moderation.BuyerMeasureEnded{Cause: moderation.BuyerMeasureRevokedEnd, Reason: moderation.RevokeAdminCorrection}, true},
		"申覆成立":   {moderation.BuyerMeasureEnded{Cause: moderation.BuyerMeasureRevokedEnd, Reason: moderation.RevokeAppealAccepted}, false},
		"刪帳號":    {moderation.BuyerMeasureEnded{Cause: moderation.BuyerMeasureAccountClosed}, false},
		"解除隱藏":   {moderation.BuyerMeasureEnded{Kind: moderation.BuyerContentTakedown, Cause: moderation.BuyerMeasureRevokedEnd, Reason: moderation.RevokeAdminCorrection}, true},
		"隱藏申覆成立": {moderation.BuyerMeasureEnded{Kind: moderation.BuyerContentTakedown, Cause: moderation.BuyerMeasureRevokedEnd, Reason: moderation.RevokeAppealAccepted}, false},
	} {
		if got := buyerMeasureEndedNotified(tt.event); got != tt.want {
			t.Errorf("%s：%v", name, got)
		}
	}
	for kind, want := range map[contentkind.Kind]string{
		contentkind.Comment: registry.ContentSourceSocial, contentkind.ForumEntry: registry.ContentSourceSocial,
		contentkind.Review: registry.ContentSourceReview, contentkind.ChatMessage: registry.ContentSourceMessage,
	} {
		if got, err := contentSource(kind); err != nil || got != want {
			t.Errorf("%s 的通知來源 %q %v", kind, got, err)
		}
	}
	if _, err := contentSource(contentkind.Post); err == nil {
		t.Error("買家沒有貼文，不得靜默給一個來源")
	}
}

func TestBuyerMeasureEndedCauseIsPartOfTheNoticeKey(t *testing.T) {
	entry, ok := registry.Lookup("buyer_measure_ended")
	if !ok {
		t.Fatal("沒有這個通知種類")
	}
	measure := ids.New[ids.MeasureID](uuid.NewV7)
	key := func(cause string) string {
		raw, err := json.Marshal(registry.BuyerMeasureEndedParams{MeasureID: measure, Kind: registry.BuyerMeasureRestriction, Cause: cause, OccurredAt: time.Now()})
		if err != nil {
			t.Fatal(err)
		}
		k, err := entry.IdempotencyKey(raw)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	if key(registry.BuyerMeasureEndExpired) == key(registry.BuyerMeasureEndRevoked) {
		t.Fatal("先到期、後撤銷是兩則通知")
	}
}
