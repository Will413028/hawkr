package measurepb

import (
	"strconv"
	"uuid"

	"google.golang.org/protobuf/types/known/timestamppb"

	modpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	modsharedpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
)

func toRevision(r moderation.MeasureRevision) *modpb.MeasureRevision {
	out := &modpb.MeasureRevision{
		Revision: r.Revision, Statement: r.Statement, Author: ToMeasureActor(r.Author), CreateTime: timestamppb.New(r.CreatedAt),
	}
	if r.EndsAt != nil {
		out.EndTime = timestamppb.New(*r.EndsAt)
	}
	return out
}

func ToMeasureActor(actor moderation.MeasureActor) *modpb.MeasureActor {
	if actor.AdminID != nil {
		return &modpb.MeasureActor{Actor: &modpb.MeasureActor_AdminId{AdminId: rpc.FormatID(*actor.AdminID)}}
	}
	if actor.SystemCause != nil {
		return &modpb.MeasureActor{Actor: &modpb.MeasureActor_SystemCause{SystemCause: rpc.EnumToProto[modpb.MeasureSystemCause](*actor.SystemCause)}}
	}
	return nil
}

func toActionUnavailabilities(m moderation.Measure, action moderation.MeasureAction) []*modpb.MeasureActionUnavailability {
	var out []*modpb.MeasureActionUnavailability
	for _, r := range m.ActionUnavailableReasons(action) {
		out = append(out, &modpb.MeasureActionUnavailability{
			Reason:  rpc.EnumToProto[modpb.MeasureActionUnavailableReason](r),
			Message: rpc.LocalizedMessage(moderation.ActionUnavailableText(r, action)),
		})
	}
	return out
}

func ToAdminMeasure(m moderation.Measure) *modpb.Measure {
	out := &modpb.Measure{
		Id: m.ID.String(), AccountId: rpc.FormatID(m.AccountID),
		Kind: rpc.EnumToProto[modpb.MeasureKind](m.Kind), Basis: rpc.EnumToProto[modsharedpb.MeasureBasis](m.Basis),
		Statement: m.Statement, State: rpc.EnumToProto[modsharedpb.MeasureState](m.State),
		Creator:    ToMeasureActor(m.Creator),
		CreateTime: timestamppb.New(m.CreatedAt), UpdateTime: timestamppb.New(m.UpdatedAt),
		Etag: rpc.Etag(m.Version), CurrentRevision: m.CurrentRevision,
		CanUpdateStatement: m.CanUpdateStatement(), CanExtend: m.CanExtend(), CanShorten: m.CanShorten(), CanEnd: m.CanEnd(),
		CanRevoke: m.CanRevoke(), CanScheduleReview: m.CanScheduleReview(), CanDecideAppeal: m.CanDecideAppeal(),
		CanDecideRemediation: m.CanDecideRemediation(), CanRevokeFindings: m.CanRevokeFindings(), StoreName: m.StoreName,
		LiftReasonRequired:              liftReasonRequired(m),
		UpdateStatementUnavailabilities: toActionUnavailabilities(m, moderation.MeasureActionUpdateStatement),
		ExtendUnavailabilities:          toActionUnavailabilities(m, moderation.MeasureActionExtend),
		EndUnavailabilities:             toActionUnavailabilities(m, moderation.MeasureActionEnd),
		ShortenUnavailabilities:         toActionUnavailabilities(m, moderation.MeasureActionShorten),
		RevokeUnavailabilities:          toActionUnavailabilities(m, moderation.MeasureActionRevoke),
	}
	if m.BuyerID > 0 {
		out.BuyerId = rpc.FormatID(m.BuyerID)
	} else {
		out.StoreId = rpc.FormatID(m.StoreID)
	}
	if m.RiskGround != nil {
		out.RiskGround = rpc.EnumToProto[modsharedpb.RiskGround](*m.RiskGround)
	}
	if m.EndsAt != nil {
		out.EndTime = timestamppb.New(*m.EndsAt)
	}
	if m.ReviewBy != nil {
		out.ReviewBy = timestamppb.New(*m.ReviewBy)
	}
	out.ReviewDeadline = rpc.ToDeadline(m.ReviewDeadline)
	if m.RevokedReason != nil {
		out.RevokeReason = rpc.EnumToProto[modsharedpb.RevokeReason](*m.RevokedReason)
	}
	if m.RevokedAt != nil {
		out.RevokeTime = timestamppb.New(*m.RevokedAt)
		out.RevokedBy = ToMeasureActor(m.RevokedBy)
	}
	if m.RevokedCascadeFromMeasureID != nil {
		out.RevokedCascadeFromMeasureId = m.RevokedCascadeFromMeasureID.String()
	}
	if m.Kind.Restrictive() || m.Kind == moderation.MeasureBuyerRestriction || m.Kind == moderation.MeasureAccountSuspension {
		out.Period = &modsharedpb.MeasurePeriod{StartTime: timestamppb.New(m.StartsAt)}
		if m.EndsAt != nil {
			out.Period.EndTime = timestamppb.New(*m.EndsAt)
		}
	}
	out.CancelUnshippedOrders = m.CancelUnshippedOrders
	if m.TerminationGround != nil {
		out.TerminationGround = rpc.EnumToProto[modsharedpb.TerminationGround](*m.TerminationGround)
	}
	if m.Derivation != nil && *m.Derivation == moderation.MeasureDerivationLinkedAccount && m.DerivedFromMeasureID != nil {
		out.SourceMeasureId = m.DerivedFromMeasureID.String()
	}
	out.AppealDeadlineTime = timestamppb.New(m.AppealDeadline())
	for _, l := range m.LinkedAccounts {
		out.LinkedAccounts = append(out.LinkedAccounts, toLinkedAccount(l))
	}
	for _, f := range m.Findings {
		out.Findings = append(out.Findings, ToAdminViolation(f))
	}
	for _, c := range m.Contents {
		out.Contents = append(out.Contents, ContentRef(c))
	}
	for _, r := range m.Revisions {
		out.Revisions = append(out.Revisions, toRevision(r))
	}
	for _, r := range m.EffectiveRequests() {
		out.Requests = append(out.Requests, ToAdminRequest(r))
	}
	if next := m.NextRemediationTime(); next != nil {
		out.NextRemediationTime = timestamppb.New(*next)
	}
	return out
}

