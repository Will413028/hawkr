//go:build integration

package moderation_test

import (
	"context"
	"testing"
	"time"

	modsharedpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1alpha1"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
)

func (s *adminStack) restrictForCase(ctx context.Context, t *testing.T, w world) *adminpb.Measure {
	t.Helper()
	res, err := s.admin.CreateMeasure(ctx, connect.NewRequest(&adminpb.CreateMeasureRequest{
		Subject: &adminpb.CreateMeasureRequest_BuyerId{BuyerId: rpc.FormatID(w.commentAuthor)}, CaseId: w.commentOpen, Statement: "限制發言",
		Measure: &adminpb.CreateMeasureRequest_Buyer{Buyer: &adminpb.BuyerMeasureSpec{
			Category: commonpb.PolicyCategory_POLICY_CATEGORY_HARASSMENT, Severity: modsharedpb.ViolationSeverity_VIOLATION_SEVERITY_LOW,
			Kind: &adminpb.BuyerMeasureSpec_Restriction{Restriction: &adminpb.BuyerPeriod{Period: &adminpb.BuyerPeriod_UntilLifted{UntilLifted: true}}},
		}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	return res.Msg.GetMeasure()
}

func TestAWrongCaseBoundBuyerRestrictionCanBeRevokedAndTheCaseConcluded(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := startAdminStack(t)
	w := s.world(t)
	m := s.restrictForCase(ctx, t, w)

	got, err := s.admin.GetMeasure(ctx, connect.NewRequest(&adminpb.GetMeasureRequest{Id: m.GetId()}))
	if err != nil {
		t.Fatal(err)
	}
	read := got.Msg.GetMeasure()
	if read.GetBuyerId() != rpc.FormatID(w.commentAuthor) || read.GetStoreId() != "" || !read.GetCanRevoke() || !read.GetCanExtend() || !read.GetCanShorten() ||
		read.GetCanUpdateStatement() || read.GetCanRevokeFindings() || len(read.GetFindings()) != 1 || read.GetFindings()[0].GetStoreId() != "" {
		t.Fatalf("買家措施 = %v", read)
	}

	revoke := func(client func(context.Context, *connect.Request[adminpb.RevokeMeasureRequest]) (*connect.Response[adminpb.RevokeMeasureResponse], error), etag string, findings bool) (*connect.Response[adminpb.RevokeMeasureResponse], error) {
		return client(ctx, connect.NewRequest(&adminpb.RevokeMeasureRequest{
			Id: m.GetId(), Etag: etag, Reason: adminpb.AdminRevokeReason_ADMIN_REVOKE_REASON_ADMIN_CORRECTION, RevokeFindings: findings,
		}))
	}
	if _, err := revoke(s.noRole.RevokeMeasure, m.GetEtag(), false); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("沒有權限 = %v", err)
	}
	if _, err := revoke(s.admin.RevokeMeasure, m.GetEtag()+"9", false); connect.CodeOf(err) != connect.CodeAborted {
		t.Fatalf("版本不符 = %v", err)
	}
	if _, err := revoke(s.admin.RevokeMeasure, m.GetEtag(), true); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("指定 revoke_findings = %v", err)
	}
	res, err := revoke(s.admin.RevokeMeasure, m.GetEtag(), false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Msg.GetMeasure().GetState() != modsharedpb.MeasureState_MEASURE_STATE_REVOKED || res.Msg.GetMeasure().GetCanRevoke() {
		t.Fatalf("撤銷後 = %v", res.Msg.GetMeasure())
	}
	if n := s.count(t, "SELECT count(*) FROM adminaudit.records WHERE target_id = $1 AND action LIKE '%RevokeMeasure'", m.GetId()); n != 1 {
		t.Fatalf("撤銷稽核 = %d", n)
	}

	c, err := s.admin.GetCase(ctx, connect.NewRequest(&adminpb.GetCaseRequest{Id: w.commentOpen}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.admin.DecideCase(ctx, connect.NewRequest(&adminpb.DecideCaseRequest{
		Id: w.commentOpen, Etag: c.Msg.GetCase().GetEtag(), Decision: adminpb.CaseDecision_CASE_DECISION_NO_VIOLATION,
	})); err != nil {
		t.Fatal(err)
	}
}

func TestABuyerRestrictionCanBeRescheduledThroughUpdateMeasure(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := startAdminStack(t)
	w := s.world(t)
	m := s.restrictForCase(ctx, t, w)
	ends := s.now.Add(48 * time.Hour).Truncate(time.Microsecond)
	update := func(etag, statement, path string) (*connect.Response[adminpb.UpdateMeasureResponse], error) {
		return s.admin.UpdateMeasure(ctx, connect.NewRequest(&adminpb.UpdateMeasureRequest{
			Measure:    &adminpb.Measure{Id: m.GetId(), Etag: etag, Statement: statement, EndTime: timestamppb.New(ends)},
			UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{path}},
		}))
	}
	if _, err := update(m.GetEtag(), "改過的理由", "statement"); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("改理由 = %v", err)
	}
	if _, err := update(m.GetEtag()+"9", "", "end_time"); connect.CodeOf(err) != connect.CodeAborted {
		t.Fatalf("版本不符 = %v", err)
	}
	res, err := update(m.GetEtag(), "", "end_time")
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Msg.GetMeasure(); !got.GetEndTime().AsTime().Equal(ends) || got.GetStatement() != "限制發言" || len(got.GetRevisions()) != 2 {
		t.Fatalf("改期後 = %v", got)
	}
}
