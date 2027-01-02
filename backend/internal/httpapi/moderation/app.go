package moderation

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1/moderationv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	sellermod "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Reports interface {
	SubmitReport(ctx context.Context, in moderation.SubmitInput) (moderation.SubmitResult, error)
	CountsTowardReportLimit(ctx context.Context, in moderation.SubmitInput) (bool, error)
	MyReport(ctx context.Context, buyerID ids.BuyerID, id ids.ReportID) (moderation.MyReport, error)
	MyReports(ctx context.Context, buyerID ids.BuyerID, after *moderation.ReportCursor, size int32) (moderation.ReportPage, error)
	MyStoreReports(ctx context.Context, storeID ids.StoreID, after *moderation.ReportCursor, size int32) (moderation.ReportPage, error)
}

type quota struct {
	limit  int
	window time.Duration
}

var reportQuotas = []quota{{limit: 5, window: 10 * time.Minute}, {limit: 10, window: time.Hour}}

type Messages interface {
	MessageParties(ctx context.Context, messageID uuid.UUID) (im.ConversationParties, error)
}

type App struct {
	enforcements Enforcements
	hidden       HiddenOwners
	reports      Reports
	caller       rpc.Caller
	messages     Messages
	limiter      rpc.Limiter
	log          *slog.Logger
}

var _ moderationv1connect.ModerationAppServiceHandler = (*App)(nil)

func NewApp(reports Reports, caller rpc.Caller, messages Messages, enforcements Enforcements, hidden HiddenOwners, limiter rpc.Limiter, log *slog.Logger) (*App, error) {
	if limiter == nil {
		return nil, errors.New("httpapi/moderation：檢舉的帳號額度需要 limiter")
	}
	if err := rpc.CheckSellerDeclarations("httpapi/moderation", declarations, serviceDescriptor()); err != nil {
		return nil, err
	}
	return &App{reports: reports, caller: caller, messages: messages, enforcements: enforcements, hidden: hidden, limiter: limiter, log: log}, nil
}

var submitPaths = rpc.FieldPaths{
	"Target": "target", "Category": "category", "Description": "description", "RequestID": "request_id", "OrderNo": "order_no", "EvidenceTokens": "evidence_staged_tokens", "EvidenceTokens[]": "evidence_staged_tokens[]",
}

func target(t *pb.ReportTarget) (moderation.Target, error) {
	kind := rpc.EnumFromProto[moderation.TargetKind](t.GetKind())
	if kind == "" {
		return moderation.Target{}, rpc.DeveloperFieldError("target.kind", "target.kind must be a valid target kind")
	}
	switch kind {
	case moderation.TargetBuyer:
		id, err := rpc.ParseEntityID[ids.BuyerID]("target.id", t.GetId())
		return moderation.Target{Kind: kind, BuyerID: id}, err
	case moderation.TargetStore:
		id, err := rpc.ParseEntityID[ids.StoreID]("target.id", t.GetId())
		return moderation.Target{Kind: kind, StoreID: id}, err
	case moderation.TargetPost, moderation.TargetComment, moderation.TargetForumEntry, moderation.TargetReview, moderation.TargetChatMessage, moderation.TargetReviewReply, moderation.TargetProduct:
	}
	id, err := rpc.ParseUUID("target.id", t.GetId())
	return moderation.Target{Kind: kind, ContentID: id}, err
}

func targetPB(t moderation.Target) *pb.ReportTarget {
	id := t.ContentID.String()
	switch t.Kind {
	case moderation.TargetBuyer:
		id = t.BuyerID.String()
	case moderation.TargetStore:
		id = t.StoreID.String()
	case moderation.TargetPost, moderation.TargetComment, moderation.TargetForumEntry, moderation.TargetReview, moderation.TargetChatMessage, moderation.TargetReviewReply, moderation.TargetProduct:
	}
	return &pb.ReportTarget{Kind: rpc.EnumToProto[commonpb.SubjectKind](t.Kind), Id: id}
}

func (h *App) SubmitReport(ctx context.Context, req *connect.Request[pb.SubmitReportRequest]) (*connect.Response[pb.SubmitReportResponse], error) {
	t, err := target(req.Msg.GetTarget())
	if err != nil {
		return nil, err
	}
	var reporter moderation.SubmitInput
	if t.Kind == moderation.TargetChatMessage {
		reporter, err = h.chatReporter(ctx, t.ContentID)
	} else {
		reporter.ReporterBuyerID, err = h.caller.Buyer(ctx)
	}
	if err != nil {
		return nil, err
	}
	requestID, err := rpc.ParseRequestID(req.Msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	reporter.Target = t
	reporter.Category = rpc.EnumFromProto[policy.Category](req.Msg.GetCategory())
	reporter.Description = req.Msg.GetDescription()
	reporter.OrderNo = req.Msg.GetOrderNo()
	reporter.EvidenceTokens = req.Msg.GetEvidenceStagedTokens()
	reporter.RequestID = requestID
	acct, err := h.caller.Account(ctx)
	if err != nil {
		return nil, err
	}
	res, err := h.submit(ctx, acct.AccountID, reporter)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.SubmitReportResponse{
		ReportId:     res.Report.ID.String(),
		CreateTime:   timestamppb.New(res.Report.CreatedAt),
		Supplemented: res.Supplemented,
	}), nil
}

