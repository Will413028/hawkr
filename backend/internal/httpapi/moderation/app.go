package moderation

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1alpha1/moderationv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	sellermod "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Reports interface {
	SubmitReport(ctx context.Context, in moderation.SubmitInput) (moderation.SubmitResult, error)
	CountsAsSupplement(ctx context.Context, in moderation.SubmitInput) (bool, error)
	MyReports(ctx context.Context, buyerID int64, after *moderation.ReportCursor, size int32) (moderation.ReportPage, error)
	MyStoreReports(ctx context.Context, storeID int64, after *moderation.ReportCursor, size int32) (moderation.ReportPage, error)
}

type StoreReports interface {
	CurrentStore(ctx context.Context, accountID int64) (sellermod.Store, error)
	BuyerReports(ctx context.Context, in moderation.BuyerReportListInput) (moderation.StoreReportPage, error)
}

type Buyers interface {
	CurrentBuyerID(ctx context.Context, accountID int64) (int64, error)
}

type Messages interface {
	MessageParties(ctx context.Context, messageID uuid.UUID) (im.ConversationParties, error)
}

type App struct {
	enforcements Enforcements
	hidden       HiddenOwners
	reports      Reports
	stores       StoreReports
	buyers       Buyers
	messages     Messages
	limiter      httpseller.Limiter
	log          *slog.Logger
}

var _ moderationv1alpha1connect.ModerationAppServiceHandler = (*App)(nil)

func NewApp(reports Reports, stores StoreReports, buyers Buyers, messages Messages, enforcements Enforcements, hidden HiddenOwners, limiter httpseller.Limiter, log *slog.Logger) (*App, error) {
	if limiter == nil {
		return nil, errors.New("httpapi/moderation：補充檢舉的帳號額度需要 limiter")
	}
	if err := checkDeclarations(declarations, serviceDescriptor()); err != nil {
		return nil, err
	}
	return &App{reports: reports, stores: stores, buyers: buyers, messages: messages, enforcements: enforcements, hidden: hidden, limiter: limiter, log: log}, nil
}

var submitPaths = rpc.FieldPaths{
	"Target": "target", "Category": "category", "Description": "description", "RequestID": "request_id",
}

func target(t *pb.ReportTarget) (moderation.Target, error) {
	kind := rpc.EnumFromProto[moderation.TargetKind](t.GetKind())
	if kind == "" {
		return moderation.Target{}, rpc.DeveloperFieldError("target.kind", "target.kind must be a valid target kind")
	}
	if kind == moderation.TargetBuyer {
		id, err := rpc.ParseID("target.id", t.GetId())
		return moderation.Target{Kind: kind, BuyerID: id}, err
	}
	id, err := rpc.ParseUUID("target.id", t.GetId())
	return moderation.Target{Kind: kind, ContentID: id}, err
}

func targetPB(t moderation.Target) *pb.ReportTarget {
	id := t.ContentID.String()
	if t.Kind == moderation.TargetBuyer {
		id = rpc.FormatID(t.BuyerID)
	}
	return &pb.ReportTarget{Kind: rpc.EnumToProto[pb.ReportTargetKind](t.Kind), Id: id}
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
		reporter.ReporterBuyerID, err = rpc.AccountBuyerID(ctx, h.buyers)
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
	reporter.RequestID = requestID
	acct, err := rpc.RequireAccount(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.countSupplement(ctx, acct.ID, reporter); err != nil {
		return nil, rpc.WithFieldPaths(err, submitPaths)
	}
	res, err := h.reports.SubmitReport(ctx, reporter)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, submitPaths)
	}
	return connect.NewResponse(&pb.SubmitReportResponse{
		ReportId:     res.Report.ID.String(),
		CreateTime:   timestamppb.New(res.Report.CreatedAt),
		Supplemented: res.Supplemented,
	}), nil
}

