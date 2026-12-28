package moderation

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	modsharedpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1alpha1"

	"connectrpc.com/connect"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1/moderationv1alpha1connect"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	socialpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
)

type summaryCatalog struct {
	CatalogEvidence
	titles map[uuid.UUID]string
	asked  [][]uuid.UUID
}

func (f *summaryCatalog) EvidenceSnapshotsByIDs(_ context.Context, ids []uuid.UUID) ([]catalog.EvidenceSnapshot, error) {
	f.asked = append(f.asked, ids)
	var out []catalog.EvidenceSnapshot
	for _, id := range ids {
		if title, ok := f.titles[id]; ok {
			out = append(out, catalog.EvidenceSnapshot{ID: id, Content: catalog.EvidenceSnapshotContent{Title: title}})
		}
	}
	return out, nil
}

type summarySocial struct{ asked [][]uuid.UUID }

func (f *summarySocial) EvidenceSnapshotsByIDs(_ context.Context, ids []uuid.UUID) ([]social.EvidenceSnapshot, error) {
	f.asked = append(f.asked, ids)
	return nil, nil
}

func TestCaseSummariesAreReadOncePerOwnerAndStayEmptyWhenTheSnapshotIsGone(t *testing.T) {
	long, short, purged, post, wordless := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	products := &summaryCatalog{titles: map[uuid.UUID]string{long: strings.Repeat("長", 101), short: "某某保健食品", wordless: ""}}
	posts := &summarySocial{}
	h := &Admin{owners: EvidenceOwners{Catalog: products, Social: posts}}
	cases := []moderation.Case{
		{EvidenceOwnerKind: "CATALOG", EvidenceSnapshotID: long},
		{EvidenceOwnerKind: "CATALOG", EvidenceSnapshotID: short},
		{EvidenceOwnerKind: "CATALOG", EvidenceSnapshotID: purged},
		{EvidenceOwnerKind: "SOCIAL", EvidenceSnapshotID: post},
		{},
		{EvidenceOwnerKind: "CATALOG", EvidenceSnapshotID: wordless},
	}
	got, err := h.presentCases(context.Background(), cases)
	if err != nil {
		t.Fatal(err)
	}
	var summaries []string
	for _, c := range got {
		summaries = append(summaries, c.GetTargetSummary())
	}
	if want := []string{strings.Repeat("長", 100) + "…", "某某保健食品", "", "", "", ""}; !slices.Equal(summaries, want) {
		t.Fatalf("摘要 = %q", summaries)
	}
	var cleared []bool
	for _, c := range got {
		cleared = append(cleared, c.GetTargetSnapshotCleared())
	}
	if want := []bool{false, false, true, true, false, false}; !slices.Equal(cleared, want) {
		t.Fatalf("快照已清除 = %v", cleared)
	}
	if len(products.asked) != 1 || len(products.asked[0]) != 4 || len(posts.asked) != 1 {
		t.Fatalf("每個擁有者只查一次：%v %v", products.asked, posts.asked)
	}
}

func TestReportListEntriesCarryNoReporter(t *testing.T) {
	fields := (&adminpb.ReportListEntry{}).ProtoReflect().Descriptor().Fields()
	var got []string
	for i := range fields.Len() {
		got = append(got, string(fields.Get(i).Name()))
	}
	want := []string{"id", "case_id", "target", "target_summary", "categories", "mark", "outcome", "create_time", "target_snapshot_cleared"}
	if !slices.Equal(got, want) {
		t.Fatalf("單筆檢舉清單的欄位 = %v", got)
	}
}

func TestAHideAppealWaitingForDecisionCanBeDecided(t *testing.T) {
	findings := findingsPB([]moderation.CaseFinding{
		{Appeal: &moderation.MeasureRequest{State: moderation.RequestPending}},
		{Appeal: &moderation.MeasureRequest{State: moderation.RequestRejected}},
		{},
	})
	if !findings[0].GetCanDecideAppeal() || findings[1].GetCanDecideAppeal() || findings[2].GetCanDecideAppeal() {
		t.Fatalf("can_decide_appeal = %v", findings)
	}
}