func (h *App) submit(ctx context.Context, accountID ids.AccountID, in moderation.SubmitInput) (moderation.SubmitResult, error) {
	if err := h.countReport(ctx, accountID, in); err != nil {
		return moderation.SubmitResult{}, rpc.WithFieldPaths(err, submitPaths)
	}
	res, err := h.reports.SubmitReport(ctx, in)
	if err != nil {
		return moderation.SubmitResult{}, rpc.WithFieldPaths(err, submitPaths)
	}
	return res, nil
}

func (h *App) countReport(ctx context.Context, accountID ids.AccountID, in moderation.SubmitInput) error {
	counts, err := h.reports.CountsTowardReportLimit(ctx, in)
	if err != nil || !counts {
		return err
	}
	limits := make([]rpc.Limit, len(reportQuotas))
	for i, q := range reportQuotas {
		limits[i] = rpc.Limit{
			Key:   "report|" + q.window.String() + "|" + accountID.String(),
			Quota: q.limit, Window: q.window,
		}
	}
	if ok, wait := h.limiter.Allow(limits...); !ok {
		return apperr.ForUser(apperr.KindResourceExhausted, text.SellerReportTooFrequent(uitext.LocaleFrom(ctx))).WithRetryAfter(wait)
	}
	return nil
}

func (h *App) GetMyReport(ctx context.Context, req *connect.Request[pb.GetMyReportRequest]) (*connect.Response[pb.GetMyReportResponse], error) {
	buyerID, err := h.caller.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.ReportID]("report_id", req.Msg.GetReportId())
	if err != nil {
		return nil, err
	}
	r, err := h.reports.MyReport(ctx, buyerID, id)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.GetMyReportResponse{
		Report: reportItemPB(r.Item), Submissions: submissionsPB(r), CanSupplement: r.CanSupplement, SupplementMax: moderation.MaxSupplements,
	}), nil
}

func (h *App) AddReportSupplement(ctx context.Context, req *connect.Request[pb.AddReportSupplementRequest]) (*connect.Response[pb.AddReportSupplementResponse], error) {
	acct, err := h.caller.Account(ctx)
	if err != nil {
		return nil, err
	}
	buyerID, err := h.caller.BuyerOf(ctx, acct.AccountID)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.ReportID]("report_id", req.Msg.GetReportId())
	if err != nil {
		return nil, err
	}
	requestID, err := rpc.ParseRequestID(req.Msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	mine, err := h.reports.MyReport(ctx, buyerID, id)
	if err != nil {
		return nil, err
	}
	if _, err := h.submit(ctx, acct.AccountID, moderation.SubmitInput{
		ReporterBuyerID: buyerID, Target: mine.Item.Target, ReportID: &id, RequestID: requestID,
		Category: rpc.EnumFromProto[policy.Category](req.Msg.GetCategory()), Description: req.Msg.GetDescription(), EvidenceTokens: req.Msg.GetEvidenceStagedTokens(),
	}); err != nil {
		return nil, err
	}
	mine, err = h.reports.MyReport(ctx, buyerID, id)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.AddReportSupplementResponse{
		Report: reportItemPB(mine.Item), Submissions: submissionsPB(mine), CanSupplement: mine.CanSupplement, SupplementMax: moderation.MaxSupplements,
	}), nil
}

func submissionsPB(r moderation.MyReport) []*pb.MyReportSubmission {
	out := make([]*pb.MyReportSubmission, len(r.Item.Report.Submissions))
	for i, s := range r.Item.Report.Submissions {
		out[i] = &pb.MyReportSubmission{
			Category: rpc.EnumToProto[commonpb.PolicyCategory](s.Category), Description: s.Description, OrderNo: s.OrderNo,
			CreateTime: timestamppb.New(s.CreatedAt), EvidenceCount: r.EvidenceCounts[s.Seq],
		}
	}
	return out
}

