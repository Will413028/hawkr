package moderation

import (
	"context"
	"time"

	"connectrpc.com/connect"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1/moderationv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

var (
	markReportPaths         = rpc.FieldPaths{"ReportID": "report_id", "Mark": "mark"}
	changeSeverityPaths     = rpc.FieldPaths{"Severity": "severity", "Note": "note"}
	createNotePaths         = rpc.FieldPaths{"CaseID": "case_id", "Body": "note.body"}
	createInquiryPaths      = rpc.FieldPaths{"CaseID": "case_id", "Kind": "kind", "Message": "message", "DueAt": "due_time", "RequestID": "request_id"}
	recordInquiryReplyPaths = rpc.FieldPaths{"Channel": "channel", "ReceivedAt": "receive_time", "Body": "body", "EvidenceTokens[]": "evidence_tokens[]"}
)

func (h *Admin) MarkReport(ctx context.Context, req *connect.Request[adminpb.MarkReportRequest]) (*connect.Response[adminpb.MarkReportResponse], error) {
	admin, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	reportID, err := rpc.ParseUUID("report_id", msg.GetReportId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	in := moderation.MarkReportInput{ReportID: reportID, Version: version, Actor: adminaudit.Actor{AdminID: admin, Action: req.Spec().Procedure}}
	if _, clearing := msg.GetChange().(*adminpb.MarkReportRequest_Clear); !clearing || !msg.GetClear() {
		mark := rpc.EnumFromProto[moderation.ReportMark](msg.GetMark())
		in.Mark = &mark
	}
	d, err := h.work.MarkReport(ctx, in)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, markReportPaths)
	}
	return connect.NewResponse(&adminpb.MarkReportResponse{Case: casePB(d.Case), Reports: reportsPB(d.Case, d.Reports)}), nil
}

func (h *Admin) ChangeCaseSeverity(ctx context.Context, req *connect.Request[adminpb.ChangeCaseSeverityRequest]) (*connect.Response[adminpb.ChangeCaseSeverityResponse], error) {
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
	c, err := h.work.ChangeCaseSeverity(ctx, moderation.ChangeSeverityInput{
		CaseID: id, Version: version, Actor: adminaudit.Actor{AdminID: admin, Action: req.Spec().Procedure},
		Severity: rpc.EnumFromProto[policy.Severity](msg.GetSeverity()), Note: msg.GetNote(),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, changeSeverityPaths)
	}
	return connect.NewResponse(&adminpb.ChangeCaseSeverityResponse{Case: casePB(c)}), nil
}

func (h *Admin) CreateCaseNote(ctx context.Context, req *connect.Request[adminpb.CreateCaseNoteRequest]) (*connect.Response[adminpb.CreateCaseNoteResponse], error) {
	admin, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseUUID("case_id", req.Msg.GetCaseId())
	if err != nil {
		return nil, err
	}
	note, err := h.work.CreateCaseNote(ctx, moderation.CreateCaseNoteInput{CaseID: id, AdminID: admin, Action: req.Spec().Procedure, Body: req.Msg.GetNote().GetBody()})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, createNotePaths)
	}
	return connect.NewResponse(&adminpb.CreateCaseNoteResponse{Note: httpseller.ToNote(note)}), nil
}