func TestListCasesPageTokensDoNotCrossCategoryOrSeverityFilters(t *testing.T) {
	f := &fakeCases{page: moderation.CasePage{Next: &moderation.CaseCursor{At: time.Date(2026, 11, 1, 3, 0, 0, 0, time.UTC), ID: uuid.New()}}}
	c := newAdminEnv(t, f)
	first, err := c.ListCases(context.Background(), connect.NewRequest(&adminpb.ListCasesRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	for name, req := range map[string]*adminpb.ListCasesRequest{
		"類別":  {Categories: []commonpb.PolicyCategory{commonpb.PolicyCategory_POLICY_CATEGORY_SPAM}},
		"嚴重度": {Severities: []modsharedpb.ViolationSeverity{modsharedpb.ViolationSeverity_VIOLATION_SEVERITY_LOW}},
	} {
		req.PageToken = first.Msg.GetNextPageToken()
		if _, err := c.ListCases(context.Background(), connect.NewRequest(req)); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s：換篩選沿用 page_token = %v", name, err)
		}
	}
}

func TestGetCaseCarriesTheAccountOfABuyerSubjectOnly(t *testing.T) {
	for name, tc := range map[string]struct {
		subject, account int64
		want             string
		looked           int
	}{
		"買家案件":     {5, 77, "77", 1},
		"買家對不到帳號":  {5, 0, "", 1},
		"店家案件沒有買家": {0, 77, "", 0},
	} {
		f := &fakeCases{accountID: tc.account, detail: moderation.CaseDetail{Case: moderation.Case{ID: uuid.New(), SubjectBuyerID: tc.subject}}}
		got, err := newAdminEnv(t, f).GetCase(context.Background(), connect.NewRequest(&adminpb.GetCaseRequest{Id: f.detail.Case.ID.String()}))
		if err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		if got.Msg.GetCase().GetAccountId() != tc.want || f.calls["LiveBuyerAccountID"] != tc.looked {
			t.Errorf("%s = %q，查了 %d 次", name, got.Msg.GetCase().GetAccountId(), f.calls["LiveBuyerAccountID"])
		}
	}
}

func TestListMeasuresPassesTheSubjectKindAndBindsItToThePageToken(t *testing.T) {
	m := &governanceModule{}
	h := newTestAdmin(t, m)
	list := func(req *adminpb.ListMeasuresRequest) error {
		_, err := h.ListMeasures(adminCtx(1), connect.NewRequest(req))
		return err
	}
	for kind, want := range map[socialpb.ActorKind]moderation.MeasureSubjectKind{
		socialpb.ActorKind_ACTOR_KIND_STORE: moderation.SubjectStore,
		socialpb.ActorKind_ACTOR_KIND_BUYER: moderation.SubjectBuyer,
	} {
		if err := list(&adminpb.ListMeasuresRequest{AccountId: "3", SubjectKind: kind}); err != nil {
			t.Fatal(err)
		}
		if got := m.measureList.SubjectKind; got == nil || *got != want || m.measureList.AccountID != 3 {
			t.Fatalf("%v = %+v", kind, m.measureList)
		}
	}
	if err := list(&adminpb.ListMeasuresRequest{}); err != nil || m.measureList.SubjectKind != nil {
		t.Fatalf("不設是全部：%+v, %v", m.measureList, err)
	}
	scope := func(kind socialpb.ActorKind) string {
		return rpc.FilterScope(moderationv1alpha1connect.ModerationAdminServiceListMeasuresProcedure, "", "", "MEASURE_STATE_UNSPECIFIED",
			"MEASURE_BASIS_UNSPECIFIED", "MEASURE_REQUEST_STATE_UNSPECIFIED", "MEASURE_REQUEST_KIND_UNSPECIFIED", "false", "", "", kind.String())
	}
	token := rpc.TokenFor(scope(socialpb.ActorKind_ACTOR_KIND_STORE), &moderation.MeasureCursor{SortAt: governanceNow, ID: uuid.New()})
	if err := list(&adminpb.ListMeasuresRequest{PageToken: token, SubjectKind: socialpb.ActorKind_ACTOR_KIND_STORE}); err != nil {
		t.Fatal(err)
	}
	wantInvalidArgument(t, list(&adminpb.ListMeasuresRequest{PageToken: token, SubjectKind: socialpb.ActorKind_ACTOR_KIND_BUYER}))
}
