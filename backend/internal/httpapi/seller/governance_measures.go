package seller

import (
	"context"
	"errors"
	"slices"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1alpha1/sellerv1alpha1connect"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func toNote(n moderation.GovernanceNote) *adminpb.GovernanceNote {
	out := &adminpb.GovernanceNote{
		Id: n.ID.String(), Body: n.Body, CreatedByAdminId: rpc.FormatID(n.AdminID), CreateTime: timestamppb.New(n.CreatedAt),
	}
	if c := n.SeverityChange; c != nil {
		out.SeverityChange = &adminpb.SeverityChange{
			FromSeverity: rpc.EnumToProto[pb.ViolationSeverity](c.From), ToSeverity: rpc.EnumToProto[pb.ViolationSeverity](c.To),
		}
	}
	return out
}

func toRevision(r moderation.MeasureRevision) *adminpb.MeasureRevision {
	out := &adminpb.MeasureRevision{
		Revision: r.Revision, Statement: r.StatementToSeller, Author: toMeasureActor(r.Author), CreateTime: timestamppb.New(r.CreatedAt),
	}
	if r.EndsAt != nil {
		out.EndTime = timestamppb.New(*r.EndsAt)
	}
	return out
}

func toMeasureActor(actor moderation.MeasureActor) *adminpb.MeasureActor {
	if actor.AdminID != nil {
		return &adminpb.MeasureActor{Actor: &adminpb.MeasureActor_AdminId{AdminId: rpc.FormatID(*actor.AdminID)}}
	}
	if actor.SystemCause != nil {
		return &adminpb.MeasureActor{Actor: &adminpb.MeasureActor_SystemCause{SystemCause: rpc.EnumToProto[adminpb.MeasureSystemCause](*actor.SystemCause)}}
	}
	return nil
}

func toAdminViolation(v moderation.Violation) *adminpb.Violation {
	out := &adminpb.Violation{
		Id: v.ID.String(), StoreId: rpc.FormatID(v.StoreID), AccountId: rpc.FormatID(v.AccountID),
		Category: rpc.EnumToProto[commonpb.PolicyCategory](v.Category), Severity: rpc.EnumToProto[pb.ViolationSeverity](v.Severity),
		Status: rpc.EnumToProto[pb.ViolationStatus](v.Status), OriginMeasureId: v.OriginMeasureID.String(), CreateTime: timestamppb.New(v.CreatedAt),
	}
	for _, id := range v.SourceReportIDs {
		out.SourceReportIds = append(out.SourceReportIds, id.String())
	}
	if v.EscalatedFrom != nil {
		out.EscalatedFrom = rpc.EnumToProto[pb.ViolationSeverity](*v.EscalatedFrom)
	}
	if v.RevokedReason != nil {
		out.RevokeReason = rpc.EnumToProto[pb.RevokeReason](*v.RevokedReason)
	}
	if v.RevokedAt != nil {
		out.RevokeTime = timestamppb.New(*v.RevokedAt)
		out.RevokedBy = toMeasureActor(v.RevokedBy)
	}
	if v.RevokedCascadeFromMeasureID != nil {
		out.RevokedCascadeFromMeasureId = v.RevokedCascadeFromMeasureID.String()
	}
	return out
}

func toActionUnavailabilities(m moderation.Measure, action moderation.MeasureAction) []*adminpb.MeasureActionUnavailability {
	var out []*adminpb.MeasureActionUnavailability
	for _, r := range m.ActionUnavailableReasons(action) {
		out = append(out, &adminpb.MeasureActionUnavailability{
			Reason:  rpc.EnumToProto[adminpb.MeasureActionUnavailableReason](r),
			Message: rpc.LocalizedMessage(moderation.ActionUnavailableText(r, action)),
		})
	}
	return out
}

