//go:build integration

package moderation_test

import (
	"slices"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"

	identitypb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/identity/v1alpha1"
	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	sellerpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/shippingfixture"
)

func (s *adminStack) summaries(t *testing.T) map[string]string {
	t.Helper()
	res, err := s.admin.ListCases(t.Context(), connect.NewRequest(&adminpb.ListCasesRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, c := range res.Msg.GetCases() {
		out[c.GetId()] = c.GetTargetSummary()
	}
	return out
}

func TestTargetSummariesStayFrozenAfterTheContentChangesOrIsDeleted(t *testing.T) {
	t.Parallel()
	s := startAdminStack(t)
	w := s.world(t)
	ctx := t.Context()
	want := s.summaries(t)
	if want[w.postOpen] != "第一篇" || want[w.postClosed] != "第二篇" || want[w.commentOpen] != "留言" {
		t.Fatalf("摘要 = %v", want)
	}
	post, err := s.admin.GetCase(ctx, connect.NewRequest(&adminpb.GetCaseRequest{Id: w.postOpen}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Conn(ctx).Exec(ctx, "UPDATE social.posts SET body = '改過的內容', version = version + 1 WHERE id = $1", post.Msg.GetCase().GetTarget().GetId()); err != nil {
		t.Fatal(err)
	}
	comment, err := s.admin.GetCase(ctx, connect.NewRequest(&adminpb.GetCaseRequest{Id: w.commentOpen}))
	if err != nil {
		t.Fatal(err)
	}
	commentID, err := uuid.Parse(comment.Msg.GetCase().GetTarget().GetId())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.social.DeleteComment(ctx, social.Caller{BuyerID: w.commentAuthor}, commentID, 0); err != nil {
		t.Fatal(err)
	}
	got := s.summaries(t)
	for id, summary := range want {
		if got[id] != summary {
			t.Errorf("案件 %s 的摘要 = %q，期望 %q", id, got[id], summary)
		}
	}
}

func TestTheNewAdminReadsThroughTheConnectEntry(t *testing.T) {
	t.Parallel()
	s := startAdminStack(t)
	w := s.world(t)
	ctx := t.Context()

	reports, err := s.admin.ListReports(ctx, connect.NewRequest(&adminpb.ListReportsRequest{CaseState: adminpb.CaseState_CASE_STATE_OPEN, PageSize: 1}))
	if err != nil {
		t.Fatal(err)
	}
	if len(reports.Msg.GetReports()) != 1 || reports.Msg.GetNextPageToken() == "" || reports.Msg.GetReports()[0].GetTargetSummary() == "" || len(reports.Msg.GetReports()[0].GetCategories()) != 1 {
		t.Fatalf("單筆檢舉 = %v", reports.Msg)
	}

	got, err := s.admin.GetCase(ctx, connect.NewRequest(&adminpb.GetCaseRequest{Id: w.commentOpen}))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Msg.GetCase().GetCanCreateMeasure() || len(got.Msg.GetCase().GetCreatableMeasureKinds()) != 3 {
		t.Fatalf("案件 = %v", got.Msg.GetCase())
	}

	buyerID := got.Msg.GetCase().GetBuyerId()
	var accountID int64
	if err := s.db.Conn(ctx).QueryRow(ctx, "SELECT account_id FROM buyer.buyers WHERE buyer_id = $1", w.commentAuthor).Scan(&accountID); err != nil {
		t.Fatal(err)
	}
	post, err := s.admin.GetCase(ctx, connect.NewRequest(&adminpb.GetCaseRequest{Id: w.postOpen}))
	if err != nil {
		t.Fatal(err)
	}
	if got.Msg.GetCase().GetAccountId() != rpc.FormatID(accountID) || post.Msg.GetCase().GetAccountId() != "" {
		t.Fatalf("案件的買家帳號 = %q、店家案件 = %q", got.Msg.GetCase().GetAccountId(), post.Msg.GetCase().GetAccountId())
	}
	created, err := s.admin.CreateMeasure(ctx, connect.NewRequest(&adminpb.CreateMeasureRequest{
		Subject: &adminpb.CreateMeasureRequest_BuyerId{BuyerId: buyerID}, Statement: "限制發言",
		Measure: &adminpb.CreateMeasureRequest_Buyer{Buyer: &adminpb.BuyerMeasureSpec{
			Category: commonpb.PolicyCategory_POLICY_CATEGORY_SPAM, Severity: sellerpb.ViolationSeverity_VIOLATION_SEVERITY_LOW,
			Kind: &adminpb.BuyerMeasureSpec_Restriction{Restriction: &adminpb.BuyerPeriod{Period: &adminpb.BuyerPeriod_UntilLifted{UntilLifted: true}}},
		}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	enforced, err := s.admin.ListEnforcedBuyers(ctx, connect.NewRequest(&adminpb.ListEnforcedBuyersRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if enforced.Msg.GetTotalCount() != 1 || len(enforced.Msg.GetBuyers()) != 1 {
		t.Fatalf("受限中 = %v", enforced.Msg)
	}
	row := enforced.Msg.GetBuyers()[0]
	if row.GetBuyerId() != buyerID || row.GetAccountId() == "" || len(row.GetMeasures()) != 1 || row.GetMeasures()[0].GetMeasureId() != created.Msg.GetMeasure().GetId() {
		t.Fatalf("受限中的列 = %v", row)
	}
	list, err := s.admin.ListMeasures(ctx, connect.NewRequest(&adminpb.ListMeasuresRequest{BuyerId: buyerID}))
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Msg.GetMeasures()) != 1 || list.Msg.GetMeasures()[0].GetPeriod().GetStartTime() == nil || list.Msg.GetMeasures()[0].GetStoreId() != "" || !list.Msg.GetMeasures()[0].GetCanRevoke() {
		t.Fatalf("買家措施 = %v", list.Msg)
	}
	if v := list.Msg.GetMeasures()[0].GetFindings(); len(v) != 1 || v[0].GetStoreId() != "" {
		t.Fatalf("買家認定沒有店家 = %v", v)
	}
}

func TestGetAccountOffersTheMeasureKindsThatCreateMeasureAccepts(t *testing.T) {
	t.Parallel()
	s := startAdminStack(t)
	ctx := t.Context()
	account := func(buyerID int64) (int64, string) {
		var id int64
		if err := s.db.Conn(ctx).QueryRow(ctx, "SELECT account_id FROM buyer.buyers WHERE buyer_id = $1", buyerID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id, rpc.FormatID(id)
	}
	kinds := func(accountID string) []adminpb.MeasureKind {
		res, err := s.accounts.GetAccount(ctx, connect.NewRequest(&identitypb.GetAccountRequest{AccountId: accountID}))
		if err != nil {
			t.Fatal(err)
		}
		return res.Msg.GetCreatableMeasureKinds()
	}
	suspend := func(buyerID int64) error {
		_, err := s.admin.CreateMeasure(ctx, connect.NewRequest(&adminpb.CreateMeasureRequest{
			Subject: &adminpb.CreateMeasureRequest_BuyerId{BuyerId: rpc.FormatID(buyerID)}, Statement: "停權",
			Measure: &adminpb.CreateMeasureRequest_Buyer{Buyer: &adminpb.BuyerMeasureSpec{
				Category: commonpb.PolicyCategory_POLICY_CATEGORY_SPAM, Severity: sellerpb.ViolationSeverity_VIOLATION_SEVERITY_LOW,
				Kind: &adminpb.BuyerMeasureSpec_Suspension{Suspension: &adminpb.BuyerPeriod{Period: &adminpb.BuyerPeriod_UntilLifted{UntilLifted: true}}},
			}},
		}))
		return err
	}
	all := []adminpb.MeasureKind{adminpb.MeasureKind_MEASURE_KIND_WARNING, adminpb.MeasureKind_MEASURE_KIND_BUYER_RESTRICTION, adminpb.MeasureKind_MEASURE_KIND_ACCOUNT_SUSPENSION}

	plain, owner := s.newBuyer(t), s.newBuyer(t)
	_, plainAccount := account(plain)
	ownerAccountID, ownerAccount := account(owner)
	now := time.Now()
	if _, err := sellerfixture.ExposableStore(ctx, s.db, ownerAccountID, now, shippingfixture.DefaultProfile(s.db, func() time.Time { return now })); err != nil {
		t.Fatal(err)
	}
	if got := kinds(plainAccount); !slices.Equal(got, all) {
		t.Fatalf("沒有店 = %v", got)
	}
	if got := kinds(ownerAccount); !slices.Equal(got, all[:2]) {
		t.Fatalf("有店 = %v", got)
	}
	if err := suspend(owner); err == nil {
		t.Fatal("有店的帳號停權應被拒")
	}
	if err := suspend(plain); err != nil {
		t.Fatal(err)
	}
	if got := kinds(plainAccount); !slices.Equal(got, all) {
		t.Fatalf("停權中 = %v", got)
	}
	if err := suspend(plain); err != nil {
		t.Fatalf("停權中可以再停權：%v", err)
	}
}

func TestAClearedSnapshotIsToldApartFromContentWithoutText(t *testing.T) {
	t.Parallel()
	s := startAdminStack(t)
	w := s.world(t)
	ctx := t.Context()
	open, err := s.admin.GetCase(ctx, connect.NewRequest(&adminpb.GetCaseRequest{Id: w.postOpen}))
	if err != nil {
		t.Fatal(err)
	}
	postID := open.Msg.GetCase().GetTarget().GetId()
	check := func(what string, cleared bool) {
		t.Helper()
		got, err := s.admin.GetCase(ctx, connect.NewRequest(&adminpb.GetCaseRequest{Id: w.postOpen}))
		if err != nil {
			t.Fatal(err)
		}
		cases, err := s.admin.ListCases(ctx, connect.NewRequest(&adminpb.ListCasesRequest{}))
		if err != nil {
			t.Fatal(err)
		}
		reports, err := s.admin.ListReports(ctx, connect.NewRequest(&adminpb.ListReportsRequest{}))
		if err != nil {
			t.Fatal(err)
		}
		seen := 0
		verify := func(summary string, flag bool) {
			seen++
			if summary != "" || flag != cleared {
				t.Errorf("%s：摘要 = %q、已清除 = %v", what, summary, flag)
			}
		}
		verify(got.Msg.GetCase().GetTargetSummary(), got.Msg.GetCase().GetTargetSnapshotCleared())
		for _, c := range cases.Msg.GetCases() {
			if c.GetId() == w.postOpen {
				verify(c.GetTargetSummary(), c.GetTargetSnapshotCleared())
			}
		}
		for _, r := range reports.Msg.GetReports() {
			if r.GetCaseId() == w.postOpen {
				verify(r.GetTargetSummary(), r.GetTargetSnapshotCleared())
			}
		}
		if seen != 3 {
			t.Fatalf("%s：看到 %d 處", what, seen)
		}
	}
	if _, err := s.db.Conn(ctx).Exec(ctx, "UPDATE social.evidence_snapshots SET content = jsonb_set(content, '{body}', '\"\"') WHERE content_id = $1", postID); err != nil {
		t.Fatal(err)
	}
	check("沒有文字", false)
	if _, err := s.db.Conn(ctx).Exec(ctx, "DELETE FROM social.evidence_snapshots WHERE content_id = $1", postID); err != nil {
		t.Fatal(err)
	}
	check("快照已清除", true)
}
