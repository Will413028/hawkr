package moderation

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	modsharedpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1/moderationv1connect"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestCreateMeasurePassesTheCaseID(t *testing.T) {
	m := &governanceModule{measure: riskMeasureFixture()}
	h := newTestAdmin(t, m)
	caseID := ids.New[ids.CaseID](uuid.NewV7)
	request := func(raw string) *connect.Request[adminpb.CreateMeasureRequest] {
		return connect.NewRequest(&adminpb.CreateMeasureRequest{
			Subject: &adminpb.CreateMeasureRequest_StoreId{StoreId: idfixture.Store(12).String()}, Statement: "s", Note: "n", CaseId: raw,
			Measure: &adminpb.CreateMeasureRequest_Warning{Warning: &adminpb.WarningInput{Violation: &adminpb.ViolationBasis{Finding: &adminpb.NewFinding{
				Category: commonpb.PolicyCategory_POLICY_CATEGORY_FRAUD, Severity: modsharedpb.ViolationSeverity_VIOLATION_SEVERITY_LOW,
			}}}},
		})
	}
	_, err := h.CreateMeasure(adminCtx(idfixture.Admin(1)), request("oops"))
	wantInvalidArgument(t, err)
	calls := m.calls
	if _, err := h.CreateMeasure(adminCtx(idfixture.Admin(1)), request(caseID.String())); err != nil || m.calls != calls+1 || m.create.CaseID == nil || *m.create.CaseID != caseID {
		t.Fatalf("create=%+v err=%v", m.create, err)
	}
}

func TestCreateMeasureCaseErrorsPointAtCaseIDForEveryKind(t *testing.T) {
	finding := &adminpb.ViolationBasis{Finding: &adminpb.NewFinding{
		Category: commonpb.PolicyCategory_POLICY_CATEGORY_FRAUD, Severity: modsharedpb.ViolationSeverity_VIOLATION_SEVERITY_LOW,
	}}
	later := timestamppb.New(governanceNow.Add(7 * 24 * time.Hour))
	withCase := func(req *adminpb.CreateMeasureRequest) *adminpb.CreateMeasureRequest {
		req.Subject = &adminpb.CreateMeasureRequest_StoreId{StoreId: idfixture.Store(12).String()}
		req.Statement, req.Note, req.CaseId = "s", "n", uuid.NewV7().String()
		return req
	}
	for name, req := range map[string]*adminpb.CreateMeasureRequest{
		"警告": withCase(&adminpb.CreateMeasureRequest{Measure: &adminpb.CreateMeasureRequest_Warning{Warning: &adminpb.WarningInput{Violation: finding}}}),
		"依據認定的停權": withCase(&adminpb.CreateMeasureRequest{Measure: &adminpb.CreateMeasureRequest_Suspension{Suspension: &adminpb.SuspensionInput{
			Basis: &adminpb.SuspensionInput_Violation{Violation: finding}, EndTime: later,
		}}}),
		"風險停權": withCase(&adminpb.CreateMeasureRequest{Measure: &adminpb.CreateMeasureRequest_Suspension{Suspension: &adminpb.SuspensionInput{
			Basis: &adminpb.SuspensionInput_Risk{Risk: &adminpb.RiskBasis{Ground: modsharedpb.RiskGround_RISK_GROUND_FOOD_SAFETY}}, ReviewBy: later,
		}}}),
		"終止合作": withCase(&adminpb.CreateMeasureRequest{Measure: &adminpb.CreateMeasureRequest_Termination{Termination: &adminpb.TerminationInput{
			Ground: modsharedpb.TerminationGround_TERMINATION_GROUND_FOOD_SAFETY_INCIDENT,
		}}}),
	} {
		m := &governanceModule{measure: riskMeasureFixture(), createErr: apperr.DeveloperOnly(apperr.KindInvalidInput, "case not found").On("CaseID")}
		h := newTestAdmin(t, m)
		var logs strings.Builder
		call := rpc.NewInterceptor(slog.New(slog.NewTextHandler(&logs, nil))).WrapUnary(func(ctx context.Context, _ connect.AnyRequest) (connect.AnyResponse, error) {
			return h.CreateMeasure(ctx, connect.NewRequest(req))
		})
		_, err := call(adminCtx(idfixture.Admin(1)), fakeRequest{procedure: moderationv1connect.ModerationAdminServiceCreateMeasureProcedure})
		if m.calls != 1 || connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s：calls=%d code=%v err=%v", name, m.calls, connect.CodeOf(err), err)
			continue
		}
		if got := reportErrFields(t, err); !slices.Equal(got, []string{"case_id"}) {
			t.Errorf("%s：BadRequest 的欄位 %v，要 [case_id]", name, got)
		}
		if strings.Contains(logs.String(), "rpc.field_unmapped") {
			t.Errorf("%s：欄位沒有對應到請求的路徑：%s", name, logs.String())
		}
	}
}