func toAdminMeasure(m moderation.Measure) *adminpb.Measure {
	out := &adminpb.Measure{
		Id: m.ID.String(), StoreId: rpc.FormatID(m.StoreID), AccountId: rpc.FormatID(m.AccountID),
		Kind: rpc.EnumToProto[pb.MeasureKind](m.Kind), Basis: rpc.EnumToProto[pb.MeasureBasis](m.Basis),
		Statement: m.StatementToSeller, State: rpc.EnumToProto[pb.MeasureState](m.State),
		Creator:    toMeasureActor(m.Creator),
		CreateTime: timestamppb.New(m.CreatedAt), UpdateTime: timestamppb.New(m.UpdatedAt),
		Etag: rpc.Etag(m.Version), CurrentRevision: m.CurrentRevision,
		CanUpdateStatement: m.CanUpdateStatement(), CanExtend: m.CanExtend(), CanShorten: m.CanShorten(), CanEnd: m.CanEnd(),
		CanRevoke: m.CanRevoke(), CanScheduleReview: m.CanScheduleReview(), CanDecideAppeal: m.CanDecideAppeal(),
		CanDecideRemediation: m.CanDecideRemediation(), CanRevokeFindings: m.CanRevokeFindings(), StoreName: m.StoreName,
		UpdateStatementUnavailabilities: toActionUnavailabilities(m, moderation.MeasureActionUpdateStatement),
		ExtendUnavailabilities:          toActionUnavailabilities(m, moderation.MeasureActionExtend),
		EndUnavailabilities:             toActionUnavailabilities(m, moderation.MeasureActionEnd),
		ShortenUnavailabilities:         toActionUnavailabilities(m, moderation.MeasureActionShorten),
		RevokeUnavailabilities:          toActionUnavailabilities(m, moderation.MeasureActionRevoke),
	}
	if m.RiskGround != nil {
		out.RiskGround = rpc.EnumToProto[pb.RiskGround](*m.RiskGround)
	}
	if m.EndsAt != nil {
		out.EndTime = timestamppb.New(*m.EndsAt)
	}
	if m.ReviewBy != nil {
		out.ReviewBy = timestamppb.New(*m.ReviewBy)
	}
	out.ReviewDeadline = toDeadline(m.ReviewDeadline)
	if m.RevokedReason != nil {
		out.RevokeReason = rpc.EnumToProto[pb.RevokeReason](*m.RevokedReason)
	}
	if m.RevokedAt != nil {
		out.RevokeTime = timestamppb.New(*m.RevokedAt)
		out.RevokedBy = toMeasureActor(m.RevokedBy)
	}
	if m.RevokedCascadeFromMeasureID != nil {
		out.RevokedCascadeFromMeasureId = m.RevokedCascadeFromMeasureID.String()
	}
	if m.Kind.Restrictive() {
		out.Period = &pb.MeasurePeriod{StartTime: timestamppb.New(m.StartsAt)}
		if m.EndsAt != nil {
			out.Period.EndTime = timestamppb.New(*m.EndsAt)
		}
	}
	out.CancelUnshippedOrders = m.CancelUnshippedOrders
	if m.TerminationGround != nil {
		out.TerminationGround = rpc.EnumToProto[pb.TerminationGround](*m.TerminationGround)
	}
	if m.Derivation != nil && *m.Derivation == moderation.MeasureDerivationLinkedAccount && m.DerivedFromMeasureID != nil {
		out.SourceMeasureId = m.DerivedFromMeasureID.String()
	}
	if deadline := m.AppealDeadline(); deadline != nil {
		out.AppealDeadlineTime = timestamppb.New(*deadline)
	}
	for _, l := range m.LinkedAccounts {
		out.LinkedAccounts = append(out.LinkedAccounts, toLinkedAccount(l))
	}
	for _, f := range m.Findings {
		out.Findings = append(out.Findings, toAdminViolation(f))
	}
	for _, c := range m.Contents {
		out.Contents = append(out.Contents, toContentRef(c))
	}
	for _, r := range m.Revisions {
		out.Revisions = append(out.Revisions, toRevision(r))
	}
	for _, r := range m.EffectiveRequests() {
		out.Requests = append(out.Requests, toAdminRequest(r))
	}
	if next := m.NextRemediationTime(); next != nil {
		out.NextRemediationTime = timestamppb.New(*next)
	}
	return out
}

func toMatchReview(review moderation.MatchReview) *adminpb.MatchReview {
	out := &adminpb.MatchReview{
		Id: review.ID.String(), Etag: rpc.Etag(review.Version), Status: rpc.EnumToProto[adminpb.MatchReviewStatus](review.Status),
		StoreId: rpc.FormatID(review.StoreID), StoreName: review.StoreName, AccountId: rpc.FormatID(review.AccountID),
		SourceMeasureId: review.SourceMeasureID.String(), ContentKind: rpc.EnumToProto[pb.ContentKind](review.ContentKind),
		ContentId: review.ContentID.String(), PdqDistance: int32(review.PDQDistance), TitleJaccard: review.TitleJaccard,
		OpenTime: timestamppb.New(review.OpenedAt), DueTime: timestamppb.New(review.DueAt),
		CreateTime: timestamppb.New(review.CreatedAt), UpdateTime: timestamppb.New(review.UpdatedAt), CanResolve: review.CanResolve,
	}
	if review.EntryMeasureID != uuid.Nil() {
		out.EntryMeasureId = review.EntryMeasureID.String()
	}
	if review.MeasureID != nil {
		out.MeasureId = review.MeasureID.String()
	}
	if review.ClosedAt != nil {
		out.CloseTime = timestamppb.New(*review.ClosedAt)
	}
	out.ClosedBy = toMeasureActor(review.ClosedBy)
	return out
}