func (h *App) countSupplement(ctx context.Context, accountID int64, in moderation.SubmitInput) error {
	supplement, err := h.reports.CountsAsSupplement(ctx, in)
	if err != nil || !supplement {
		return err
	}
	limits := make([]httpseller.Limit, len(httpseller.ReportSubmitQuotas))
	for i, q := range httpseller.ReportSubmitQuotas {
		limits[i] = httpseller.Limit{
			Key:   "report|" + moderationv1alpha1connect.ModerationAppServiceSubmitReportProcedure + "|" + q.Window.String() + "|" + strconv.FormatInt(accountID, 10),
			Quota: q.Limit, Window: q.Window,
		}
	}
	if ok, wait := h.limiter.Allow(limits...); !ok {
		return apperr.ForUser(apperr.KindResourceExhausted, text.SellerReportTooFrequent(uitext.LocaleFrom(ctx))).WithRetryAfter(wait)
	}
	return nil
}

func (h *App) chatReporter(ctx context.Context, messageID uuid.UUID) (moderation.SubmitInput, error) {
	acct, err := rpc.RequireAccount(ctx)
	if err != nil {
		return moderation.SubmitInput{}, err
	}
	buyerID, err := h.buyers.CurrentBuyerID(ctx, acct.ID)
	if err != nil && apperr.KindOf(err) != apperr.KindNotFound {
		return moderation.SubmitInput{}, err
	}
	var store *sellermod.Store
	switch st, err := h.stores.CurrentStore(ctx, acct.ID); {
	case err == nil:
		store = &st
	case apperr.KindOf(err) != apperr.KindNotFound:
		return moderation.SubmitInput{}, err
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
		h.log.Error("聊天對話的兩方是同一個帳號（不變量被破壞）", "accountID", acct.ID, "messageID", messageID.String())
		return moderation.SubmitInput{}, fmt.Errorf("訊息 %s 所屬對話的買家方與店家方都是帳號 %d（不變量被破壞）", messageID, acct.ID)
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
	maxPageSize           = min(moderation.MyReportsMaxPageSize, moderation.ReportMaxPageSize)
)

type myReportsCursor struct {
	Community     *moderation.ReportCursor      `json:"c,omitempty"`
	CommunityDone bool                          `json:"cd,omitempty"`
	Store         *moderation.StoreReportCursor `json:"s,omitempty"`
	StoreDone     bool                          `json:"sd,omitempty"`
}

func (c myReportsCursor) Valid() bool {
	return (c.Community == nil || c.Community.Valid()) && (c.Store == nil || c.Store.Valid()) &&
		(!c.CommunityDone || c.Community == nil) && (!c.StoreDone || c.Store == nil)
}

type mergedReport struct {
	createdAt time.Time
	store     bool
	community moderation.ReportItem
	storeItem moderation.StoreReport
}

func (m mergedReport) before(o mergedReport) bool {
	if !m.createdAt.Equal(o.createdAt) {
		return m.createdAt.After(o.createdAt)
	}
	return !m.store && o.store
}

func (h *App) ListMyReports(ctx context.Context, req *connect.Request[pb.ListMyReportsRequest]) (*connect.Response[pb.ListMyReportsResponse], error) {
	buyerID, err := rpc.AccountBuyerID(ctx, h.buyers)
	if err != nil {
		return nil, err
	}
	size, err := pagination.PageSize(req.Msg.GetPageSize(), defaultPageSize, maxPageSize)
	if err != nil {
		return nil, err
	}
	scope := rpc.PageScope(moderationv1alpha1connect.ModerationAppServiceListMyReportsProcedure, buyerID)
	cur, err := rpc.ValidCursor[myReportsCursor](scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	if cur == nil {
		cur = &myReportsCursor{}
	}
	var community moderation.ReportPage
	if !cur.CommunityDone {
		if community, err = h.reports.MyReports(ctx, buyerID, cur.Community, size); err != nil {
			return nil, err
		}
	}
	var stores moderation.StoreReportPage
	if !cur.StoreDone {
		if stores, err = h.stores.BuyerReports(ctx, moderation.BuyerReportListInput{BuyerID: buyerID, PageSize: size, After: cur.Store}); err != nil {
			return nil, err
		}
	}
	all := make([]mergedReport, 0, len(community.Items)+len(stores.Items))
	for _, it := range community.Items {
		all = append(all, mergedReport{createdAt: it.Report.CreatedAt, community: it})
	}
	for _, r := range stores.Items {
		all = append(all, mergedReport{createdAt: r.CreatedAt, store: true, storeItem: r})
	}
	slices.SortStableFunc(all, func(a, b mergedReport) int {
		switch {
		case a.before(b):
			return -1
		case b.before(a):
			return 1
		}
		return 0
	})
	if len(all) > int(size) {
		all = all[:size]
	}
	next := *cur
	out := &pb.ListMyReportsResponse{Reports: make([]*pb.MyReportItem, len(all))}
	emittedCommunity, emittedStore := 0, 0
	for i, m := range all {
		if m.store {
			emittedStore++
			next.Store = &moderation.StoreReportCursor{CreatedAt: m.storeItem.CreatedAt, ID: m.storeItem.ID}
			out.Reports[i] = storeItemPB(m.storeItem)
			continue
		}
		emittedCommunity++
		next.Community = &moderation.ReportCursor{CreatedAt: m.community.Report.CreatedAt, ID: m.community.Report.ID}
		out.Reports[i] = communityItemPB(m.community)
	}
	if !cur.CommunityDone && community.Next == nil && emittedCommunity == len(community.Items) {
		next.CommunityDone, next.Community = true, nil
	}
	if !cur.StoreDone && stores.Next == nil && emittedStore == len(stores.Items) {
		next.StoreDone, next.Store = true, nil
	}
	if !next.CommunityDone || !next.StoreDone {
		out.NextPageToken = rpc.TokenFor(scope, next)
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

func communityItemPB(it moderation.ReportItem) *pb.MyReportItem {
	item := &pb.MyReportItem{
		Id:          it.Report.ID.String(),
		Category:    rpc.EnumToProto[commonpb.PolicyCategory](it.Report.Category),
		Description: it.Report.Description,
		CreateTime:  timestamppb.New(it.Report.CreatedAt),
		Subject: &pb.MyReportItem_Community{Community: &pb.CommunityReport{
			Target:  targetPB(it.Target),
			Outcome: outcomePB(it.Report.Outcome),
		}},
	}
	if it.ClosedAt != nil {
		item.ResolveTime = timestamppb.New(*it.ClosedAt)
	}
	return item
}

func storeItemPB(r moderation.StoreReport) *pb.MyReportItem {
	store := httpseller.ToStoreReport(r)
	return &pb.MyReportItem{
		Id: store.GetId(), Category: store.GetCategory(), Description: store.GetDescription(),
		CreateTime: store.GetCreateTime(), ResolveTime: store.GetResolveTime(),
		Subject: &pb.MyReportItem_Store{Store: store},
	}
}

func (h *App) ListMyStoreReports(ctx context.Context, req *connect.Request[pb.ListMyStoreReportsRequest]) (*connect.Response[pb.ListMyStoreReportsResponse], error) {
	acct, err := rpc.RequireAccount(ctx)
	if err != nil {
		return nil, err
	}
	store, err := h.stores.CurrentStore(ctx, acct.ID)
	if err != nil {
		return nil, err
	}
	size, err := pagination.PageSize(req.Msg.GetPageSize(), defaultPageSize, moderation.MyReportsMaxPageSize)
	if err != nil {
		return nil, err
	}
	scope := rpc.PageScope(moderationv1alpha1connect.ModerationAppServiceListMyStoreReportsProcedure, store.StoreID)
	after, err := rpc.ValidCursor[moderation.ReportCursor](scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.reports.MyStoreReports(ctx, store.StoreID, after, size)
	if err != nil {
		return nil, err
	}
	out := &pb.ListMyStoreReportsResponse{Reports: make([]*pb.MyReportItem, len(page.Items))}
	for i, it := range page.Items {
		out.Reports[i] = communityItemPB(it)
	}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, *page.Next)
	}
	return connect.NewResponse(out), nil
}