func ToTerminationOption(e moderation.TerminationEffect) *modpb.TerminationOption {
	out := &modpb.TerminationOption{
		Ground:               rpc.EnumToProto[modsharedpb.TerminationGround](e.Ground),
		Explanation:          rpc.LocalizedMessage(e.Message()),
		ViolationRequirement: rpc.EnumToProto[modpb.TerminationViolationRequirement](e.Ground.ViolationRequirement()),

		CancelUnshippedOrdersDefault: moderation.TerminationBasis{Ground: e.Ground}.CancelsUnshippedOrders(false),
	}
	if e.EffectiveAt != nil {
		out.EffectiveTime = timestamppb.New(*e.EffectiveAt)
	}
	return out
}

func toLinkedAccount(l moderation.LinkedAccount) *modpb.LinkedAccount {
	out := &modpb.LinkedAccount{
		AccountId: rpc.FormatID(l.AccountID), StoreId: rpc.FormatID(l.StoreID), StoreCode: rpc.FormatID(l.StoreCode),
		MatchedIdentity: rpc.EnumToProto[modpb.LinkedIdentity](l.Matched), CanCreateLinkedTermination: l.CanCreateLinkedTermination,
	}
	if l.LinkedMeasureID != nil {
		out.LinkedMeasureId = l.LinkedMeasureID.String()
	}
	if l.TerminationEffect != nil {
		out.TerminationOption = ToTerminationOption(*l.TerminationEffect)
	}
	out.SharedBankAccountPending = l.SharedBankAccountPending
	if l.ReviewedAt != nil {
		out.ReviewedTime = timestamppb.New(*l.ReviewedAt)
	}
	return out
}

