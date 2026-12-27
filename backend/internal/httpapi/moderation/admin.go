package moderation

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1/moderationv1alpha1connect"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	sellerpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

type Cases interface {
	Cases(ctx context.Context, f moderation.CaseFilter, after *moderation.CaseCursor, size int32) (moderation.CasePage, error)
	Case(ctx context.Context, id uuid.UUID) (moderation.CaseDetail, error)
	DecideCase(ctx context.Context, in moderation.DecideInput) (moderation.CaseDetail, error)
	RevokeHide(ctx context.Context, in moderation.RevokeHideInput) (moderation.CaseDetail, error)
}

type SocialEvidence interface {
	EvidenceSnapshotsByIDs(context.Context, []uuid.UUID) ([]social.EvidenceSnapshot, error)
}

type BuyerEvidence interface {
	EvidenceSnapshotsByIDs(context.Context, []uuid.UUID) ([]buyer.EvidenceSnapshot, error)
}

type ReviewEvidence interface {
	EvidenceSnapshotsByIDs(context.Context, []uuid.UUID) ([]review.EvidenceSnapshot, error)
}

type IMEvidence interface {
	EvidenceSnapshotsByIDs(context.Context, []uuid.UUID) ([]im.EvidenceSnapshot, error)
}

type EvidenceOwners struct {
	Social SocialEvidence
	Buyer  BuyerEvidence
	Review ReviewEvidence
	IM     IMEvidence
}

type Admin struct {
	cases     Cases
	owners    EvidenceOwners
	sanctions Sanctions
	contents  ContentOwners
	links     httpseller.ContentSource
}

var _ moderationv1alpha1connect.ModerationAdminServiceHandler = (*Admin)(nil)

type AdminDeps struct {
	Module        *moderation.Module
	Evidence      EvidenceOwners
	ContentOwners *social.Module
	Links         *httpseller.OwnerContents
}

func NewAdmin(d AdminDeps) (*Admin, error) {
	if d.Module == nil {
		return nil, errors.New("moderation admin：需要 Module")
	}
	if d.ContentOwners == nil {
		return nil, errors.New("moderation admin：需要 ContentOwners")
	}
	if d.Links == nil {
		return nil, errors.New("moderation admin：需要 Links")
	}
	return &Admin{cases: d.Module, owners: d.Evidence, sanctions: d.Module, contents: d.ContentOwners, links: d.Links}, nil
}

var (
	listPaths       = rpc.FieldPaths{"State": "state", "TargetKind": "target_kind"}
	revokeHidePaths = rpc.FieldPaths{"ViolationID": "violation_id", "Reason": "reason"}
	decidePaths     = rpc.FieldPaths{"CaseID": "id", "Version": "etag", "Decision": "decision", "Note": "note", "Action": "measure"}
	decideHidePaths = decideActionPaths("hide", "hide", "hide.reason", nil)

	decideWarningPaths     = decideBuyerPaths("warning")
	decideRestrictionPaths = decideBuyerPaths("restriction")
	decideSuspensionPaths  = decideBuyerPaths("suspension")
	decideTakedownPaths    = decideActionPaths("measure", "measure.content_takedown", "measure.reason", nil)
)

func decideActionPaths(action, fields, reason string, extra rpc.FieldPaths) rpc.FieldPaths {
	out := rpc.FieldPaths{"Action": action, "Category": fields + ".category", "Severity": fields + ".severity", "Text": reason}
	maps.Copy(out, decidePaths)
	out["Action"] = action
	maps.Copy(out, extra)
	return out
}

func decideBuyerPaths(kind string) rpc.FieldPaths {
	var period rpc.FieldPaths
	if kind != "warning" {
		period = rpc.FieldPaths{"EndsAt": "measure.buyer." + kind + ".end_time"}
	}
	return decideActionPaths("measure", "measure.buyer", "measure.reason", period)
}

