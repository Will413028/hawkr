package moderation

import (
	"context"
	"errors"
	"slices"
	"time"
	"uuid"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1/moderationv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/measurepb"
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

func toMatchReview(review moderation.MatchReview) *adminpb.MatchReview {
	out := &adminpb.MatchReview{
		Id: review.ID.String(), Etag: rpc.Etag(review.Version), Status: rpc.EnumToProto[adminpb.MatchReviewStatus](review.Status),
		StoreId: review.StoreID.String(), StoreName: review.StoreName, AccountId: review.AccountID.String(),
		SourceMeasureId: review.SourceMeasureID.String(), ContentKind: rpc.EnumToProto[commonpb.SubjectKind](review.ContentKind),
		ContentId: review.ContentID.String(), PdqDistance: int32(review.PDQDistance), TitleJaccard: review.TitleJaccard,
		OpenTime: timestamppb.New(review.OpenedAt), DueTime: timestamppb.New(review.DueAt),
		CreateTime: timestamppb.New(review.CreatedAt), UpdateTime: timestamppb.New(review.UpdatedAt), CanResolve: review.CanResolve,
	}
	if !review.EntryMeasureID.IsZero() {
		out.EntryMeasureId = review.EntryMeasureID.String()
	}
	if review.MeasureID != nil {
		out.MeasureId = review.MeasureID.String()
	}
	if review.ClosedAt != nil {
		out.CloseTime = timestamppb.New(*review.ClosedAt)
	}
	out.ClosedBy = measurepb.ToMeasureActor(review.ClosedBy)
	return out
}

func (h *Admin) matchReviewView(ctx context.Context, review moderation.MatchReview) (*adminpb.MatchReview, error) {
	out := toMatchReview(review)
	var refs []contentkind.EvidenceSnapshotRef
	for _, ref := range []*contentkind.EvidenceSnapshotRef{review.EvidenceRef, review.EntryEvidenceRef} {
		if ref != nil {
			refs = append(refs, *ref)
		}
	}
	if len(refs) == 0 {
		return out, nil
	}
	snapshots, err := h.links.SnapshotEvidence(ctx, refs)
	if err != nil {
		return nil, err
	}
	view := func(ref *contentkind.EvidenceSnapshotRef) *adminpb.MatchReviewSnapshot {
		if ref == nil {
			return nil
		}
		snapshot, ok := snapshots[ref.SnapshotID]
		if !ok {
			return nil
		}
		return &adminpb.MatchReviewSnapshot{SnapshotId: ref.SnapshotID.String(), Images: snapshot.Images}
	}
	out.ContentSnapshot, out.EntrySnapshot = view(review.EvidenceRef), view(review.EntryEvidenceRef)
	return out, nil
}

func boolScope(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func violationBasisFrom(msg *adminpb.ViolationBasis, prefix string) (*moderation.ViolationBasis, error) {
	v := &moderation.ViolationBasis{}
	if f := msg.GetFinding(); f != nil {
		v.Finding = &moderation.NewFinding{
			Category: rpc.EnumFromProto[policy.Category](f.GetCategory()), Severity: rpc.EnumFromProto[moderation.Severity](f.GetSeverity()),
		}
		for i, raw := range f.GetSourceAuthorityOrderIds() {
			source, err := rpc.ParseEntityUUID[ids.AuthorityOrderID](apperr.IndexedField(prefix+".finding.source_authority_order_ids", i), raw)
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

func (h *Admin) CreateMeasure(ctx context.Context, req *connect.Request[adminpb.CreateMeasureRequest]) (*connect.Response[adminpb.CreateMeasureResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	reqID, err := rpc.ParseRequestID(msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	var caseID *ids.CaseID
	if raw := msg.GetCaseId(); raw != "" {
		parsed, err := rpc.ParseEntityUUID[ids.CaseID]("case_id", raw)
		if err != nil {
			return nil, err
		}
		caseID = &parsed
	}
	spec, hasBuyerSpec := msg.GetMeasure().(*adminpb.CreateMeasureRequest_Buyer)
	_, buyerSubject := msg.GetSubject().(*adminpb.CreateMeasureRequest_BuyerId)
	if hasBuyerSpec || buyerSubject {
		actor := adminaudit.Actor{AdminID: adminID, Action: req.Spec().Procedure}
		return h.createBuyerMeasure(ctx, msg, spec, moderation.CreateBuyerMeasureInput{Actor: actor, RequestID: reqID, CaseID: caseID, Statement: msg.GetStatement()})
	}
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	in := moderation.CreateMeasureInput{
		Action:  req.Spec().Procedure,
		AdminID: adminID, RequestID: reqID, StoreID: storeID, Statement: msg.GetStatement(), Note: msg.GetNote(), CaseID: caseID,
	}
	if raw := msg.GetSourceAuthorityOrderId(); raw != "" {
		source, err := rpc.ParseEntityUUID[ids.AuthorityOrderID]("source_authority_order_id", raw)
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
		in.EndsAt, in.ReviewBy = rpc.OptionalTime(input.Suspension.GetEndTime()), rpc.OptionalTime(input.Suspension.GetReviewBy())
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
			source, err := rpc.ParseEntityUUID[ids.MeasureID]("termination.source_measure_id", raw)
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
		choices := make([]*moderation.ImageChoice, len(input.ContentTakedown.GetContents()))
		for i, item := range input.ContentTakedown.GetContents() {
			ref := item.GetContent()
			if choices[i], err = imageChoice(apperr.IndexedField("content_takedown.contents", i)+".violating_images", item.GetViolatingImages()); err != nil {
				return nil, err
			}
			id, err := rpc.ParseUUID(apperr.IndexedField("content_takedown.contents", i)+".content.id", ref.GetId())
			if err != nil {
				return nil, err
			}
			kind := rpc.EnumFromProto[contentkind.Kind](ref.GetKind())
			if k := contentkind.Kind(kind); k.Valid() && !k.Social() && k != contentkind.Product {
				return nil, apperr.ForUser(apperr.KindInvalidInput, text.SellerMeasureTakedownKind()).On(apperr.IndexedField("content_takedown.contents", i) + ".content.kind")
			}
			refs = append(refs, contentkind.ContentRef{Kind: kind, ID: id})
		}
		contents, err := h.takedownContents(ctx, in.StoreID, refs)
		if err != nil {
			return nil, err
		}
		for i, item := range input.ContentTakedown.GetContents() {
			contents[i].Images, contents[i].SeenIdentity = choices[i], item.GetContentIdentity()
		}
		in.Takedown = &moderation.ContentTakedown{Contents: contents}
	default:
		return nil, rpc.UserFieldError("warning", text.SellerMeasureKindRequired())
	}
	result, err := h.sanctions.CreateMeasure(ctx, in)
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
	measure, err := measurepb.AdminMeasure(ctx, h.links, result.Measure)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.CreateMeasureResponse{Measure: measure}), nil
}

func (h *Admin) createBuyerMeasure(ctx context.Context, msg *adminpb.CreateMeasureRequest, wrapper *adminpb.CreateMeasureRequest_Buyer, in moderation.CreateBuyerMeasureInput) (*connect.Response[adminpb.CreateMeasureResponse], error) {
	if wrapper == nil {
		return nil, rpc.UserFieldError("buyer", text.SellerMeasureKindRequired())
	}
	if msg.GetNote() != "" || msg.GetSourceAuthorityOrderId() != "" {
		return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "buyer measures take no note or store sources")
	}
	buyerID, err := rpc.ParseEntityID[ids.BuyerID]("buyer_id", msg.GetBuyerId())
	if err != nil {
		return nil, err
	}
	spec := wrapper.Buyer
	in.BuyerID = buyerID
	in.Category = rpc.EnumFromProto[policy.Category](spec.GetCategory())
	in.Severity = rpc.EnumFromProto[string](spec.GetSeverity())
	var paths rpc.FieldPaths
	switch kind := spec.GetKind().(type) {
	case *adminpb.BuyerMeasureSpec_Warning:
		in.Kind, paths = moderation.BuyerWarning, createBuyerWarningPaths
	case *adminpb.BuyerMeasureSpec_Restriction:
		in.Kind, paths = moderation.BuyerRestriction, createBuyerRestrictionPaths
		in.Period.EndsAt, in.Period.UntilLifted = buyerPeriod(kind.Restriction)
	case *adminpb.BuyerMeasureSpec_Suspension:
		in.Kind, paths = moderation.AccountSuspension, createBuyerSuspensionPaths
		in.Period.EndsAt, in.Period.UntilLifted = buyerPeriod(kind.Suspension)
	default:
		return nil, rpc.UserFieldError("buyer", text.SellerMeasureKindRequired())
	}
	result, err := h.sanctions.CreateBuyerMeasure(ctx, in)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, paths)
	}
	created, err := h.sanctions.Measure(ctx, result.Measure.ID)
	if err != nil {
		return nil, err
	}
	measure, err := measurepb.AdminMeasure(ctx, h.links, created)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.CreateMeasureResponse{Measure: measure}), nil
}

func (h *Admin) takedownContents(ctx context.Context, storeID ids.StoreID, refs []contentkind.ContentRef) ([]moderation.TakedownContent, error) {
	if err := moderation.ValidateContentRefs("Takedown.Contents", refs); err != nil {
		return nil, rpc.WithFieldPaths(err, createTakedownPaths)
	}
	out := make([]moderation.TakedownContent, 0, len(refs))
	for i, c := range refs {
		if c.Kind == contentkind.Product {
			out = append(out, moderation.TakedownContent{ContentRef: c})
			continue
		}
		sn, err := h.contents.ContentOwner(ctx, social.Target{Kind: social.TargetKind(c.Kind), ID: c.ID})
		if err != nil {
			return nil, err
		}
		authorStore, byStore := sn.Author.Store()
		if !sn.Exists || sn.StoreID != storeID || !byStore || authorStore != storeID {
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

func (h *Admin) GetMeasure(ctx context.Context, req *connect.Request[adminpb.GetMeasureRequest]) (*connect.Response[adminpb.GetMeasureResponse], error) {
	id, err := rpc.ParseEntityUUID[ids.MeasureID]("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	m, err := h.sanctions.Measure(ctx, id)
	if err != nil {
		return nil, err
	}
	measure, err := measurepb.AdminMeasure(ctx, h.links, m)
	if err != nil {
		return nil, err
	}
	corrections, err := h.sanctions.SampleCorrections(ctx, id)
	if err != nil {
		return nil, err
	}
	out := &adminpb.GetMeasureResponse{Measure: measure}
	if !m.StoreID.IsZero() && m.Kind == moderation.MeasureContentTakedown {
		if out.ViolatingImagesCleared, err = h.sanctions.ViolatingImagesCleared(ctx, id); err != nil {
			return nil, err
		}
	}
	for _, correction := range corrections {
		out.SampleCorrections = append(out.SampleCorrections, correctionPB(correction))
	}
	return connect.NewResponse(out), nil
}

func (h *Admin) ListMeasures(ctx context.Context, req *connect.Request[adminpb.ListMeasuresRequest]) (*connect.Response[adminpb.ListMeasuresResponse], error) {
	msg := req.Msg
	in := moderation.AdminMeasureListInput{PageSize: msg.GetPageSize(), ReviewDue: msg.GetReviewDue()}
	var err error
	if msg.GetStoreId() != "" {
		if in.StoreID, err = rpc.ParseEntityID[ids.StoreID]("store_id", msg.GetStoreId()); err != nil {
			return nil, err
		}
	}
	if msg.GetAccountId() != "" {
		if in.AccountID, err = rpc.ParseEntityID[ids.AccountID]("account_id", msg.GetAccountId()); err != nil {
			return nil, err
		}
	}
	if msg.GetBuyerId() != "" {
		if in.BuyerID, err = rpc.ParseEntityID[ids.BuyerID]("buyer_id", msg.GetBuyerId()); err != nil {
			return nil, err
		}
	}
	if subject := rpc.EnumFromProto[moderation.MeasureSubjectKind](msg.GetSubjectKind()); subject != "" {
		in.SubjectKind = &subject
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
	if msg.GetSourceAuthorityOrderId() != "" {
		id, err := rpc.ParseEntityUUID[ids.AuthorityOrderID]("source_authority_order_id", msg.GetSourceAuthorityOrderId())
		if err != nil {
			return nil, err
		}
		in.SourceAuthorityOrderID = &id
	}
	scope := rpc.FilterScope(moderationv1connect.ModerationAdminServiceListMeasuresProcedure, msg.GetStoreId(), msg.GetAccountId(),
		msg.GetState().String(), msg.GetBasis().String(), msg.GetRequestState().String(), msg.GetRequestKind().String(), boolScope(msg.GetReviewDue()),
		msg.GetSourceAuthorityOrderId(), msg.GetBuyerId(), msg.GetSubjectKind().String())
	after, err := rpc.ValidCursor[moderation.MeasureCursor](scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	in.After = after
	page, err := h.sanctions.AdminMeasures(ctx, in)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, listMeasuresPaths)
	}
	measures, err := measurepb.AdminMeasures(ctx, h.links, page.Items)
	if err != nil {
		return nil, err
	}
	out := &adminpb.ListMeasuresResponse{Measures: measures}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}

func (h *Admin) UpdateMeasure(ctx context.Context, req *connect.Request[adminpb.UpdateMeasureRequest]) (*connect.Response[adminpb.UpdateMeasureResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg.GetMeasure()
	if msg == nil {
		return nil, rpc.DeveloperFieldError("measure", "measure is required")
	}
	id, err := rpc.ParseEntityUUID[ids.MeasureID]("measure.id", msg.GetId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(msg.GetEtag(), "measure.etag")
	if err != nil {
		return nil, err
	}
	current, err := h.sanctions.CurrentMeasure(ctx, id)
	if err != nil {
		return nil, err
	}
	merged := measurepb.ToAdminMeasure(current)
	before := current.EndsAt
	if err := rpc.ApplyUpdateMask(merged, msg, req.Msg.GetUpdateMask()); err != nil {
		return nil, err
	}
	in := moderation.UpdateMeasureInput{Action: req.Spec().Procedure, MeasureID: id, AdminID: adminID, ExpectedVersion: version, Statement: &merged.Statement}
	if after := merged.GetEndTime(); !sameInstant(before, after) {
		in.ChangeEndsAt, in.EndsAt = true, rpc.OptionalTime(after)
	}
	updated, err := h.sanctions.UpdateMeasure(ctx, in)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, updateMeasurePaths)
	}
	measure, err := measurepb.AdminMeasure(ctx, h.links, updated)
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

func (h *Admin) EndMeasure(ctx context.Context, req *connect.Request[adminpb.EndMeasureRequest]) (*connect.Response[adminpb.EndMeasureResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.MeasureID]("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(req.Msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	m, err := h.sanctions.EndMeasure(ctx, moderation.EndMeasureInput{Action: req.Spec().Procedure, MeasureID: id, AdminID: adminID, ExpectedVersion: version})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, endMeasurePaths)
	}
	measure, err := measurepb.AdminMeasure(ctx, h.links, m)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.EndMeasureResponse{Measure: measure}), nil
}

func (h *Admin) RevokeMeasure(ctx context.Context, req *connect.Request[adminpb.RevokeMeasureRequest]) (*connect.Response[adminpb.RevokeMeasureResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.MeasureID]("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(req.Msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	correction, err := correctionInput("correction", req.Msg.GetCorrection())
	if err != nil {
		return nil, err
	}
	m, err := h.sanctions.RevokeMeasure(ctx, moderation.RevokeMeasureInput{
		Correction: correction,
		Action:     req.Spec().Procedure,
		MeasureID:  id, AdminID: adminID, ExpectedVersion: version, Reason: rpc.EnumFromProto[moderation.RevokeReason](req.Msg.GetReason()),
		RevokeFindings: req.Msg.GetRevokeFindings(),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, revokeMeasurePaths)
	}
	measure, err := measurepb.AdminMeasure(ctx, h.links, m)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.RevokeMeasureResponse{Measure: measure}), nil
}

func (h *Admin) ScheduleMeasureReview(ctx context.Context, req *connect.Request[adminpb.ScheduleMeasureReviewRequest]) (*connect.Response[adminpb.ScheduleMeasureReviewResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.MeasureID]("id", req.Msg.GetId())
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
	m, err := h.sanctions.ScheduleMeasureReview(ctx, moderation.ScheduleReviewInput{
		Action:    req.Spec().Procedure,
		MeasureID: id, AdminID: adminID, ExpectedVersion: version, ReviewBy: req.Msg.GetReviewBy().AsTime(), Note: req.Msg.GetNote(),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, scheduleReviewPaths)
	}
	measure, err := measurepb.AdminMeasure(ctx, h.links, m)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.ScheduleMeasureReviewResponse{Measure: measure}), nil
}

func (h *Admin) DecideAppeal(ctx context.Context, req *connect.Request[adminpb.DecideAppealRequest]) (*connect.Response[adminpb.DecideAppealResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.MeasureRequestID]("request_id", req.Msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(req.Msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	correction, err := correctionInput("correction", req.Msg.GetCorrection())
	if err != nil {
		return nil, err
	}
	decided, err := h.sanctions.DecideAppeal(ctx, moderation.DecideAppealInput{
		Correction: correction,
		Action:     req.Spec().Procedure,
		RequestID:  id, AdminID: adminID, ExpectedVersion: version, Outcome: rpc.EnumFromProto[moderation.RequestState](req.Msg.GetDecision()),
		Reason: req.Msg.GetReason(), RevokeFindings: req.Msg.GetRevokeFindings(),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, decideAppealPaths)
	}
	out := &adminpb.DecideAppealResponse{}
	if out.Measure, err = measurepb.AdminMeasure(ctx, h.links, decided.Measure); err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *Admin) DecideRemediation(ctx context.Context, req *connect.Request[adminpb.DecideRemediationRequest]) (*connect.Response[adminpb.DecideRemediationResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.MeasureID]("measure_id", req.Msg.GetMeasureId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(req.Msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	m, err := h.sanctions.DecideRemediation(ctx, moderation.DecideRemediationInput{
		Action:    req.Spec().Procedure,
		MeasureID: id, AdminID: adminID, ExpectedVersion: version, Outcome: rpc.EnumFromProto[moderation.RequestState](req.Msg.GetDecision()),
		Reason: req.Msg.GetReason(),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, decideRemediationPaths)
	}
	measure, err := measurepb.AdminMeasure(ctx, h.links, m)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.DecideRemediationResponse{Measure: measure}), nil
}

func (h *Admin) GetMatchReview(ctx context.Context, req *connect.Request[adminpb.GetMatchReviewRequest]) (*connect.Response[adminpb.GetMatchReviewResponse], error) {
	id, err := rpc.ParseEntityUUID[ids.MatchReviewID]("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	review, err := h.sanctions.GetMatchReview(ctx, id)
	if err != nil {
		return nil, err
	}
	view, err := h.matchReviewView(ctx, review)
	if err != nil {
		return nil, err
	}
	if review.EvidenceRef != nil {
		content := contentkind.ContentRef{Kind: review.ContentKind, ID: review.ContentID}
		if err := h.markSnapshotCleared(ctx, *review.EvidenceRef, content, review.StoreID, view.GetContentSnapshot().GetImages()); err != nil {
			return nil, err
		}
	}
	corrections, err := h.sanctions.ReviewSampleCorrections(ctx, id)
	if err != nil {
		return nil, err
	}
	out := &adminpb.GetMatchReviewResponse{Review: view}
	for _, correction := range corrections {
		out.SampleCorrections = append(out.SampleCorrections, correctionPB(correction))
	}
	return connect.NewResponse(out), nil
}

func (h *Admin) ResolveMatchReview(ctx context.Context, req *connect.Request[adminpb.ResolveMatchReviewRequest]) (*connect.Response[adminpb.ResolveMatchReviewResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.MatchReviewID]("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(req.Msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	choice, err := imageChoice("violating_images", req.Msg.GetViolatingImages())
	if err != nil {
		return nil, err
	}
	var seen *uuid.UUID
	if raw := req.Msg.GetSnapshotId(); raw != "" {
		snapshot, err := rpc.ParseUUID("snapshot_id", raw)
		if err != nil {
			return nil, err
		}
		seen = &snapshot
	}
	correction, err := correctionInput("correction", req.Msg.GetCorrection())
	if err != nil {
		return nil, err
	}
	result, err := h.sanctions.ResolveMatchReview(ctx, moderation.ResolveMatchReviewInput{
		Images: choice, SeenSnapshotID: seen, Correction: correction,
		Actor: adminaudit.Actor{AdminID: adminID, Action: req.Spec().Procedure}, ReviewID: id, ExpectedVersion: version,
		Decision: rpc.EnumFromProto[moderation.MatchReviewDecision](req.Msg.GetDecision()), Category: rpc.EnumFromProto[policy.Category](req.Msg.GetCategory()),
		Severity: rpc.EnumFromProto[moderation.Severity](req.Msg.GetSeverity()), Statement: req.Msg.GetStatement(), Note: req.Msg.GetNote(),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, resolveMatchReviewPaths)
	}
	out := &adminpb.ResolveMatchReviewResponse{Review: toMatchReview(result.Review)}
	if result.Measure != nil {
		out.Measure, err = measurepb.AdminMeasure(ctx, h.links, *result.Measure)
		if err != nil {
			return nil, err
		}
	}
	return connect.NewResponse(out), nil
}

func (h *Admin) CreateMeasureNote(ctx context.Context, req *connect.Request[adminpb.CreateMeasureNoteRequest]) (*connect.Response[adminpb.CreateMeasureNoteResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.MeasureID]("measure_id", req.Msg.GetMeasureId())
	if err != nil {
		return nil, err
	}
	note, err := h.sanctions.CreateMeasureNote(ctx, moderation.CreateMeasureNoteInput{MeasureID: id, AdminID: adminID, Action: req.Spec().Procedure, Body: req.Msg.GetNote().GetBody()})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, createMeasureNotePaths)
	}
	return connect.NewResponse(&adminpb.CreateMeasureNoteResponse{Note: toNote(note)}), nil
}

func (h *Admin) ListMeasureNotes(ctx context.Context, req *connect.Request[adminpb.ListMeasureNotesRequest]) (*connect.Response[adminpb.ListMeasureNotesResponse], error) {
	msg := req.Msg
	id, err := rpc.ParseEntityUUID[ids.MeasureID]("measure_id", msg.GetMeasureId())
	if err != nil {
		return nil, err
	}
	scope := rpc.FilterScope(moderationv1connect.ModerationAdminServiceListMeasureNotesProcedure, msg.GetMeasureId())
	after, err := rpc.ValidCursor[moderation.NoteCursor](scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.sanctions.MeasureNotes(ctx, moderation.MeasureNoteListInput{MeasureID: id, PageSize: msg.GetPageSize(), After: after})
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

func (h *Admin) GetViolation(ctx context.Context, req *connect.Request[adminpb.GetViolationRequest]) (*connect.Response[adminpb.GetViolationResponse], error) {
	id, err := rpc.ParseUUID("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	v, err := h.sanctions.Violation(ctx, id)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.GetViolationResponse{Violation: measurepb.ToAdminViolation(v)}), nil
}

func (h *Admin) ListViolations(ctx context.Context, req *connect.Request[adminpb.ListViolationsRequest]) (*connect.Response[adminpb.ListViolationsResponse], error) {
	msg := req.Msg
	in := moderation.ViolationListInput{PageSize: msg.GetPageSize()}
	var err error
	if msg.GetStoreId() != "" {
		if in.StoreID, err = rpc.ParseEntityID[ids.StoreID]("store_id", msg.GetStoreId()); err != nil {
			return nil, err
		}
	}
	if msg.GetAccountId() != "" {
		if in.AccountID, err = rpc.ParseEntityID[ids.AccountID]("account_id", msg.GetAccountId()); err != nil {
			return nil, err
		}
	}
	if status := rpc.EnumFromProto[moderation.ViolationStatus](msg.GetStatus()); status != "" {
		in.Status = &status
	}
	scope := rpc.FilterScope(moderationv1connect.ModerationAdminServiceListViolationsProcedure, msg.GetStoreId(), msg.GetAccountId(), msg.GetStatus().String())
	after, err := rpc.ValidCursor[moderation.ViolationCursor](scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	in.After = after
	page, err := h.sanctions.AdminViolations(ctx, in)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, listViolationsPaths)
	}
	out := &adminpb.ListViolationsResponse{Violations: make([]*adminpb.Violation, len(page.Items))}
	for i, v := range page.Items {
		out.Violations[i] = measurepb.ToAdminViolation(v)
	}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}

func (h *Admin) MarkLinkedAccountReviewed(ctx context.Context, req *connect.Request[adminpb.MarkLinkedAccountReviewedRequest]) (*connect.Response[adminpb.MarkLinkedAccountReviewedResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	measureID, err := rpc.ParseEntityUUID[ids.MeasureID]("measure_id", req.Msg.GetMeasureId())
	if err != nil {
		return nil, err
	}
	accountID, err := rpc.ParseEntityID[ids.AccountID]("account_id", req.Msg.GetAccountId())
	if err != nil {
		return nil, err
	}
	if err := h.sanctions.MarkLinkedAccountReviewed(ctx, moderation.MarkLinkedAccountReviewedInput{Action: req.Spec().Procedure, MeasureID: measureID, AccountID: accountID, AdminID: adminID}); err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.MarkLinkedAccountReviewedResponse{}), nil
}