func toTerminationOption(e moderation.TerminationEffect) *adminpb.TerminationOption {
	out := &adminpb.TerminationOption{
		Ground:               rpc.EnumToProto[pb.TerminationGround](e.Ground),
		Explanation:          rpc.LocalizedMessage(e.Message()),
		ViolationRequirement: rpc.EnumToProto[adminpb.TerminationViolationRequirement](e.Ground.ViolationRequirement()),

		CancelUnshippedOrdersDefault: moderation.TerminationBasis{Ground: e.Ground}.CancelsUnshippedOrders(false),
	}
	if e.EffectiveAt != nil {
		out.EffectiveTime = timestamppb.New(*e.EffectiveAt)
	}
	return out
}

func toLinkedAccount(l moderation.LinkedAccount) *adminpb.LinkedAccount {
	out := &adminpb.LinkedAccount{
		AccountId: rpc.FormatID(l.AccountID), StoreId: rpc.FormatID(l.StoreID), StoreCode: rpc.FormatID(l.StoreCode),
		MatchedIdentity: rpc.EnumToProto[adminpb.LinkedIdentity](l.Matched), CanCreateLinkedTermination: l.CanCreateLinkedTermination,
	}
	if l.LinkedMeasureID != nil {
		out.LinkedMeasureId = l.LinkedMeasureID.String()
	}
	if l.TerminationEffect != nil {
		out.TerminationOption = toTerminationOption(*l.TerminationEffect)
	}
	out.SharedBankAccountPending = l.SharedBankAccountPending
	if l.ReviewedAt != nil {
		out.ReviewedTime = timestamppb.New(*l.ReviewedAt)
	}
	return out
}

func toAdminRequest(r moderation.MeasureRequest) *adminpb.MeasureRequest {
	out := &adminpb.MeasureRequest{
		Id: r.ID.String(), Kind: rpc.EnumToProto[pb.MeasureRequestKind](r.Kind), State: rpc.EnumToProto[pb.MeasureRequestState](r.State), Reason: r.Reason,
		SubmitTime: timestamppb.New(r.SubmittedAt), DecisionReason: deref(r.DecisionReason),
		Decider: toMeasureActor(valueMeasureActor(r.Decider)), Revision: r.Revision,
		Evidence:       toEvidence(len(r.Evidence), func(i int) string { return requestEvidenceURI(r.ID, i) }),
		DecideDeadline: toDeadline(r.DecideDeadline),
	}
	if r.DecidedAt != nil {
		out.DecideTime = timestamppb.New(*r.DecidedAt)
	}
	if r.CloseCause != nil {
		out.CloseCause = rpc.EnumToProto[pb.MeasureRequestCloseCause](*r.CloseCause)
	}
	return out
}

func valueMeasureActor(actor *moderation.MeasureActor) moderation.MeasureActor {
	if actor == nil {
		return moderation.MeasureActor{}
	}
	return *actor
}

func toAdminMeasures(items []moderation.Measure) []*adminpb.Measure {
	out := make([]*adminpb.Measure, len(items))
	for i, m := range items {
		out[i] = toAdminMeasure(m)
	}
	return out
}