func (h *Admin) ListCases(ctx context.Context, req *connect.Request[adminpb.ListCasesRequest]) (*connect.Response[adminpb.ListCasesResponse], error) {
	filter := moderation.CaseFilter{
		State:      rpc.EnumFromProto[moderation.CaseState](req.Msg.GetState()),
		TargetKind: rpc.EnumFromProto[moderation.TargetKind](req.Msg.GetTargetKind()),
	}
	scope := rpc.FilterScope(moderationv1alpha1connect.ModerationAdminServiceListCasesProcedure, string(filter.State), string(filter.TargetKind))
	after, err := rpc.ValidCursor[moderation.CaseCursor](scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.cases.Cases(ctx, filter, after, req.Msg.GetPageSize())
	if err != nil {
		return nil, rpc.WithFieldPaths(err, listPaths)
	}
	casePtrs := make([]*moderation.Case, len(page.Cases))
	for i := range page.Cases {
		casePtrs[i] = &page.Cases[i]
	}
	if err := h.annotateStoreIDs(ctx, casePtrs); err != nil {
		return nil, err
	}
	out := &adminpb.ListCasesResponse{Cases: make([]*adminpb.Case, len(page.Cases))}
	for i, c := range page.Cases {
		out.Cases[i] = casePB(c)
	}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}

func (h *Admin) GetCase(ctx context.Context, req *connect.Request[adminpb.GetCaseRequest]) (*connect.Response[adminpb.GetCaseResponse], error) {
	id, err := rpc.ParseUUID("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	d, err := h.cases.Case(ctx, id)
	if err != nil {
		return nil, err
	}
	d.Case.StoreID = nil
	caseValue := casePB(d.Case)
	var snapshot *adminpb.ReportedContentSnapshot
	if d.Case.EvidenceSnapshotID != uuid.Nil() {
		var storeID int64
		snapshot, storeID, err = h.reportedSnapshot(ctx, d.Case.EvidenceOwnerKind, d.Case.EvidenceSnapshotID)
		if err != nil {
			return nil, err
		}
		if storeID > 0 {
			d.Case.StoreID = &storeID
			value := rpc.FormatID(storeID)
			caseValue.StoreId = &value
		}
	}
	return connect.NewResponse(&adminpb.GetCaseResponse{
		Case: caseValue, Reports: reportsPB(d.Reports), Snapshot: snapshot,
		Findings: findingsPB(d.Findings), Measures: caseMeasuresPB(d.Measures),
	}), nil
}

func (h *Admin) RevokeHide(ctx context.Context, req *connect.Request[adminpb.RevokeHideRequest]) (*connect.Response[adminpb.RevokeHideResponse], error) {
	admin, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseUUID("violation_id", req.Msg.GetViolationId())
	if err != nil {
		return nil, err
	}
	d, err := h.cases.RevokeHide(ctx, moderation.RevokeHideInput{
		ViolationID: id, Actor: adminaudit.Actor{AdminID: admin, Action: req.Spec().Procedure}, Reason: req.Msg.GetReason(),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, revokeHidePaths)
	}
	d.Case.StoreID = nil
	if err := h.annotateStoreIDs(ctx, []*moderation.Case{&d.Case}); err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.RevokeHideResponse{Case: casePB(d.Case), Reports: reportsPB(d.Reports)}), nil
}

func (h *Admin) DecideCase(ctx context.Context, req *connect.Request[adminpb.DecideCaseRequest]) (*connect.Response[adminpb.DecideCaseResponse], error) {
	admin, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	id, err := rpc.ParseUUID("id", msg.GetId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	in := moderation.DecideInput{
		CaseID: id, Version: version, Actor: adminaudit.Actor{AdminID: admin, Action: req.Spec().Procedure},
		Decision: rpc.EnumFromProto[moderation.Decision](msg.GetDecision()), Note: msg.GetNote(),
	}
	paths := decideAction(msg, &in)
	d, err := h.cases.DecideCase(ctx, in)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, paths)
	}
	d.Case.StoreID = nil
	if err := h.annotateStoreIDs(ctx, []*moderation.Case{&d.Case}); err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.DecideCaseResponse{Case: casePB(d.Case), Reports: reportsPB(d.Reports)}), nil
}

const unsetAction = moderation.Action("UNSPECIFIED")

