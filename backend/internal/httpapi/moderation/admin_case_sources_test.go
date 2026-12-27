package moderation

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1/moderationv1alpha1connect"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func TestSourceCaseAndReportFiltersReachTheModule(t *testing.T) {
	m := &governanceModule{measure: riskMeasureFixture()}
	h := newTestAdmin(t, m)
	caseID, reportID := uuid.NewV7(), uuid.NewV7()
	if _, err := h.ListMeasures(adminCtx(1), connect.NewRequest(&adminpb.ListMeasuresRequest{SourceCaseId: caseID.String(), SourceReportId: reportID.String()})); err != nil {
		t.Fatal(err)
	}
	if in := m.measureList; in.SourceCaseID == nil || *in.SourceCaseID != caseID || in.SourceReportID == nil || *in.SourceReportID != reportID {
		t.Fatalf("in=%+v", in)
	}
	_, err := h.ListMeasures(adminCtx(1), connect.NewRequest(&adminpb.ListMeasuresRequest{SourceCaseId: "not-a-uuid"}))
	wantInvalidArgument(t, err)
	_, err = h.ListMeasures(adminCtx(1), connect.NewRequest(&adminpb.ListMeasuresRequest{SourceReportId: "x"}))
	wantInvalidArgument(t, err)
	scope := rpc.FilterScope(moderationv1alpha1connect.ModerationAdminServiceListMeasuresProcedure, "", "", "MEASURE_STATE_UNSPECIFIED",
		"MEASURE_BASIS_UNSPECIFIED", "MEASURE_REQUEST_STATE_UNSPECIFIED", "MEASURE_REQUEST_KIND_UNSPECIFIED", "false", caseID.String(), "", "")
	token := rpc.TokenFor(scope, &moderation.MeasureCursor{SortAt: governanceNow, ID: uuid.NewV7()})
	if _, err := h.ListMeasures(adminCtx(1), connect.NewRequest(&adminpb.ListMeasuresRequest{PageToken: token, SourceCaseId: caseID.String()})); err != nil {
		t.Fatalf("同一組篩選可以沿用：%v", err)
	}
	_, err = h.ListMeasures(adminCtx(1), connect.NewRequest(&adminpb.ListMeasuresRequest{PageToken: token, SourceCaseId: caseID.String(), SourceReportId: reportID.String()}))
	wantInvalidArgument(t, err)
	_, err = h.ListMeasures(adminCtx(1), connect.NewRequest(&adminpb.ListMeasuresRequest{PageToken: token}))
	wantInvalidArgument(t, err)

	_, err = h.CreateMeasure(adminCtx(1), connect.NewRequest(&adminpb.CreateMeasureRequest{
		Subject: &adminpb.CreateMeasureRequest_StoreId{StoreId: "12"}, Statement: "s", Note: "n", SourceCaseId: "oops",
		Measure: &adminpb.CreateMeasureRequest_Warning{Warning: &adminpb.WarningInput{Violation: &adminpb.ViolationBasis{Finding: &adminpb.NewFinding{
			Category: commonpb.PolicyCategory_POLICY_CATEGORY_FRAUD, Severity: pb.ViolationSeverity_VIOLATION_SEVERITY_LOW,
		}}}},
	}))
	wantInvalidArgument(t, err)
	calls := m.calls
	if _, err := h.CreateMeasure(adminCtx(1), connect.NewRequest(&adminpb.CreateMeasureRequest{
		Subject: &adminpb.CreateMeasureRequest_StoreId{StoreId: "12"}, Statement: "s", Note: "n", SourceCaseId: caseID.String(),
		Measure: &adminpb.CreateMeasureRequest_Warning{Warning: &adminpb.WarningInput{Violation: &adminpb.ViolationBasis{Finding: &adminpb.NewFinding{
			Category: commonpb.PolicyCategory_POLICY_CATEGORY_FRAUD, Severity: pb.ViolationSeverity_VIOLATION_SEVERITY_LOW,
		}}}},
	})); err != nil || m.calls != calls+1 || m.create.SourceCaseID == nil || *m.create.SourceCaseID != caseID {
		t.Fatalf("create=%+v err=%v", m.create, err)
	}
}

func TestCreateMeasureSourceCaseErrorsPointAtSourceCaseIDForEveryKind(t *testing.T) {
	finding := &adminpb.ViolationBasis{Finding: &adminpb.NewFinding{
		Category: commonpb.PolicyCategory_POLICY_CATEGORY_FRAUD, Severity: pb.ViolationSeverity_VIOLATION_SEVERITY_LOW,
	}}
	later := timestamppb.New(governanceNow.Add(7 * 24 * time.Hour))
	withSource := func(req *adminpb.CreateMeasureRequest) *adminpb.CreateMeasureRequest {
		req.Subject = &adminpb.CreateMeasureRequest_StoreId{StoreId: "12"}
		req.Statement, req.Note, req.SourceCaseId = "s", "n", uuid.NewV7().String()
		return req
	}
	for name, req := range map[string]*adminpb.CreateMeasureRequest{
		"警告": withSource(&adminpb.CreateMeasureRequest{Measure: &adminpb.CreateMeasureRequest_Warning{Warning: &adminpb.WarningInput{Violation: finding}}}),
		"依據認定的停權": withSource(&adminpb.CreateMeasureRequest{Measure: &adminpb.CreateMeasureRequest_Suspension{Suspension: &adminpb.SuspensionInput{
			Basis: &adminpb.SuspensionInput_Violation{Violation: finding}, EndTime: later,
		}}}),
		"風險停權": withSource(&adminpb.CreateMeasureRequest{Measure: &adminpb.CreateMeasureRequest_Suspension{Suspension: &adminpb.SuspensionInput{
			Basis: &adminpb.SuspensionInput_Risk{Risk: &adminpb.RiskBasis{Ground: pb.RiskGround_RISK_GROUND_FOOD_SAFETY}}, ReviewBy: later,
		}}}),
		"終止合作": withSource(&adminpb.CreateMeasureRequest{Measure: &adminpb.CreateMeasureRequest_Termination{Termination: &adminpb.TerminationInput{
			Ground: pb.TerminationGround_TERMINATION_GROUND_FOOD_SAFETY_INCIDENT,
		}}}),
	} {
		m := &governanceModule{measure: riskMeasureFixture(), createErr: apperr.DeveloperOnly(apperr.KindInvalidInput, "case not found").On("SourceCaseID")}
		h := newTestAdmin(t, m)
		var logs strings.Builder
		call := rpc.NewInterceptor(slog.New(slog.NewTextHandler(&logs, nil))).WrapUnary(func(ctx context.Context, _ connect.AnyRequest) (connect.AnyResponse, error) {
			return h.CreateMeasure(ctx, connect.NewRequest(req))
		})
		_, err := call(adminCtx(1), fakeRequest{procedure: moderationv1alpha1connect.ModerationAdminServiceCreateMeasureProcedure})
		if m.calls != 1 || connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s：calls=%d code=%v err=%v", name, m.calls, connect.CodeOf(err), err)
			continue
		}
		if got := reportErrFields(t, err); !slices.Equal(got, []string{"source_case_id"}) {
			t.Errorf("%s：BadRequest 的欄位 %v，要 [source_case_id]", name, got)
		}
		if strings.Contains(logs.String(), "欄位沒有附給 client") {
			t.Errorf("%s：欄位沒有對應到請求的路徑：%s", name, logs.String())
		}
	}
}