func boolScope(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func optionalTime(t *timestamppb.Timestamp) *time.Time {
	if t == nil {
		return nil
	}
	v := t.AsTime()
	return &v
}

func violationBasisFrom(msg *adminpb.ViolationBasis, prefix string) (*moderation.ViolationBasis, error) {
	v := &moderation.ViolationBasis{}
	if f := msg.GetFinding(); f != nil {
		v.Finding = &moderation.NewFinding{
			Category: rpc.EnumFromProto[policy.Category](f.GetCategory()), Severity: rpc.EnumFromProto[moderation.Severity](f.GetSeverity()),
		}
		for i, raw := range f.GetSourceReportIds() {
			source, err := rpc.ParseUUID(apperr.IndexedField(prefix+".finding.source_report_ids", i), raw)
			if err != nil {
				return nil, err
			}
			v.Finding.SourceReportIDs = append(v.Finding.SourceReportIDs, source)
		}
		for i, raw := range f.GetSourceAuthorityOrderIds() {
			source, err := rpc.ParseUUID(apperr.IndexedField(prefix+".finding.source_authority_order_ids", i), raw)
			if err != nil {
				return nil, err
			}
			v.Finding.SourceAuthorityOrderIDs = append(v.Finding.SourceAuthorityOrderIDs, source)
		}
	}
	for i, raw := range msg.GetCitedFindingIds() {
		id, err := rpc.ParseUUID(apperr.IndexedField(prefix+".cited_finding_ids", i), raw)
		if err != nil {
			return nil, err
		}
		v.CitedFindingIDs = append(v.CitedFindingIDs, id)
	}
	return v, nil
}

func (h *Governance) CreateMeasure(ctx context.Context, req *connect.Request[adminpb.CreateMeasureRequest]) (*connect.Response[adminpb.CreateMeasureResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	storeID, err := rpc.ParseID("store_id", msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	reqID, err := rpc.ParseRequestID(msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	in := moderation.CreateMeasureInput{
		AdminID: adminID, RequestID: reqID, StoreID: storeID, StatementToSeller: msg.GetStatement(), Note: msg.GetNote(),
	}
	if raw := msg.GetSourceCaseId(); raw != "" {
		source, err := rpc.ParseUUID("source_case_id", raw)
		if err != nil {
			return nil, err
		}
		in.SourceCaseID = &source
	}
	if raw := msg.GetSourceAuthorityOrderId(); raw != "" {
		source, err := rpc.ParseUUID("source_authority_order_id", raw)
		if err != nil {
			return nil, err
		}
		in.SourceAuthorityOrderID = &source
	}
	var paths rpc.FieldPaths
	switch input := msg.GetMeasure().(type) {
	case *adminpb.CreateMeasureRequest_Warning:
		in.Kind, paths = moderation.MeasureWarning, createWarningPaths
		if in.Violation, err = violationBasisFrom(input.Warning.GetViolation(), "warning.violation"); err != nil {
			return nil, err
		}
	case *adminpb.CreateMeasureRequest_Suspension:
		in.Kind, paths = moderation.MeasureSuspension, createSuspensionPaths
		in.EndsAt, in.ReviewBy = optionalTime(input.Suspension.GetEndTime()), optionalTime(input.Suspension.GetReviewBy())
		switch basis := input.Suspension.GetBasis().(type) {
		case *adminpb.SuspensionInput_Violation:
			if in.Violation, err = violationBasisFrom(basis.Violation, "suspension.violation"); err != nil {
				return nil, err
			}
		case *adminpb.SuspensionInput_Risk:
			in.Risk = &moderation.RiskBasis{Ground: rpc.EnumFromProto[model.RiskGround](basis.Risk.GetGround())}
		default:
			return nil, rpc.UserFieldError("suspension.violation", text.SellerSuspensionBasisRequired())
		}
	case *adminpb.CreateMeasureRequest_Termination:
		in.Kind, paths = moderation.MeasureTermination, createTerminationPaths
		t := &moderation.TerminationBasis{Ground: rpc.EnumFromProto[model.TerminationGround](input.Termination.GetGround())}
		if v := input.Termination.GetViolation(); v != nil {
			if t.Violation, err = violationBasisFrom(v, "termination.violation"); err != nil {
				return nil, err
			}
		}
		if raw := input.Termination.GetSourceMeasureId(); raw != "" {
			source, err := rpc.ParseUUID("termination.source_measure_id", raw)
			if err != nil {
				return nil, err
			}
			t.SourceMeasureID = &source
		}
		if input.Termination.CancelUnshippedOrders != nil {
			cancel := input.Termination.GetCancelUnshippedOrders()
			t.CancelUnshippedOrders = &cancel
		}
		in.Termination = t
	case *adminpb.CreateMeasureRequest_ContentTakedown:
		in.Kind, paths = moderation.MeasureContentTakedown, createTakedownPaths
		if in.Violation, err = violationBasisFrom(input.ContentTakedown.GetViolation(), "content_takedown.violation"); err != nil {
			return nil, err
		}
		refs := make([]contentkind.ContentRef, 0, len(input.ContentTakedown.GetContents()))
		for i, ref := range input.ContentTakedown.GetContents() {
			id, err := rpc.ParseUUID(apperr.IndexedField("content_takedown.contents", i)+".id", ref.GetId())
			if err != nil {
				return nil, err
			}
			kind := rpc.EnumFromProto[contentkind.Kind](ref.GetKind())
			if k := contentkind.Kind(kind); k.Valid() && !k.Social() && k != contentkind.Product {
				return nil, apperr.ForUser(apperr.KindInvalidInput, text.SellerMeasureTakedownKind()).On(apperr.IndexedField("content_takedown.contents", i) + ".kind")
			}
			refs = append(refs, contentkind.ContentRef{Kind: kind, ID: id})
		}
		contents, err := h.takedownContents(ctx, in.StoreID, refs)
		if err != nil {
			return nil, err
		}
		in.Takedown = &moderation.ContentTakedown{Contents: contents}
	default:
		return nil, rpc.UserFieldError("warning", text.SellerMeasureKindRequired())
	}
	result, err := h.m.CreateMeasure(ctx, in)
	if err != nil {
		if in.Takedown != nil {
			if mapped, ok := takedownContentError(err, in.Takedown.Contents); ok {
				return nil, mapped
			}
			if mapped, ok := productTakedownContentError(err, in.Takedown.Contents); ok {
				return nil, mapped
			}
			if mapped, ok := evidenceImageUnavailableError(ctx, err, in.Takedown.Contents); ok {
				return nil, mapped
			}
		}
		return nil, rpc.WithFieldPaths(err, paths)
	}
	measure, err := adminMeasure(ctx, h.links, result.Measure)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.CreateMeasureResponse{Measure: measure}), nil
}

func (h *Governance) takedownContents(ctx context.Context, storeID int64, refs []contentkind.ContentRef) ([]moderation.TakedownContent, error) {
	if err := moderation.ValidateContentRefs("Takedown.Contents", refs); err != nil {
		return nil, rpc.WithFieldPaths(err, createTakedownPaths)
	}
	out := make([]moderation.TakedownContent, 0, len(refs))
	for i, c := range refs {
		if c.Kind == contentkind.Product {
			out = append(out, moderation.TakedownContent{ContentRef: c})
			continue
		}
		sn, err := h.owners.ContentOwner(ctx, social.Target{Kind: social.TargetKind(c.Kind), ID: c.ID})
		if err != nil {
			return nil, err
		}
		if !sn.Exists || sn.StoreID != storeID || sn.Author.Kind != social.ActorStore || sn.Author.ID != storeID {
			return nil, rpc.WithFieldPaths(apperr.ForUser(apperr.KindInvalidInput, text.SellerTakedownContentUnavailable()).On(apperr.IndexedField("Takedown.Contents", i)), createTakedownPaths)
		}
		out = append(out, moderation.TakedownContent{ContentRef: c})
	}
	return out, nil
}

func takedownContentError(err error, contents []moderation.TakedownContent) (error, bool) {
	var bad *social.TakedownContentError
	if !errors.As(err, &bad) {
		return err, false
	}
	for i, c := range contents {
		if c.Kind == bad.Kind && c.ID == bad.ID {
			return rpc.WithFieldPaths(apperr.ForUser(apperr.KindInvalidInput, text.SellerTakedownContentUnavailable()).On(apperr.IndexedField("Takedown.Contents", i)), createTakedownPaths), true
		}
	}
	return err, false
}

func productTakedownContentError(err error, contents []moderation.TakedownContent) (error, bool) {
	var bad *catalog.TakedownContentError
	if !errors.As(err, &bad) {
		return err, false
	}
	for i, c := range contents {
		if bad.Kind == contentkind.Product && c.Kind == contentkind.Product && c.ID == bad.ID {
			return rpc.WithFieldPaths(apperr.ForUser(apperr.KindInvalidInput, text.SellerTakedownProductUnavailable()).On(apperr.IndexedField("Takedown.Contents", i)), createTakedownPaths), true
		}
	}
	return err, false
}

func evidenceImageUnavailableError(ctx context.Context, err error, contents []moderation.TakedownContent) (error, bool) {
	var id uuid.UUID
	var message uitext.Message
	var kinds []contentkind.Kind
	var productErr *catalog.EvidenceImageUnavailableError
	var socialErr *social.EvidenceImageUnavailableError
	var imErr *im.EvidenceImageUnavailableError
	switch {
	case errors.As(err, &productErr):
		id, message, kinds = productErr.ContentID, catalog.EvidenceImageUnavailableText(ctx), []contentkind.Kind{contentkind.Kind(contentkind.Product)}
	case errors.As(err, &socialErr):
		id, message, kinds = socialErr.ContentID, social.EvidenceImageUnavailableText(ctx), []contentkind.Kind{contentkind.Kind(contentkind.Post), contentkind.Kind(contentkind.Comment), contentkind.Kind(contentkind.ForumEntry)}
	case errors.As(err, &imErr):
		id, message, kinds = imErr.ContentID, im.EvidenceImageUnavailableText(ctx), []contentkind.Kind{contentkind.Kind(contentkind.ChatMessage)}
	default:
		return err, false
	}
	for i, c := range contents {
		if c.ID == id && slices.Contains(kinds, c.Kind) {
			return rpc.WithFieldPaths(apperr.ForUser(apperr.KindInvalidInput, message).On(apperr.IndexedField("Takedown.Contents", i)), createTakedownPaths), true
		}
	}
	return err, false
}

func (h *Governance) GetMeasure(ctx context.Context, req *connect.Request[adminpb.GetMeasureRequest]) (*connect.Response[adminpb.GetMeasureResponse], error) {
	id, err := rpc.ParseUUID("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	m, err := h.m.Measure(ctx, id)
	if err != nil {
		return nil, err
	}
	measure, err := adminMeasure(ctx, h.links, m)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.GetMeasureResponse{Measure: measure}), nil
}

func (h *Governance) ListMeasures(ctx context.Context, req *connect.Request[adminpb.ListMeasuresRequest]) (*connect.Response[adminpb.ListMeasuresResponse], error) {
	msg := req.Msg
	in := moderation.AdminMeasureListInput{PageSize: msg.GetPageSize(), ReviewDue: msg.GetReviewDue()}
	var err error
	if msg.GetStoreId() != "" {
		if in.StoreID, err = rpc.ParseID("store_id", msg.GetStoreId()); err != nil {
			return nil, err
		}
	}
	if msg.GetAccountId() != "" {
		if in.AccountID, err = rpc.ParseID("account_id", msg.GetAccountId()); err != nil {
			return nil, err
		}
	}
	if state := rpc.EnumFromProto[moderation.MeasureState](msg.GetState()); state != "" {
		in.State = &state
	}
	if basis := rpc.EnumFromProto[model.MeasureBasis](msg.GetBasis()); basis != "" {
		in.Basis = &basis
	}
	if requestState := rpc.EnumFromProto[moderation.RequestState](msg.GetRequestState()); requestState != "" {
		in.RequestState = &requestState
	}
	if requestKind := rpc.EnumFromProto[moderation.RequestKind](msg.GetRequestKind()); requestKind != "" {
		in.RequestKind = &requestKind
	}
	if msg.GetSourceCaseId() != "" {
		id, err := rpc.ParseUUID("source_case_id", msg.GetSourceCaseId())
		if err != nil {
			return nil, err
		}
		in.SourceCaseID = &id
	}
	if msg.GetSourceReportId() != "" {
		id, err := rpc.ParseUUID("source_report_id", msg.GetSourceReportId())
		if err != nil {
			return nil, err
		}
		in.SourceReportID = &id
	}
	if msg.GetSourceAuthorityOrderId() != "" {
		id, err := rpc.ParseUUID("source_authority_order_id", msg.GetSourceAuthorityOrderId())
		if err != nil {
			return nil, err
		}
		in.SourceAuthorityOrderID = &id
	}
	scope := rpc.FilterScope(sellerv1alpha1connect.SellerGovernanceAdminServiceListMeasuresProcedure, msg.GetStoreId(), msg.GetAccountId(),
		msg.GetState().String(), msg.GetBasis().String(), msg.GetRequestState().String(), msg.GetRequestKind().String(), boolScope(msg.GetReviewDue()),
		msg.GetSourceCaseId(), msg.GetSourceReportId(), msg.GetSourceAuthorityOrderId())
	after, err := rpc.ValidCursor[moderation.MeasureCursor](scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	in.After = after
	page, err := h.m.AdminMeasures(ctx, in)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, listMeasuresPaths)
	}
	measures, err := adminMeasures(ctx, h.links, page.Items)
	if err != nil {
		return nil, err
	}
	out := &adminpb.ListMeasuresResponse{Measures: measures}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}

func (h *Governance) UpdateMeasure(ctx context.Context, req *connect.Request[adminpb.UpdateMeasureRequest]) (*connect.Response[adminpb.UpdateMeasureResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg.GetMeasure()
	if msg == nil {
		return nil, rpc.DeveloperFieldError("measure", "measure is required")
	}
	id, err := rpc.ParseUUID("measure.id", msg.GetId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(msg.GetEtag(), "measure.etag")
	if err != nil {
		return nil, err
	}
	current, err := h.m.CurrentMeasure(ctx, id)
	if err != nil {
		return nil, err
	}
	merged := toAdminMeasure(current)
	before := current.EndsAt
	if err := rpc.ApplyUpdateMask(merged, msg, req.Msg.GetUpdateMask()); err != nil {
		return nil, err
	}
	in := moderation.UpdateMeasureInput{MeasureID: id, AdminID: adminID, ExpectedVersion: version, StatementToSeller: &merged.Statement}
	if after := merged.GetEndTime(); !sameInstant(before, after) {
		in.ChangeEndsAt, in.EndsAt = true, optionalTime(after)
	}
	updated, err := h.m.UpdateMeasure(ctx, in)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, updateMeasurePaths)
	}
	measure, err := adminMeasure(ctx, h.links, updated)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.UpdateMeasureResponse{Measure: measure}), nil
}

func sameInstant(before *time.Time, after *timestamppb.Timestamp) bool {
	if before == nil || after == nil {
		return before == nil && after == nil
	}
	return before.Equal(after.AsTime())
}

func (h *Governance) EndMeasure(ctx context.Context, req *connect.Request[adminpb.EndMeasureRequest]) (*connect.Response[adminpb.EndMeasureResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseUUID("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(req.Msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	m, err := h.m.EndMeasure(ctx, moderation.EndMeasureInput{MeasureID: id, AdminID: adminID, ExpectedVersion: version})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, endMeasurePaths)
	}
	measure, err := adminMeasure(ctx, h.links, m)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.EndMeasureResponse{Measure: measure}), nil
}

func (h *Governance) RevokeMeasure(ctx context.Context, req *connect.Request[adminpb.RevokeMeasureRequest]) (*connect.Response[adminpb.RevokeMeasureResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseUUID("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(req.Msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	m, err := h.m.RevokeMeasure(ctx, moderation.RevokeMeasureInput{
		MeasureID: id, AdminID: adminID, ExpectedVersion: version, Reason: rpc.EnumFromProto[moderation.RevokeReason](req.Msg.GetReason()),
		RevokeFindings: req.Msg.GetRevokeFindings(),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, revokeMeasurePaths)
	}
	measure, err := adminMeasure(ctx, h.links, m)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.RevokeMeasureResponse{Measure: measure}), nil
}

