package moderation

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	modsharedpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	httpcatalog "github.com/Will413028/hawkr/backend/internal/httpapi/catalog"
	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1/moderationv1connect"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/evidencepb"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/measurepb"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

type Cases interface {
	Cases(ctx context.Context, f moderation.CaseFilter, after *moderation.CaseCursor, size int32) (moderation.CasePage, error)
	Case(ctx context.Context, id ids.CaseID) (moderation.CaseDetail, error)
	CaseReports(ctx context.Context, in moderation.CaseReportListInput) (moderation.CaseReportPage, error)
	DecideCase(ctx context.Context, in moderation.DecideInput) (moderation.CaseDetail, error)
	ReportEntries(ctx context.Context, f moderation.ReportEntryFilter, after *moderation.ReportCursor, size int32) (moderation.ReportEntryPage, error)
	CreatableMeasureKinds(ctx context.Context, c moderation.Case) ([]moderation.MeasureKind, error)
	LiveBuyerAccountID(ctx context.Context, buyerID ids.BuyerID) (ids.AccountID, error)
	ActiveTakedownOfContent(context.Context, contentkind.ContentRef) (*ids.MeasureID, error)
}

type Accounts interface {
	Accounts(ctx context.Context, ids []ids.AccountID) ([]identity.Account, error)
}

type CaseWork interface {
	MarkReport(ctx context.Context, in moderation.MarkReportInput) (moderation.CaseDetail, error)
	ChangeCaseSeverity(ctx context.Context, in moderation.ChangeSeverityInput) (moderation.Case, error)
	CreateCaseNote(ctx context.Context, in moderation.CreateCaseNoteInput) (moderation.GovernanceNote, error)
	CaseNotes(ctx context.Context, in moderation.CaseNoteListInput) (moderation.NotePage, error)
	CreateCaseInquiry(ctx context.Context, in moderation.CreateCaseInquiryInput) (moderation.CreateInquiryResult, error)
	CaseInquiries(ctx context.Context, in moderation.CaseInquiryListInput) (moderation.AdminInquiryPage, error)
	RecordCaseInquiryReply(ctx context.Context, in moderation.RecordCaseInquiryReplyInput) (moderation.RecordInquiryReplyResult, error)
	WithdrawCaseInquiry(ctx context.Context, in moderation.WithdrawCaseInquiryInput) (moderation.WithdrawInquiryResult, error)
}

type CatalogEvidence interface {
	EvidenceSnapshotsByIDs(context.Context, []uuid.UUID) ([]catalog.EvidenceSnapshot, error)
}

type SellerEvidence interface {
	EvidenceSnapshotsByIDs(context.Context, []uuid.UUID) ([]seller.EvidenceSnapshot, error)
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
	Social  SocialEvidence
	Buyer   BuyerEvidence
	Review  ReviewEvidence
	IM      IMEvidence
	Catalog CatalogEvidence
	Seller  SellerEvidence
}

type Admin struct {
	cases     Cases
	work      CaseWork
	owners    EvidenceOwners
	sanctions Sanctions
	contents  ContentOwners
	links     measurepb.ContentSource
	images    rpc.Images
	accounts  Accounts
}

var _ moderationv1connect.ModerationAdminServiceHandler = (*Admin)(nil)

type AdminDeps struct {
	Module        *moderation.Module
	Evidence      EvidenceOwners
	ContentOwners *social.Module
	Links         *measurepb.OwnerContents
	Accounts      Accounts
	Images        rpc.Images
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
	if d.Accounts == nil {
		return nil, errors.New("moderation admin：需要 Accounts")
	}
	if d.Images.IsZero() {
		return nil, errors.New("moderation admin：需要 Images")
	}
	return &Admin{images: d.Images, cases: d.Module, work: d.Module, owners: d.Evidence, sanctions: d.Module, contents: d.ContentOwners, links: d.Links, accounts: d.Accounts}, nil
}