func decideAction(msg *adminpb.DecideCaseRequest, in *moderation.DecideInput) rpc.FieldPaths {
	switch action := msg.GetAction().(type) {
	case *adminpb.DecideCaseRequest_Hide:
		in.Action, in.Text = moderation.ActionHide, action.Hide.GetReason()
		in.Category = rpc.EnumFromProto[policy.Category](action.Hide.GetCategory())
		in.Severity = rpc.EnumFromProto[string](action.Hide.GetSeverity())
		return decideHidePaths
	case *adminpb.DecideCaseRequest_Measure:
		in.Action, in.Text = unsetAction, action.Measure.GetReason()
		switch target := action.Measure.GetTarget().(type) {
		case *adminpb.CaseMeasureAction_Buyer:
			spec := target.Buyer
			in.Category = rpc.EnumFromProto[policy.Category](spec.GetCategory())
			in.Severity = rpc.EnumFromProto[string](spec.GetSeverity())
			switch kind := spec.GetKind().(type) {
			case *adminpb.BuyerMeasureSpec_Warning:
				in.Action = moderation.ActionWarn
				return decideWarningPaths
			case *adminpb.BuyerMeasureSpec_Restriction:
				in.Action = moderation.ActionRestrict
				in.EndsAt, in.UntilLifted = buyerPeriod(kind.Restriction)
				return decideRestrictionPaths
			case *adminpb.BuyerMeasureSpec_Suspension:
				in.Action = moderation.ActionBan
				in.EndsAt, in.UntilLifted = buyerPeriod(kind.Suspension)
				return decideSuspensionPaths
			}
		case *adminpb.CaseMeasureAction_ContentTakedown:
			in.Action = moderation.ActionTakedown
			in.Category = rpc.EnumFromProto[policy.Category](target.ContentTakedown.GetCategory())
			in.Severity = rpc.EnumFromProto[string](target.ContentTakedown.GetSeverity())
			return decideTakedownPaths
		}
	}
	return decidePaths
}

func buyerPeriod(p *adminpb.BuyerPeriod) (*time.Time, bool) {
	return httpseller.OptionalTime(p.GetEndTime()), p.GetUntilLifted()
}

func (h *Admin) annotateStoreIDs(ctx context.Context, cases []*moderation.Case) error {
	ids := map[string][]uuid.UUID{"SOCIAL": {}, "IM": {}, "REVIEW": {}}
	for _, c := range cases {
		if c.EvidenceSnapshotID != uuid.Nil() {
			ids[c.EvidenceOwnerKind] = append(ids[c.EvidenceOwnerKind], c.EvidenceSnapshotID)
		}
	}
	stores := map[uuid.UUID]int64{}
	if len(ids["SOCIAL"]) > 0 {
		rows, err := h.owners.Social.EvidenceSnapshotsByIDs(ctx, ids["SOCIAL"])
		if err != nil {
			return err
		}
		for _, row := range rows {
			if row.AuthorKind == "STORE" {
				stores[row.ID] = row.AuthorID
			}
		}
	}
	if len(ids["IM"]) > 0 {
		rows, err := h.owners.IM.EvidenceSnapshotsByIDs(ctx, ids["IM"])
		if err != nil {
			return err
		}
		for _, row := range rows {
			if row.AuthorKind == "STORE" {
				stores[row.ID] = row.AuthorID
			}
		}
	}
	if len(ids["REVIEW"]) > 0 {
		rows, err := h.owners.Review.EvidenceSnapshotsByIDs(ctx, ids["REVIEW"])
		if err != nil {
			return err
		}
		for _, row := range rows {
			if row.AuthorKind == "STORE" {
				stores[row.ID] = row.AuthorID
			}
		}
	}
	for _, c := range cases {
		if storeID := stores[c.EvidenceSnapshotID]; storeID > 0 {
			c.StoreID = &storeID
		}
	}
	return nil
}

func casePB(c moderation.Case) *adminpb.Case {
	out := &adminpb.Case{
		Id:          c.ID.String(),
		Target:      targetPB(c.Target),
		State:       adminpb.CaseState_CASE_STATE_OPEN,
		CreateTime:  timestamppb.New(c.OpenedAt),
		Etag:        rpc.Etag(c.Version),
		ReportCount: c.ReportCount,
	}
	if c.StoreID != nil {
		id := rpc.FormatID(*c.StoreID)
		out.StoreId = &id
	}
	if c.Decision != nil {
		out.Decision = rpc.EnumToProto[adminpb.CaseDecision](*c.Decision)
	}
	if c.DecisionNote != "" {
		out.DecisionNote = &c.DecisionNote
	}
	if c.DecidedByAdmin != nil {
		out.DecidedBy = rpc.FormatID(*c.DecidedByAdmin)
	}
	if c.ClosedAt != nil {
		out.State = adminpb.CaseState_CASE_STATE_CLOSED
		out.ResolveTime = timestamppb.New(*c.ClosedAt)
	}
	return out
}