func (h *Governance) ScheduleMeasureReview(ctx context.Context, req *connect.Request[adminpb.ScheduleMeasureReviewRequest]) (*connect.Response[adminpb.ScheduleMeasureReviewResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseUUID("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(req.Msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	if req.Msg.GetReviewBy() == nil {
		return nil, rpc.UserFieldError("review_by", text.SellerReviewByRequired())
	}
	m, err := h.m.ScheduleMeasureReview(ctx, moderation.ScheduleReviewInput{
		MeasureID: id, AdminID: adminID, ExpectedVersion: version, ReviewBy: req.Msg.GetReviewBy().AsTime(), Note: req.Msg.GetNote(),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, scheduleReviewPaths)
	}
	measure, err := adminMeasure(ctx, h.links, m)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.ScheduleMeasureReviewResponse{Measure: measure}), nil
}

func (h *Governance) DecideAppeal(ctx context.Context, req *connect.Request[adminpb.DecideAppealRequest]) (*connect.Response[adminpb.DecideAppealResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseUUID("measure_id", req.Msg.GetMeasureId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(req.Msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	m, err := h.m.DecideAppeal(ctx, moderation.DecideAppealInput{
		MeasureID: id, AdminID: adminID, ExpectedVersion: version, Outcome: rpc.EnumFromProto[moderation.RequestState](req.Msg.GetDecision()),
		Reason: req.Msg.GetReason(), RevokeFindings: req.Msg.GetRevokeFindings(),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, decideAppealPaths)
	}
	measure, err := adminMeasure(ctx, h.links, m)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.DecideAppealResponse{Measure: measure}), nil
}

func (h *Governance) DecideRemediation(ctx context.Context, req *connect.Request[adminpb.DecideRemediationRequest]) (*connect.Response[adminpb.DecideRemediationResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseUUID("measure_id", req.Msg.GetMeasureId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(req.Msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	m, err := h.m.DecideRemediation(ctx, moderation.DecideRemediationInput{
		MeasureID: id, AdminID: adminID, ExpectedVersion: version, Outcome: rpc.EnumFromProto[moderation.RequestState](req.Msg.GetDecision()),
		Reason: req.Msg.GetReason(),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, decideRemediationPaths)
	}
	measure, err := adminMeasure(ctx, h.links, m)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.DecideRemediationResponse{Measure: measure}), nil
}

func (h *Governance) GetMatchReview(ctx context.Context, req *connect.Request[adminpb.GetMatchReviewRequest]) (*connect.Response[adminpb.GetMatchReviewResponse], error) {
	id, err := rpc.ParseUUID("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	review, err := h.m.GetMatchReview(ctx, id)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.GetMatchReviewResponse{Review: toMatchReview(review)}), nil
}

func (h *Governance) ResolveMatchReview(ctx context.Context, req *connect.Request[adminpb.ResolveMatchReviewRequest]) (*connect.Response[adminpb.ResolveMatchReviewResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseUUID("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(req.Msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	result, err := h.m.ResolveMatchReview(ctx, moderation.ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: adminID, Action: req.Spec().Procedure}, ReviewID: id, ExpectedVersion: version,
		Decision: rpc.EnumFromProto[moderation.MatchReviewDecision](req.Msg.GetDecision()), Category: rpc.EnumFromProto[policy.Category](req.Msg.GetCategory()),
		Severity: rpc.EnumFromProto[moderation.Severity](req.Msg.GetSeverity()), Statement: req.Msg.GetStatement(), Note: req.Msg.GetNote(),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, resolveMatchReviewPaths)
	}
	out := &adminpb.ResolveMatchReviewResponse{Review: toMatchReview(result.Review)}
	if result.Measure != nil {
		out.Measure, err = adminMeasure(ctx, h.links, *result.Measure)
		if err != nil {
			return nil, err
		}
	}
	return connect.NewResponse(out), nil
}

func (h *Governance) CreateMeasureNote(ctx context.Context, req *connect.Request[adminpb.CreateMeasureNoteRequest]) (*connect.Response[adminpb.CreateMeasureNoteResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseUUID("measure_id", req.Msg.GetMeasureId())
	if err != nil {
		return nil, err
	}
	note, err := h.m.CreateMeasureNote(ctx, moderation.CreateMeasureNoteInput{MeasureID: id, AdminID: adminID, Body: req.Msg.GetNote().GetBody()})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, createMeasureNotePaths)
	}
	return connect.NewResponse(&adminpb.CreateMeasureNoteResponse{Note: toNote(note)}), nil
}

func (h *Governance) ListMeasureNotes(ctx context.Context, req *connect.Request[adminpb.ListMeasureNotesRequest]) (*connect.Response[adminpb.ListMeasureNotesResponse], error) {
	msg := req.Msg
	id, err := rpc.ParseUUID("measure_id", msg.GetMeasureId())
	if err != nil {
		return nil, err
	}
	scope := rpc.FilterScope(sellerv1alpha1connect.SellerGovernanceAdminServiceListMeasureNotesProcedure, msg.GetMeasureId())
	after, err := rpc.ValidCursor[moderation.NoteCursor](scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.m.MeasureNotes(ctx, moderation.MeasureNoteListInput{MeasureID: id, PageSize: msg.GetPageSize(), After: after})
	if err != nil {
		return nil, err
	}
	out := &adminpb.ListMeasureNotesResponse{Notes: make([]*adminpb.GovernanceNote, len(page.Items))}
	for i, n := range page.Items {
		out.Notes[i] = toNote(n)
	}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}

func (h *Governance) GetViolation(ctx context.Context, req *connect.Request[adminpb.GetViolationRequest]) (*connect.Response[adminpb.GetViolationResponse], error) {
	id, err := rpc.ParseUUID("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	v, err := h.m.Violation(ctx, id)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.GetViolationResponse{Violation: toAdminViolation(v)}), nil
}

func (h *Governance) ListViolations(ctx context.Context, req *connect.Request[adminpb.ListViolationsRequest]) (*connect.Response[adminpb.ListViolationsResponse], error) {
	msg := req.Msg
	in := moderation.ViolationListInput{PageSize: msg.GetPageSize()}
	var err error
	if msg.GetStoreId() != "" {
		if in.StoreID, err = rpc.ParseID("store_id", msg.GetStoreId()); err != nil {
			return nil, err
		}
	}
	if msg.GetAccountId() != "" {
		if in.AccountID, err = rpc.ParseID("account_id", msg.GetAccountId()); err != nil {
			return nil, err
		}
	}
	if status := rpc.EnumFromProto[moderation.ViolationStatus](msg.GetStatus()); status != "" {
		in.Status = &status
	}
	scope := rpc.FilterScope(sellerv1alpha1connect.SellerGovernanceAdminServiceListViolationsProcedure, msg.GetStoreId(), msg.GetAccountId(), msg.GetStatus().String())
	after, err := rpc.ValidCursor[moderation.ViolationCursor](scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	in.After = after
	page, err := h.m.AdminViolations(ctx, in)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, listViolationsPaths)
	}
	out := &adminpb.ListViolationsResponse{Violations: make([]*adminpb.Violation, len(page.Items))}
	for i, v := range page.Items {
		out.Violations[i] = toAdminViolation(v)
	}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}

func (h *Governance) MarkLinkedAccountReviewed(ctx context.Context, req *connect.Request[adminpb.MarkLinkedAccountReviewedRequest]) (*connect.Response[adminpb.MarkLinkedAccountReviewedResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	measureID, err := rpc.ParseUUID("measure_id", req.Msg.GetMeasureId())
	if err != nil {
		return nil, err
	}
	accountID, err := rpc.ParseID("account_id", req.Msg.GetAccountId())
	if err != nil {
		return nil, err
	}
	if err := h.m.MarkLinkedAccountReviewed(ctx, moderation.MarkLinkedAccountReviewedInput{MeasureID: measureID, AccountID: accountID, AdminID: adminID}); err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.MarkLinkedAccountReviewedResponse{}), nil
}