var (
	listPaths   = rpc.FieldPaths{"State": "state", "TargetKinds": "target_kinds", "Order": "order", "Severities": "severities", "Categories": "categories"}
	decidePaths = rpc.FieldPaths{"CaseID": "id", "Version": "etag", "Decision": "decision", "Note": "note", "Action": "measure"}

	decideWarningPaths     = decideBuyerPaths("warning")
	decideRestrictionPaths = decideBuyerPaths("restriction")
	decideSuspensionPaths  = decideBuyerPaths("suspension")
	decideTakedownPaths    = decideActionPaths("measure", "measure.content_takedown", "measure.reason", rpc.FieldPaths{
		"Submission": "measure.content_takedown.submission", "SeenSnapshotID": "measure.content_takedown.snapshot_id",
		"Images": "measure.content_takedown.violating_images", "Takedown.Contents[].Images": "measure.content_takedown.violating_images",
	})
	decideBuyerTakedownPaths = decideActionPaths("measure", "measure.buyer_content_takedown", "measure.reason", nil)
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
	filter, scope, err := caseFilter(req.Msg)
	if err != nil {
		return nil, err
	}
	after, err := rpc.ValidCursor[moderation.CaseCursor](scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.cases.Cases(ctx, filter, after, req.Msg.GetPageSize())
	if err != nil {
		return nil, rpc.WithFieldPaths(err, listPaths)
	}
	cases, err := h.presentCases(ctx, page.Cases)
	if err != nil {
		return nil, err
	}
	out := &adminpb.ListCasesResponse{Cases: cases}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}

func caseFilter(msg *adminpb.ListCasesRequest) (moderation.CaseFilter, string, error) {
	f := moderation.CaseFilter{
		State:          rpc.EnumFromProto[moderation.CaseState](msg.GetState()),
		AwaitingSeller: msg.GetAwaitingSeller(),
		Order:          rpc.EnumFromProto[moderation.CaseOrder](msg.GetOrder()),
	}
	kinds := make([]string, len(msg.GetTargetKinds()))
	for i, k := range msg.GetTargetKinds() {
		kind := rpc.EnumFromProto[moderation.TargetKind](k)
		f.TargetKinds = append(f.TargetKinds, kind)
		kinds[i] = string(kind)
	}
	slices.Sort(kinds)
	for _, c := range msg.GetCategories() {
		f.Categories = append(f.Categories, rpc.EnumFromProto[policy.Category](c))
	}
	for _, s := range msg.GetSeverities() {
		f.Severities = append(f.Severities, rpc.EnumFromProto[policy.Severity](s))
	}
	var err error
	if raw := msg.GetStoreId(); raw != "" {
		if f.StoreID, err = rpc.ParseEntityID[ids.StoreID]("store_id", raw); err != nil {
			return f, "", err
		}
	}
	if raw := msg.GetBuyerId(); raw != "" {
		if f.BuyerID, err = rpc.ParseEntityID[ids.BuyerID]("buyer_id", raw); err != nil {
			return f, "", err
		}
	}
	scope := rpc.FilterScope(moderationv1connect.ModerationAdminServiceListCasesProcedure,
		string(f.State), strings.Join(slices.Compact(kinds), ","), msg.GetStoreId(), msg.GetBuyerId(), strconv.FormatBool(f.AwaitingSeller), msg.GetOrder().String(),
		sortedScope(f.Categories), sortedScope(f.Severities))
	return f, scope, nil
}

func (h *Admin) GetCase(ctx context.Context, req *connect.Request[adminpb.GetCaseRequest]) (*connect.Response[adminpb.GetCaseResponse], error) {
	id, err := rpc.ParseEntityUUID[ids.CaseID]("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	d, err := h.cases.Case(ctx, id)
	if err != nil {
		return nil, err
	}
	snapshots, err := h.snapshots(ctx, d.Snapshots)
	if err != nil {
		return nil, err
	}
	if err := h.markCaseSnapshots(ctx, d, snapshots); err != nil {
		return nil, err
	}
	cases, err := h.presentCases(ctx, []moderation.Case{d.Case})
	if err != nil {
		return nil, err
	}
	kinds, err := h.cases.CreatableMeasureKinds(ctx, d.Case)
	if err != nil {
		return nil, err
	}
	var creatable []adminpb.MeasureKind
	for _, k := range kinds {
		creatable = append(creatable, rpc.EnumToProto[adminpb.MeasureKind](k))
	}
	if !d.Case.SubjectBuyerID.IsZero() {
		accountID, err := h.cases.LiveBuyerAccountID(ctx, d.Case.SubjectBuyerID)
		if err != nil {
			return nil, err
		}
		if !accountID.IsZero() {
			cases[0].AccountId = accountID.String()
		}
	}
	takedownActive := false
	if d.Case.Target.Kind.TakedownAcceptsSubmission() {
		measureID, err := h.cases.ActiveTakedownOfContent(ctx, contentkind.ContentRef{Kind: contentkind.Kind(d.Case.Target.Kind), ID: d.Case.Target.ContentID})
		if err != nil {
			return nil, err
		}
		takedownActive = measureID != nil
	}
	return connect.NewResponse(&adminpb.GetCaseResponse{
		ContentTakedownActive: takedownActive, Case: cases[0], Snapshots: snapshots, Findings: findingsPB(d.Findings), Measures: caseMeasuresPB(d.Measures),
		CanCreateMeasure: len(kinds) > 0, CreatableMeasureKinds: creatable,
	}), nil
}

func (h *Admin) ListCaseReports(ctx context.Context, req *connect.Request[adminpb.ListCaseReportsRequest]) (*connect.Response[adminpb.ListCaseReportsResponse], error) {
	msg := req.Msg
	id, err := rpc.ParseEntityUUID[ids.CaseID]("case_id", msg.GetCaseId())
	if err != nil {
		return nil, err
	}
	scope := rpc.FilterScope(moderationv1connect.ModerationAdminServiceListCaseReportsProcedure, msg.GetCaseId())
	after, err := rpc.ValidCursor[moderation.ReportCursor](scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.cases.CaseReports(ctx, moderation.CaseReportListInput{CaseID: id, PageSize: msg.GetPageSize(), After: after})
	if err != nil {
		return nil, err
	}
	out := &adminpb.ListCaseReportsResponse{Reports: reportsPB(page.Case, page.Items)}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}

func (h *Admin) DecideCase(ctx context.Context, req *connect.Request[adminpb.DecideCaseRequest]) (*connect.Response[adminpb.DecideCaseResponse], error) {
	admin, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	id, err := rpc.ParseEntityUUID[ids.CaseID]("id", msg.GetId())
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
	if ref := msg.GetMeasure().GetContentTakedown().GetSubmission(); ref != nil {
		reportID, err := rpc.ParseEntityUUID[ids.ReportID]("measure.content_takedown.submission.report_id", ref.GetReportId())
		if err != nil {
			return nil, err
		}
		in.Submission = &moderation.SubmissionRef{ReportID: reportID, Seq: ref.GetSeq()}
	}
	spec := msg.GetMeasure().GetContentTakedown()
	if in.Images, err = imageChoice("measure.content_takedown.violating_images", spec.GetViolatingImages()); err != nil {
		return nil, err
	}
	if raw := spec.GetSnapshotId(); raw != "" {
		snapshot, err := rpc.ParseUUID("measure.content_takedown.snapshot_id", raw)
		if err != nil {
			return nil, err
		}
		in.SeenSnapshotID = &snapshot
	}
	d, err := h.cases.DecideCase(ctx, in)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, paths)
	}
	return connect.NewResponse(&adminpb.DecideCaseResponse{Case: casePB(d.Case)}), nil
}

const unsetAction = moderation.Action("UNSPECIFIED")

func decideAction(msg *adminpb.DecideCaseRequest, in *moderation.DecideInput) rpc.FieldPaths {
	action := msg.GetMeasure()
	if action == nil {
		return decidePaths
	}
	in.Action, in.Text = unsetAction, action.GetReason()
	switch target := action.GetTarget().(type) {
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
	case *adminpb.CaseMeasureAction_BuyerContentTakedown:
		in.Action = moderation.ActionBuyerTakedown
		in.Category = rpc.EnumFromProto[policy.Category](target.BuyerContentTakedown.GetCategory())
		in.Severity = rpc.EnumFromProto[string](target.BuyerContentTakedown.GetSeverity())
		return decideBuyerTakedownPaths
	case *adminpb.CaseMeasureAction_ContentTakedown:
		in.Action = moderation.ActionTakedown
		in.Category = rpc.EnumFromProto[policy.Category](target.ContentTakedown.GetCategory())
		in.Severity = rpc.EnumFromProto[string](target.ContentTakedown.GetSeverity())
		return decideTakedownPaths
	}
	return decidePaths
}

func buyerPeriod(p *adminpb.BuyerPeriod) (*time.Time, bool) {
	return rpc.OptionalTime(p.GetEndTime()), p.GetUntilLifted()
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
	if !c.SubjectStoreID.IsZero() {
		id := c.SubjectStoreID.String()
		out.StoreId = &id
	}
	if !c.SubjectBuyerID.IsZero() {
		id := c.SubjectBuyerID.String()
		out.BuyerId = &id
	}
	out.Severity = rpc.EnumToProto[modsharedpb.ViolationSeverity](c.Severity)
	out.DueTime = timestamppb.New(c.DueAt)
	if c.SeveritySetAt != nil {
		out.SeveritySetTime = timestamppb.New(*c.SeveritySetAt)
	}
	if c.PausedAt != nil {
		out.PausedTime = timestamppb.New(*c.PausedAt)
	}
	out.Categories, out.SupplementCount = categoriesPB(c.Categories), c.SupplementCount
	out.AwaitingSeller = c.AwaitingSeller
	out.CanDecide, out.CanChangeSeverity, out.CanCreateInquiry = c.Open(), c.Open(), c.CanCreateInquiry()
	if warning := moderation.InquiryWarning(c); warning != "" {
		out.InquiryWarning = &warning
	}
	if c.Decision != nil {
		out.Decision = rpc.EnumToProto[adminpb.CaseDecision](*c.Decision)
	}
	if c.DecisionNote != "" {
		out.DecisionNote = &c.DecisionNote
	}
	if c.DecidedByAdmin != nil {
		out.DecidedBy = c.DecidedByAdmin.String()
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
		status := adminpb.ViolationStatus_VIOLATION_STATUS_REVOKED
		if f.Enforced {
			status = adminpb.ViolationStatus_VIOLATION_STATUS_ENFORCED
		}
		out[i] = &adminpb.CaseFinding{
			Id: f.ID.String(), Category: rpc.EnumToProto[commonpb.PolicyCategory](f.Category),
			Severity: rpc.EnumToProto[modsharedpb.ViolationSeverity](f.Severity), Status: status,
			CreateTime: timestamppb.New(f.CreatedAt),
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
			Kind: rpc.EnumToProto[adminpb.MeasureKind](m.Kind), State: rpc.EnumToProto[modsharedpb.MeasureState](m.State),
		}
		if m.EndsAt != nil {
			out[i].EndTime = timestamppb.New(*m.EndsAt)
		}
		if !m.StoreID.IsZero() {
			out[i].Subject = &adminpb.CaseMeasure_StoreId{StoreId: m.StoreID.String()}
		} else {
			out[i].Subject = &adminpb.CaseMeasure_BuyerId{BuyerId: m.BuyerID.String()}
		}
	}
	return out
}

func reportsPB(c moderation.Case, reports []moderation.Report) []*adminpb.CaseReport {
	out := make([]*adminpb.CaseReport, len(reports))
	for i, r := range reports {
		out[i] = &adminpb.CaseReport{
			Id:          r.ID.String(),
			Outcome:     outcomePB(r.Outcome),
			CreateTime:  timestamppb.New(r.CreatedAt),
			Submissions: caseSubmissionsPB(r),
			CanMark:     c.Open(),
		}
		if r.Mark != "" {
			mark := rpc.EnumToProto[adminpb.ReportMark](r.Mark)
			out[i].Mark = &mark
			out[i].MarkedByAdminId = r.MarkedByAdmin.String()
		}
		if r.MarkedAt != nil {
			out[i].MarkTime = timestamppb.New(*r.MarkedAt)
		}
		if !r.ReporterStoreID.IsZero() {
			out[i].Reporter = &adminpb.CaseReport_ReporterStoreId{ReporterStoreId: r.ReporterStoreID.String()}
		} else {
			out[i].Reporter = &adminpb.CaseReport_ReporterBuyerId{ReporterBuyerId: r.ReporterBuyerID.String()}
		}
	}
	return out
}

func reportAttachmentURI(reportID ids.ReportID, seq, position int32) string {
	return fmt.Sprintf("/api/files/admin/moderation/reports/%s/submissions/%d/evidence/%d", reportID, seq, position)
}

func caseSubmissionsPB(r moderation.Report) []*adminpb.CaseReportSubmission {
	out := make([]*adminpb.CaseReportSubmission, len(r.Submissions))
	for i, s := range r.Submissions {
		out[i] = &adminpb.CaseReportSubmission{
			Seq: s.Seq, Category: rpc.EnumToProto[commonpb.PolicyCategory](s.Category), Description: s.Description, OrderNo: s.OrderNo,
			CreateTime: timestamppb.New(s.CreatedAt),
		}
		if s.EvidenceSnapshotID != uuid.Nil() {
			id := s.EvidenceSnapshotID.String()
			out[i].SnapshotId = &id
		}
		for _, f := range s.Files {
			if f.Cleared {
				out[i].ClearedEvidenceCount++
				continue
			}
			out[i].Evidence = append(out[i].Evidence, &adminpb.Evidence{Position: f.Position, ViewUri: reportAttachmentURI(r.ID, s.Seq, f.Position)})
		}
	}
	return out
}

func (h *Admin) snapshots(ctx context.Context, refs []moderation.CaseSnapshot) ([]*adminpb.ReportedContentSnapshot, error) {
	byOwner := map[string][]uuid.UUID{}
	for _, r := range refs {
		byOwner[r.OwnerKind] = append(byOwner[r.OwnerKind], r.SnapshotID)
	}
	found := map[uuid.UUID]*adminpb.ReportedContentSnapshot{}
	for _, owner := range slices.Sorted(maps.Keys(byOwner)) {
		if err := h.ownerSnapshots(ctx, owner, byOwner[owner], found); err != nil {
			return nil, err
		}
	}
	var out []*adminpb.ReportedContentSnapshot
	for _, r := range refs {
		snapshot, ok := found[r.SnapshotID]
		if !ok {
			continue
		}
		snapshot.Id = r.SnapshotID.String()
		latest := &adminpb.SnapshotSubmission{Ref: &adminpb.CaseSubmissionRef{ReportId: r.ReportID.String(), Seq: r.Seq}, CreateTime: timestamppb.New(r.CreatedAt)}
		if !r.ReporterStoreID.IsZero() {
			latest.Reporter = &adminpb.SnapshotSubmission_ReporterStoreId{ReporterStoreId: r.ReporterStoreID.String()}
		} else {
			latest.Reporter = &adminpb.SnapshotSubmission_ReporterBuyerId{ReporterBuyerId: r.ReporterBuyerID.String()}
		}
		snapshot.LatestSubmission = latest
		out = append(out, snapshot)
	}
	return out, nil
}

func (h *Admin) ownerSnapshots(ctx context.Context, owner string, ids []uuid.UUID, out map[uuid.UUID]*adminpb.ReportedContentSnapshot) error {
	switch owner {
	case "SOCIAL":
		rows, err := h.owners.Social.EvidenceSnapshotsByIDs(ctx, ids)
		if err != nil {
			return err
		}
		for _, x := range rows {
			images := make([]*adminpb.EvidenceImage, len(x.Content.Images))
			for i, image := range x.Content.Images {
				images[i] = evidencepb.Image(x.ID, image.OriginalAssetID, image.SecureAssetID, "", image.RepostDetectable())
			}
			out[x.ID] = &adminpb.ReportedContentSnapshot{Content: &adminpb.ReportedContentSnapshot_Social{Social: &adminpb.SocialSnapshot{
				AuthorKind: x.AuthorKind, AuthorId: x.AuthorID.String(), Body: x.Content.Body, Images: images, AuthoredTime: optionalTime(x.Content.AuthoredAt),
			}}}
		}
	case "BUYER":
		rows, err := h.owners.Buyer.EvidenceSnapshotsByIDs(ctx, ids)
		if err != nil {
			return err
		}
		for _, x := range rows {
			var avatar *adminpb.EvidenceImage
			if x.Content.Avatar != nil {
				avatar = evidencepb.Image(x.ID, x.Content.Avatar.OriginalAssetID, x.Content.Avatar.SecureAssetID, "", false)
			}
			out[x.ID] = &adminpb.ReportedContentSnapshot{Content: &adminpb.ReportedContentSnapshot_Buyer{Buyer: &adminpb.BuyerSnapshot{DisplayName: x.Content.DisplayName, Avatar: avatar}}}
		}
	case "REVIEW":
		rows, err := h.owners.Review.EvidenceSnapshotsByIDs(ctx, ids)
		if err != nil {
			return err
		}
		for _, x := range rows {
			if string(x.Kind) == "REVIEW_REPLY" {
				out[x.ID] = &adminpb.ReportedContentSnapshot{Content: &adminpb.ReportedContentSnapshot_ReviewReply{ReviewReply: &adminpb.ReviewReplySnapshot{
					StoreId: x.StoreID.String(), ReviewId: x.ContentID.String(), ReviewerId: x.Content.ReviewerID.String(), Body: x.Content.Body, AuthoredTime: optionalTime(x.Content.AuthoredAt),
				}}}
				continue
			}
			images := make([]*adminpb.EvidenceImage, len(x.Content.Images))
			for i, image := range x.Content.Images {
				images[i] = evidencepb.Image(x.ID, image.OriginalAssetID, image.SecureAssetID, "", false)
			}
			ratings := [...]int32{0, 1, 2, 3, 4, 5}
			if x.Content.Rating < 1 || x.Content.Rating >= len(ratings) {
				return fmt.Errorf("moderation: invalid review evidence rating %d", x.Content.Rating)
			}
			out[x.ID] = &adminpb.ReportedContentSnapshot{Content: &adminpb.ReportedContentSnapshot_Review{Review: &adminpb.ReviewSnapshot{
				AuthorId: x.AuthorID.String(), StoreId: x.StoreID.String(), ProductId: x.Content.ProductID.String(), Rating: ratings[x.Content.Rating], Body: x.Content.Body,
				Images: images, AuthoredTime: optionalTime(x.Content.AuthoredAt), ReplyBody: x.Content.ReplyBody,
			}}}
		}
	case "IM":
		rows, err := h.owners.IM.EvidenceSnapshotsByIDs(ctx, ids)
		if err != nil {
			return err
		}
		for _, x := range rows {
			images := make([]*adminpb.EvidenceImage, len(x.Content.Images))
			for i, image := range x.Content.Images {
				images[i] = evidencepb.Image(x.ID, image.OriginalAssetID, image.SecureAssetID, "", false)
			}
			chat := &adminpb.ChatSnapshot{
				AuthorKind: x.AuthorKind, AuthorId: x.AuthorID.String(), Body: x.Content.Body, Images: images, AuthoredTime: optionalTime(x.Content.AuthoredAt),
				ConversationId: x.Content.ConversationID.String(), Seq: x.Content.Seq, Context: make([]*adminpb.ChatContextMessage, len(x.Content.Context)),
			}
			for i, m := range x.Content.Context {
				contextImages := make([]*adminpb.EvidenceImage, len(m.Images))
				for j, image := range m.Images {
					contextImages[j] = evidencepb.Image(x.ID, image.OriginalAssetID, image.SecureAssetID, "", false)
				}
				chat.Context[i] = &adminpb.ChatContextMessage{
					Seq: m.Seq, SenderKind: m.SenderKind, SenderId: m.SenderID.String(), Type: m.Type, Body: m.Body, Images: contextImages,
					SendTime: timestamppb.New(m.SentAt), Hidden: m.Hidden, Erased: m.Erased,
				}
			}
			out[x.ID] = &adminpb.ReportedContentSnapshot{Content: &adminpb.ReportedContentSnapshot_Chat{Chat: chat}}
		}
	case "CATALOG":
		rows, err := h.owners.Catalog.EvidenceSnapshotsByIDs(ctx, ids)
		if err != nil {
			return err
		}
		for _, x := range rows {
			product, err := httpcatalog.EvidenceSnapshotPB(x)
			if err != nil {
				return err
			}
			view := &adminpb.ProductSnapshot{Snapshot: product}
			reviewImage := func(i catalog.EvidenceSnapshotImage) *adminpb.EvidenceImage {
				return evidencepb.Image(x.ID, i.OriginalAssetID, i.SecureAssetID, i.Alt, i.RepostDetectable())
			}
			for _, item := range x.Content.Gallery {
				view.Gallery = append(view.Gallery, reviewImage(item))
			}
			for _, block := range x.Content.Description {
				if block.Image != nil {
					view.DescriptionImages = append(view.DescriptionImages, reviewImage(*block.Image))
				}
			}
			out[x.ID] = &adminpb.ReportedContentSnapshot{Content: &adminpb.ReportedContentSnapshot_Product{Product: view}}
		}
	case "SELLER":
		rows, err := h.owners.Seller.EvidenceSnapshotsByIDs(ctx, ids)
		if err != nil {
			return err
		}
		for _, x := range rows {
			store := &adminpb.StoreSnapshot{
				StoreId: x.StoreID.String(), CaptureTime: timestamppb.New(x.CapturedAt), StoreName: x.Content.StoreName, Description: x.Content.Description,
				Prize: x.Content.Prize, WebsiteUrl: x.Content.WebsiteURL, RegionCode: x.Content.RegionCode, AdministrativeArea: x.Content.AdministrativeArea, Locality: x.Content.Locality,
			}
			if x.Content.Logo != nil {
				store.Logo = evidencepb.Image(x.ID, x.Content.Logo.OriginalAssetID, x.Content.Logo.SecureAssetID, "", false)
			}
			if x.Content.Cover != nil {
				store.Cover = evidencepb.Image(x.ID, x.Content.Cover.OriginalAssetID, x.Content.Cover.SecureAssetID, "", false)
			}
			out[x.ID] = &adminpb.ReportedContentSnapshot{Content: &adminpb.ReportedContentSnapshot_Store{Store: store}}
		}
	}
	return nil
}

func optionalTime(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}