func ToAdminRequest(r moderation.MeasureRequest) *modpb.MeasureRequest {
	out := &modpb.MeasureRequest{
		Id: r.ID.String(), Kind: rpc.EnumToProto[modsharedpb.MeasureRequestKind](r.Kind), State: rpc.EnumToProto[modsharedpb.MeasureRequestState](r.State), Reason: r.Reason,
		SubmitTime: timestamppb.New(r.SubmittedAt), DecisionReason: deref(r.DecisionReason),
		Decider: ToMeasureActor(valueMeasureActor(r.Decider)), Revision: r.Revision,
		Evidence:       ToEvidence(len(r.Evidence), func(i int) string { return requestEvidenceURI(r.ID, i) }),
		DecideDeadline: rpc.ToDeadline(r.DecideDeadline),
	}
	if r.DecidedAt != nil {
		out.DecideTime = timestamppb.New(*r.DecidedAt)
	}
	if r.CloseCause != nil {
		out.CloseCause = rpc.EnumToProto[modsharedpb.MeasureRequestCloseCause](*r.CloseCause)
	}
	return out
}

func valueMeasureActor(actor *moderation.MeasureActor) moderation.MeasureActor {
	if actor == nil {
		return moderation.MeasureActor{}
	}
	return *actor
}

func toAdminMeasures(items []moderation.Measure) []*modpb.Measure {
	out := make([]*modpb.Measure, len(items))
	for i, m := range items {
		out[i] = ToAdminMeasure(m)
	}
	return out
}

func liftReasonRequired(m moderation.Measure) bool {
	return m.Kind == moderation.MeasureContentTakedown && m.Derivation != nil && *m.Derivation == moderation.MeasureDerivationContentMatch
}

func requestEvidenceURI(requestID uuid.UUID, position int) string {
	return "/api/files/admin/moderation/measure_requests/" + requestID.String() + "/evidence/" + strconv.Itoa(position)
}

func ToEvidence(n int, uri func(int) string) []*modpb.Evidence {
	out := make([]*modpb.Evidence, n)
	for i := range out {
		out[i] = &modpb.Evidence{Position: int32(i), ViewUri: uri(i)} //nolint:gosec // 佐證最多 MaxEvidence 張
	}
	return out
}

func ToAdminViolation(v moderation.Violation) *modpb.Violation {
	out := &modpb.Violation{
		Id: v.ID.String(), AccountId: rpc.FormatID(v.AccountID),
		Category: rpc.EnumToProto[commonpb.PolicyCategory](v.Category), Severity: rpc.EnumToProto[modsharedpb.ViolationSeverity](v.Severity),
		Status: rpc.EnumToProto[modpb.ViolationStatus](v.Status), OriginMeasureId: v.OriginMeasureID.String(), CreateTime: timestamppb.New(v.CreatedAt),
	}
	if v.CaseID != nil {
		out.CaseId = v.CaseID.String()
	}
	if v.StoreID > 0 {
		out.StoreId = rpc.FormatID(v.StoreID)
	}
	if v.EscalatedFrom != nil {
		out.EscalatedFrom = rpc.EnumToProto[modsharedpb.ViolationSeverity](*v.EscalatedFrom)
	}
	if v.RevokedReason != nil {
		out.RevokeReason = rpc.EnumToProto[modsharedpb.RevokeReason](*v.RevokedReason)
	}
	if v.RevokedAt != nil {
		out.RevokeTime = timestamppb.New(*v.RevokedAt)
		out.RevokedBy = ToMeasureActor(v.RevokedBy)
	}
	if v.RevokedCascadeFromMeasureID != nil {
		out.RevokedCascadeFromMeasureId = v.RevokedCascadeFromMeasureID.String()
	}
	return out
}

func ContentRef(c moderation.MeasureContent) *modsharedpb.ContentRef {
	return &modsharedpb.ContentRef{Kind: rpc.EnumToProto[commonpb.SubjectKind](c.Kind), Id: c.ID.String(), SnapshotState: modsharedpb.ContentSnapshotState_CONTENT_SNAPSHOT_STATE_CLEARED}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