func findingsPB(findings []moderation.CaseFinding) []*adminpb.CaseFinding {
	out := make([]*adminpb.CaseFinding, len(findings))
	for i, f := range findings {
		status := sellerpb.ViolationStatus_VIOLATION_STATUS_REVOKED
		if f.Enforced {
			status = sellerpb.ViolationStatus_VIOLATION_STATUS_ENFORCED
		}
		out[i] = &adminpb.CaseFinding{
			Id: f.ID.String(), Category: rpc.EnumToProto[commonpb.PolicyCategory](f.Category),
			Severity: rpc.EnumToProto[sellerpb.ViolationSeverity](f.Severity), Status: status,
			CreateTime: timestamppb.New(f.CreatedAt), HiddenContent: f.Hidden, CanRevokeHide: f.CanRevokeHide(), RevokeNote: f.RevokeNote,
		}
		if f.Appeal != nil {
			out[i].Appeal = httpseller.ToAdminRequest(*f.Appeal)
		}
		if f.MeasureID != nil {
			id := f.MeasureID.String()
			out[i].MeasureId = &id
		}
	}
	return out
}

func caseMeasuresPB(measures []moderation.CaseMeasure) []*adminpb.CaseMeasure {
	out := make([]*adminpb.CaseMeasure, len(measures))
	for i, m := range measures {
		out[i] = &adminpb.CaseMeasure{
			MeasureId: m.MeasureID.String(), Relation: rpc.EnumToProto[adminpb.CaseMeasureRelation](m.Relation),
			Kind: rpc.EnumToProto[adminpb.MeasureKind](m.Kind), State: rpc.EnumToProto[sellerpb.MeasureState](m.State),
		}
		if m.EndsAt != nil {
			out[i].EndTime = timestamppb.New(*m.EndsAt)
		}
		if m.StoreID > 0 {
			out[i].Subject = &adminpb.CaseMeasure_StoreId{StoreId: rpc.FormatID(m.StoreID)}
		} else {
			out[i].Subject = &adminpb.CaseMeasure_BuyerId{BuyerId: rpc.FormatID(m.BuyerID)}
		}
	}
	return out
}

func reportsPB(reports []moderation.Report) []*adminpb.CaseReport {
	out := make([]*adminpb.CaseReport, len(reports))
	for i, r := range reports {
		out[i] = &adminpb.CaseReport{
			Id:          r.ID.String(),
			Category:    rpc.EnumToProto[commonpb.PolicyCategory](r.Category),
			Description: r.Description,
			Outcome:     outcomePB(r.Outcome),
			CreateTime:  timestamppb.New(r.CreatedAt),
			Supplements: supplementsPB(r.Submissions),
		}
		if r.ReporterStoreID > 0 {
			out[i].Reporter = &adminpb.CaseReport_ReporterStoreId{ReporterStoreId: rpc.FormatID(r.ReporterStoreID)}
		} else {
			out[i].Reporter = &adminpb.CaseReport_ReporterBuyerId{ReporterBuyerId: rpc.FormatID(r.ReporterBuyerID)}
		}
	}
	return out
}

func supplementsPB(submissions []moderation.Submission) []*adminpb.CaseReportSubmission {
	var out []*adminpb.CaseReportSubmission
	for _, s := range submissions {
		if s.Seq == 0 {
			continue
		}
		out = append(out, &adminpb.CaseReportSubmission{
			Category: rpc.EnumToProto[commonpb.PolicyCategory](s.Category), Description: s.Description, CreateTime: timestamppb.New(s.CreatedAt),
		})
	}
	return out
}