func (h *Admin) ListCaseNotes(ctx context.Context, req *connect.Request[adminpb.ListCaseNotesRequest]) (*connect.Response[adminpb.ListCaseNotesResponse], error) {
	msg := req.Msg
	id, err := rpc.ParseUUID("case_id", msg.GetCaseId())
	if err != nil {
		return nil, err
	}
	scope := rpc.FilterScope(moderationv1alpha1connect.ModerationAdminServiceListCaseNotesProcedure, msg.GetCaseId())
	after, err := rpc.ValidCursor[moderation.NoteCursor](scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.work.CaseNotes(ctx, moderation.CaseNoteListInput{CaseID: id, PageSize: msg.GetPageSize(), After: after})
	if err != nil {
		return nil, err
	}
	out := &adminpb.ListCaseNotesResponse{Notes: make([]*adminpb.GovernanceNote, len(page.Items))}
	for i, n := range page.Items {
		out.Notes[i] = httpseller.ToNote(n)
	}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}

func (h *Admin) CreateCaseInquiry(ctx context.Context, req *connect.Request[adminpb.CreateCaseInquiryRequest]) (*connect.Response[adminpb.CreateCaseInquiryResponse], error) {
	admin, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	caseID, err := rpc.ParseUUID("case_id", msg.GetCaseId())
	if err != nil {
		return nil, err
	}
	reqID, err := rpc.ParseRequestID(msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	result, err := h.work.CreateCaseInquiry(ctx, moderation.CreateCaseInquiryInput{
		CaseID: caseID, AdminID: admin, Action: req.Spec().Procedure, Kind: rpc.EnumFromProto[moderation.InquiryKind](msg.GetKind()), Message: msg.GetMessage(),
		DueAt: httpseller.OptionalTime(msg.GetDueTime()), RequestID: reqID,
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, createInquiryPaths)
	}
	return connect.NewResponse(&adminpb.CreateCaseInquiryResponse{Inquiry: httpseller.ToCaseInquiry(result.Inquiry), Case: casePB(result.Case)}), nil
}

func (h *Admin) ListCaseInquiries(ctx context.Context, req *connect.Request[adminpb.ListCaseInquiriesRequest]) (*connect.Response[adminpb.ListCaseInquiriesResponse], error) {
	msg := req.Msg
	caseID, err := rpc.ParseUUID("case_id", msg.GetCaseId())
	if err != nil {
		return nil, err
	}
	scope := rpc.FilterScope(moderationv1alpha1connect.ModerationAdminServiceListCaseInquiriesProcedure, msg.GetCaseId())
	after, err := rpc.ValidCursor[moderation.InquiryCursor](scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.work.CaseInquiries(ctx, moderation.CaseInquiryListInput{CaseID: caseID, PageSize: msg.GetPageSize(), After: after})
	if err != nil {
		return nil, err
	}
	out := &adminpb.ListCaseInquiriesResponse{Inquiries: make([]*adminpb.CaseInquiry, len(page.Items))}
	for i, item := range page.Items {
		out.Inquiries[i] = httpseller.ToCaseInquiry(item)
	}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}

func (h *Admin) RecordCaseInquiryReply(ctx context.Context, req *connect.Request[adminpb.RecordCaseInquiryReplyRequest]) (*connect.Response[adminpb.RecordCaseInquiryReplyResponse], error) {
	admin, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	id, err := rpc.ParseUUID("id", msg.GetId())
	if err != nil {
		return nil, err
	}
	var received time.Time
	if t := httpseller.OptionalTime(msg.GetReceiveTime()); t != nil {
		received = *t
	}
	result, err := h.work.RecordCaseInquiryReply(ctx, moderation.RecordCaseInquiryReplyInput{
		InquiryID: id, AdminID: admin, Action: req.Spec().Procedure, Channel: rpc.EnumFromProto[moderation.InquiryReplyChannel](msg.GetChannel()),
		ReceivedAt: received, Body: msg.GetBody(), EvidenceTokens: msg.GetEvidenceTokens(),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, recordInquiryReplyPaths)
	}
	return connect.NewResponse(&adminpb.RecordCaseInquiryReplyResponse{
		Inquiry: httpseller.ToCaseInquiry(result.Inquiry), Case: casePB(result.Case), AlreadyRecorded: result.AlreadyRecorded,
	}), nil
}

func (h *Admin) WithdrawCaseInquiry(ctx context.Context, req *connect.Request[adminpb.WithdrawCaseInquiryRequest]) (*connect.Response[adminpb.WithdrawCaseInquiryResponse], error) {
	admin, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseUUID("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	result, err := h.work.WithdrawCaseInquiry(ctx, moderation.WithdrawCaseInquiryInput{InquiryID: id, AdminID: admin, Action: req.Spec().Procedure})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.WithdrawCaseInquiryResponse{
		Inquiry: httpseller.ToCaseInquiry(result.Inquiry), Case: casePB(result.Case), AlreadyWithdrawn: result.AlreadyWithdrawn,
	}), nil
}
