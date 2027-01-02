package moderation

import (
	"context"
	"slices"
	"testing"
	"uuid"

	"connectrpc.com/connect"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1"
	modpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestEveryLiftEntryPassesTheReasonAndTheSeenSamples(t *testing.T) {
	m := &governanceModule{measure: riskMeasureFixture()}
	h := newTestAdmin(t, m)
	sample := ids.New[ids.BankEntryID](uuid.New)
	sent := &adminpb.LiftCorrection{Reason: adminpb.LiftReason_LIFT_REASON_WRONG_SAMPLE, SeenSampleIds: []string{sample.String()}}
	id := m.measure.ID.String()
	_, _ = h.RevokeMeasure(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.RevokeMeasureRequest{Id: id, Etag: "3", Reason: adminpb.AdminRevokeReason_ADMIN_REVOKE_REASON_ADMIN_CORRECTION, Correction: sent}))
	_, _ = h.DecideAppeal(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.DecideAppealRequest{RequestId: id, Decision: modpb.MeasureRequestState_MEASURE_REQUEST_STATE_ACCEPTED, Etag: "3", Correction: sent}))
	_, _ = h.ResolveMatchReview(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ResolveMatchReviewRequest{Id: id, Etag: "3", Correction: sent}))
	for name, got := range map[string]moderation.CorrectionInput{"撤銷": m.revoke.Correction, "申覆": m.decide.Correction, "待審": m.resolveMatch.Correction} {
		if got.Reason != moderation.CorrectionWrongSample || !slices.Equal(got.SeenSampleIDs, []ids.BankEntryID{sample}) {
			t.Errorf("%s：correction = %+v", name, got)
		}
	}
}

type samplesChangedSanctions struct{ *governanceModule }

func samplesChangedError() error {
	return apperr.DeveloperOnly(apperr.KindVersionConflict, "samples changed").On("Correction.SeenSampleIDs")
}

func (samplesChangedSanctions) RevokeMeasure(context.Context, moderation.RevokeMeasureInput) (moderation.Measure, error) {
	return moderation.Measure{}, samplesChangedError()
}

func (samplesChangedSanctions) DecideAppeal(context.Context, moderation.DecideAppealInput) (moderation.DecideAppealResult, error) {
	return moderation.DecideAppealResult{}, samplesChangedError()
}

func (samplesChangedSanctions) ResolveMatchReview(context.Context, moderation.ResolveMatchReviewInput) (moderation.ResolveMatchReviewResult, error) {
	return moderation.ResolveMatchReviewResult{}, samplesChangedError()
}

func TestAChangedSampleListReachesTheClientAsTheSeenSampleIDsField(t *testing.T) {
	m := &governanceModule{measure: riskMeasureFixture()}
	h := newTestAdmin(t, samplesChangedSanctions{m})
	id := m.measure.ID.String()
	_, revoke := h.RevokeMeasure(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.RevokeMeasureRequest{Id: id, Etag: "3", Reason: adminpb.AdminRevokeReason_ADMIN_REVOKE_REASON_ADMIN_CORRECTION}))
	_, appeal := h.DecideAppeal(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.DecideAppealRequest{RequestId: id, Etag: "3", Decision: modpb.MeasureRequestState_MEASURE_REQUEST_STATE_ACCEPTED}))
	_, review := h.ResolveMatchReview(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ResolveMatchReviewRequest{Id: id, Etag: "3"}))
	for name, err := range map[string]error{"撤銷": revoke, "申覆": appeal, "待審": review} {
		ce := rpc.ConnectError(t.Context(), err)
		if got := reportErrFields(t, ce); !slices.Equal(got, []string{"correction.seen_sample_ids"}) {
			t.Errorf("%s：fields = %v err = %v", name, got, err)
		}
	}
}