func (h *App) chatReporter(ctx context.Context, messageID uuid.UUID) (moderation.SubmitInput, error) {
	acct, err := h.caller.Account(ctx)
	if err != nil {
		return moderation.SubmitInput{}, err
	}
	buyerID, err := h.caller.BuyerOf(ctx, acct.AccountID)
	if err != nil {
		return moderation.SubmitInput{}, err
	}
	var store *sellermod.Store
	st, ok, err := h.caller.OptionalStoreOf(ctx, acct.AccountID)
	if err != nil {
		return moderation.SubmitInput{}, err
	}
	if ok {
		store = &st
	}
	parties, err := h.messages.MessageParties(ctx, messageID)
	if err != nil {
		if apperr.KindOf(err) == apperr.KindNotFound {
			return moderation.SubmitInput{}, chatMessageNotFound(ctx)
		}
		return moderation.SubmitInput{}, err
	}
	party, err := rpc.ChatPartyOf(buyerID, store, parties)
	switch {
	case errors.Is(err, rpc.ErrBothChatParties):
		h.log.ErrorContext(ctx, "chat.same_account_conversation", "account_id", acct.AccountID, "message_id", messageID.String())
		return moderation.SubmitInput{}, fmt.Errorf("訊息 %s 所屬對話的買家方與店家方都是帳號 %s（不變量被破壞）", messageID, acct.AccountID)
	case errors.Is(err, rpc.ErrNotChatParty):
		return moderation.SubmitInput{}, chatMessageNotFound(ctx)
	case err != nil:
		return moderation.SubmitInput{}, err
	}
	if party.Kind == im.PartyStore {
		return moderation.SubmitInput{ReporterStoreID: party.Store.StoreID}, nil
	}
	return moderation.SubmitInput{ReporterBuyerID: party.BuyerID}, nil
}

func chatMessageNotFound(ctx context.Context) error {
	return apperr.ForUser(apperr.KindNotFound, text.ModerationMessageNotFound(uitext.LocaleFrom(ctx)))
}

const (
	defaultPageSize int32 = 20
	maxPageSize           = moderation.MyReportsMaxPageSize
)

func (h *App) ListMyReports(ctx context.Context, req *connect.Request[pb.ListMyReportsRequest]) (*connect.Response[pb.ListMyReportsResponse], error) {
	buyerID, err := h.caller.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	size, err := pagination.PageSize(req.Msg.GetPageSize(), defaultPageSize, maxPageSize)
	if err != nil {
		return nil, err
	}
	scope := rpc.PageScope(moderationv1connect.ModerationAppServiceListMyReportsProcedure, buyerID)
	after, err := rpc.ValidCursor[moderation.ReportCursor](scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.reports.MyReports(ctx, buyerID, after, size)
	if err != nil {
		return nil, err
	}
	out := &pb.ListMyReportsResponse{Reports: reportItemsPB(page.Items)}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, *page.Next)
	}
	return connect.NewResponse(out), nil
}

func outcomePB(o moderation.Outcome) *pb.ReportOutcome {
	if o == moderation.OutcomeNone {
		return nil
	}
	v := rpc.EnumToProto[pb.ReportOutcome](o)
	return &v
}

func reportItemsPB(items []moderation.ReportItem) []*pb.MyReportItem {
	out := make([]*pb.MyReportItem, len(items))
	for i, it := range items {
		out[i] = reportItemPB(it)
	}
	return out
}

func reportItemPB(it moderation.ReportItem) *pb.MyReportItem {
	item := &pb.MyReportItem{
		Id:          it.Report.ID.String(),
		Category:    rpc.EnumToProto[commonpb.PolicyCategory](it.Report.Category),
		Description: it.Report.Description,
		CreateTime:  timestamppb.New(it.Report.CreatedAt),
		Target:      targetPB(it.Target),
		Outcome:     outcomePB(it.Report.Outcome),
	}
	if it.ProductName != "" {
		item.ProductName = &it.ProductName
	}
	if it.StoreName != "" {
		item.StoreName = &it.StoreName
	}
	if it.DecisionNote != "" {
		item.DecisionNote = &it.DecisionNote
	}
	if it.ClosedAt != nil {
		item.ResolveTime = timestamppb.New(*it.ClosedAt)
	}
	return item
}

func (h *App) ListMyStoreReports(ctx context.Context, req *connect.Request[pb.ListMyStoreReportsRequest]) (*connect.Response[pb.ListMyStoreReportsResponse], error) {
	store, err := h.caller.Store(ctx)
	if err != nil {
		return nil, err
	}
	size, err := pagination.PageSize(req.Msg.GetPageSize(), defaultPageSize, moderation.MyReportsMaxPageSize)
	if err != nil {
		return nil, err
	}
	scope := rpc.PageScope(moderationv1connect.ModerationAppServiceListMyStoreReportsProcedure, store.StoreID)
	after, err := rpc.ValidCursor[moderation.ReportCursor](scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.reports.MyStoreReports(ctx, store.StoreID, after, size)
	if err != nil {
		return nil, err
	}
	out := &pb.ListMyStoreReportsResponse{Reports: reportItemsPB(page.Items)}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, *page.Next)
	}
	return connect.NewResponse(out), nil
}