func (h *Admin) reportedSnapshot(ctx context.Context, ownerKind string, id uuid.UUID) (*adminpb.ReportedContentSnapshot, int64, error) {
	switch ownerKind {
	case "SOCIAL":
		rows, err := h.owners.Social.EvidenceSnapshotsByIDs(ctx, []uuid.UUID{id})
		if err != nil {
			return nil, 0, err
		}
		if len(rows) != 1 || rows[0].ID != id {
			return nil, 0, nil
		}
		x := rows[0]
		assets := make([]string, len(x.Content.Images))
		for i, image := range x.Content.Images {
			assets[i] = image.SecureAssetID.String()
		}
		storeID := int64(0)
		if x.AuthorKind == "STORE" {
			storeID = x.AuthorID
		}
		return &adminpb.ReportedContentSnapshot{Content: &adminpb.ReportedContentSnapshot_Social{Social: &adminpb.SocialSnapshot{
			AuthorKind: x.AuthorKind, AuthorId: rpc.FormatID(x.AuthorID), Body: x.Content.Body, AssetIds: assets, AuthoredTime: optionalTime(x.Content.AuthoredAt),
		}}}, storeID, nil
	case "BUYER":
		rows, err := h.owners.Buyer.EvidenceSnapshotsByIDs(ctx, []uuid.UUID{id})
		if err != nil {
			return nil, 0, err
		}
		if len(rows) != 1 || rows[0].ID != id {
			return nil, 0, nil
		}
		x := rows[0]
		avatar := ""
		if x.Content.Avatar != nil {
			avatar = x.Content.Avatar.SecureAssetID.String()
		}
		return &adminpb.ReportedContentSnapshot{Content: &adminpb.ReportedContentSnapshot_Buyer{Buyer: &adminpb.BuyerSnapshot{DisplayName: x.Content.DisplayName, AvatarAssetId: avatar}}}, 0, nil
	case "REVIEW":
		rows, err := h.owners.Review.EvidenceSnapshotsByIDs(ctx, []uuid.UUID{id})
		if err != nil {
			return nil, 0, err
		}
		if len(rows) != 1 || rows[0].ID != id {
			return nil, 0, nil
		}
		x := rows[0]
		if string(x.Kind) == "REVIEW_REPLY" {
			return &adminpb.ReportedContentSnapshot{Content: &adminpb.ReportedContentSnapshot_ReviewReply{ReviewReply: &adminpb.ReviewReplySnapshot{
				StoreId: rpc.FormatID(x.StoreID), ReviewId: x.ContentID.String(), ReviewerId: rpc.FormatID(x.Content.ReviewerID), Body: x.Content.Body, AuthoredTime: optionalTime(x.Content.AuthoredAt),
			}}}, x.AuthorID, nil
		}
		assets := make([]string, len(x.Content.Images))
		for i, image := range x.Content.Images {
			assets[i] = image.SecureAssetID.String()
		}
		ratings := [...]int32{0, 1, 2, 3, 4, 5}
		if x.Content.Rating < 1 || x.Content.Rating >= len(ratings) {
			return nil, 0, fmt.Errorf("moderation: invalid review evidence rating %d", x.Content.Rating)
		}
		return &adminpb.ReportedContentSnapshot{Content: &adminpb.ReportedContentSnapshot_Review{Review: &adminpb.ReviewSnapshot{
			AuthorId: rpc.FormatID(x.AuthorID), StoreId: rpc.FormatID(x.StoreID), ProductId: x.Content.ProductID.String(), Rating: ratings[x.Content.Rating], Body: x.Content.Body,
			AssetIds: assets, AuthoredTime: optionalTime(x.Content.AuthoredAt), ReplyBody: x.Content.ReplyBody,
		}}}, 0, nil
	case "IM":
		rows, err := h.owners.IM.EvidenceSnapshotsByIDs(ctx, []uuid.UUID{id})
		if err != nil {
			return nil, 0, err
		}
		if len(rows) != 1 || rows[0].ID != id {
			return nil, 0, nil
		}
		x := rows[0]
		assets := make([]string, len(x.Content.Images))
		for i, image := range x.Content.Images {
			assets[i] = image.SecureAssetID.String()
		}
		out := &adminpb.ChatSnapshot{
			AuthorKind: x.AuthorKind, AuthorId: rpc.FormatID(x.AuthorID), Body: x.Content.Body, AssetIds: assets, AuthoredTime: optionalTime(x.Content.AuthoredAt),
			ConversationId: x.Content.ConversationID.String(), Seq: x.Content.Seq, Context: make([]*adminpb.ChatContextMessage, len(x.Content.Context)),
		}
		for i, m := range x.Content.Context {
			assetIDs := make([]string, len(m.Images))
			for j, image := range m.Images {
				assetIDs[j] = image.SecureAssetID.String()
			}
			out.Context[i] = &adminpb.ChatContextMessage{
				Seq: m.Seq, SenderKind: m.SenderKind, SenderId: rpc.FormatID(m.SenderID), Type: m.Type, Body: m.Body, AssetIds: assetIDs,
				SendTime: timestamppb.New(m.SentAt), Hidden: m.Hidden, Erased: m.Erased,
			}
		}
		storeID := int64(0)
		if x.AuthorKind == "STORE" {
			storeID = x.AuthorID
		}
		return &adminpb.ReportedContentSnapshot{Content: &adminpb.ReportedContentSnapshot_Chat{Chat: out}}, storeID, nil
	default:
		return nil, 0, nil
	}
}

func optionalTime(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}
