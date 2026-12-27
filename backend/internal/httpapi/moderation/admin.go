package moderation

import (
	"context"
	"errors"
	"fmt"
	"time"

	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1/moderationv1alpha1connect"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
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
	ReverseHide(ctx context.Context, in moderation.ReverseInput) (moderation.CaseDetail, error)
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
	listPaths    = rpc.FieldPaths{"State": "state", "TargetKind": "target_kind"}
	reversePaths = rpc.FieldPaths{"CaseID": "id", "Reason": "reason"}
	decidePaths  = rpc.FieldPaths{
		"CaseID": "id", "Version": "etag", "Decision": "decision", "Category": "category", "Action": "action",
		"Text": "reason", "Severity": "severity",
	}
)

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
	d.Case = latestReportRef(d.Case, d.Reports)
	d.Case.StoreID = nil
	caseValue := casePB(d.Case)
	var snapshot *adminpb.ReportedContentSnapshot
	if len(d.Reports) > 0 {
		var storeID int64
		snapshot, storeID, err = h.reportedSnapshot(ctx, d.Reports[len(d.Reports)-1])
		if err != nil {
			return nil, err
		}
		if storeID > 0 {
			d.Case.StoreID = &storeID
			value := rpc.FormatID(storeID)
			caseValue.StoreId = &value
		}
	}
	return connect.NewResponse(&adminpb.GetCaseResponse{Case: caseValue, Reports: reportsPB(d.Reports), Snapshot: snapshot}), nil
}

func (h *Admin) ReverseHide(ctx context.Context, req *connect.Request[adminpb.ReverseHideRequest]) (*connect.Response[adminpb.ReverseHideResponse], error) {
	admin, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseUUID("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	d, err := h.cases.ReverseHide(ctx, moderation.ReverseInput{
		CaseID: id, Actor: adminaudit.Actor{AdminID: admin, Action: req.Spec().Procedure}, Reason: req.Msg.GetReason(),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, reversePaths)
	}
	d.Case = latestReportRef(d.Case, d.Reports)
	if err := h.annotateStoreIDs(ctx, []*moderation.Case{&d.Case}); err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.ReverseHideResponse{Case: casePB(d.Case), Reports: reportsPB(d.Reports)}), nil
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
	d, err := h.cases.DecideCase(ctx, moderation.DecideInput{
		CaseID: id, Version: version, Actor: adminaudit.Actor{AdminID: admin, Action: req.Spec().Procedure},
		Decision: rpc.EnumFromProto[moderation.Decision](msg.GetDecision()),
		Category: rpc.EnumFromProto[policy.Category](msg.GetCategory()),
		Action:   rpc.EnumFromProto[moderation.Action](msg.GetAction()),
		Text:     msg.GetReason(),
		Severity: rpc.EnumFromProto[string](msg.GetSeverity()),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, decidePaths)
	}
	d.Case = latestReportRef(d.Case, d.Reports)
	if err := h.annotateStoreIDs(ctx, []*moderation.Case{&d.Case}); err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.DecideCaseResponse{Case: casePB(d.Case), Reports: reportsPB(d.Reports)}), nil
}

func latestReportRef(c moderation.Case, reports []moderation.Report) moderation.Case {
	c.StoreID = nil
	if len(reports) > 0 {
		latest := reports[len(reports)-1]
		c.EvidenceOwnerKind = latest.EvidenceOwnerKind
		c.EvidenceSnapshotID = latest.EvidenceSnapshotID
	}
	return c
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
	if c.MeasureID != nil {
		id := c.MeasureID.String()
		out.MeasureId = &id
	}
	if c.StoreID != nil {
		id := rpc.FormatID(*c.StoreID)
		out.StoreId = &id
	}
	if c.Decision != nil {
		out.Decision = rpc.EnumToProto[adminpb.CaseDecision](*c.Decision)
	}
	if c.Category != nil {
		out.Category = rpc.EnumToProto[commonpb.PolicyCategory](*c.Category)
	}
	if c.Action != nil {
		out.Action = rpc.EnumToProto[adminpb.CaseAction](*c.Action)
	}
	if c.Reversal != nil {
		out.Reversal = &adminpb.CaseReversal{ReverseTime: timestamppb.New(c.Reversal.At), ReversedBy: rpc.FormatID(c.Reversal.AdminID), Reason: c.Reversal.Reason}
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

func reportsPB(reports []moderation.Report) []*adminpb.CaseReport {
	out := make([]*adminpb.CaseReport, len(reports))
	for i, r := range reports {
		out[i] = &adminpb.CaseReport{
			Id:          r.ID.String(),
			Category:    rpc.EnumToProto[commonpb.PolicyCategory](r.Category),
			Description: r.Description,
			Outcome:     outcomePB(r.Outcome),
			CreateTime:  timestamppb.New(r.CreatedAt),
		}
		if r.ReporterStoreID > 0 {
			out[i].Reporter = &adminpb.CaseReport_ReporterStoreId{ReporterStoreId: rpc.FormatID(r.ReporterStoreID)}
		} else {
			out[i].Reporter = &adminpb.CaseReport_ReporterBuyerId{ReporterBuyerId: rpc.FormatID(r.ReporterBuyerID)}
		}
	}
	return out
}

func (h *Admin) reportedSnapshot(ctx context.Context, report moderation.Report) (*adminpb.ReportedContentSnapshot, int64, error) {
	id := report.EvidenceSnapshotID
	switch report.EvidenceOwnerKind {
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
