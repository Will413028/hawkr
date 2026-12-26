package seller

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1/sellerv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type ReportModule interface {
	SubmitStoreReport(context.Context, moderation.SubmitReportInput) (moderation.SubmitReportResult, error)
	BuyerReport(context.Context, int64, uuid.UUID) (moderation.StoreReport, error)
	AddReportSupplement(context.Context, moderation.AddSupplementInput) (moderation.StoreReport, error)
}

type Buyers interface {
	CurrentBuyerID(ctx context.Context, accountID int64) (int64, error)
}

type Quota struct {
	Limit  int
	Window time.Duration
}

var ReportSubmitQuotas = []Quota{{Limit: 5, Window: 10 * time.Minute}, {Limit: 10, Window: time.Hour}}

type Reports struct {
	m       ReportModule
	buyers  Buyers
	limiter Limiter
}

var _ sellerv1alpha1connect.SellerReportAppServiceHandler = (*Reports)(nil)

func NewReports(m ReportModule, buyers Buyers, limiter Limiter) (*Reports, error) {
	if limiter == nil {
		return nil, errors.New("httpapi/seller：通報的帳號額度需要 limiter")
	}
	return &Reports{m: m, buyers: buyers, limiter: limiter}, nil
}

func (h *Reports) countSubmit(ctx context.Context, accountID int64, procedure string) error {
	limits := make([]Limit, len(ReportSubmitQuotas))
	for i, q := range ReportSubmitQuotas {
		limits[i] = Limit{
			Key:   "report|" + procedure + "|" + q.Window.String() + "|" + strconv.FormatInt(accountID, 10),
			Quota: q.Limit, Window: q.Window,
		}
	}
	if ok, wait := h.limiter.Allow(limits...); !ok {
		return apperr.ForUser(apperr.KindResourceExhausted, text.SellerReportTooFrequent(uitext.LocaleFrom(ctx))).WithRetryAfter(wait)
	}
	return nil
}

var createReportPaths = rpc.FieldPaths{"EvidenceTokens[]": "evidence_staged_tokens[]"}

func (h *Reports) callerBuyer(ctx context.Context) (accountID, buyerID int64, err error) {
	p, err := rpc.RequireAccount(ctx)
	if err != nil {
		return 0, 0, err
	}
	buyerID, err = h.buyers.CurrentBuyerID(ctx, p.ID)
	return p.ID, buyerID, rpc.BuyerInvariant(p.ID, err)
}

func ToStoreReport(r moderation.StoreReport) *pb.StoreReport {
	out := &pb.StoreReport{
		Id: r.ID.String(), StoreId: rpc.FormatID(r.StoreID), ProductId: deref(r.ProductID), OrderNo: deref(r.OrderNo),
		Category: rpc.EnumToProto[commonpb.PolicyCategory](r.Category), Description: r.Description,
		ResolutionNote: deref(r.ResolutionNote), CreateTime: timestamppb.New(r.CreatedAt),
	}
	if r.ResolvedAt != nil {
		out.ResolveTime = timestamppb.New(*r.ResolvedAt)
	}
	if r.Outcome != nil {
		o := rpc.EnumToProto[pb.ReportOutcome](*r.Outcome)
		out.Outcome = &o
	}
	return out
}

func (h *Reports) CreateReport(ctx context.Context, req *connect.Request[pb.CreateReportRequest]) (*connect.Response[pb.CreateReportResponse], error) {
	accountID, buyerID, err := h.callerBuyer(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.countSubmit(ctx, accountID, sellerv1alpha1connect.SellerReportAppServiceCreateReportProcedure); err != nil {
		return nil, err
	}
	msg := req.Msg
	storeID, err := rpc.ParseID("store_id", msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	result, err := h.m.SubmitStoreReport(ctx, moderation.SubmitReportInput{
		StoreID: storeID, ProductID: msg.GetProductId(), OrderNo: msg.GetOrderNo(),
		Category: rpc.EnumFromProto[policy.Category](msg.GetCategory()), Description: msg.GetDescription(),
		ReporterBuyerID: buyerID, AccountID: accountID, EvidenceTokens: msg.GetEvidenceStagedTokens(),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, createReportPaths)
	}
	if result.Report == nil {
		return nil, fmt.Errorf("httpapi/seller：登入的檢舉沒有帶回通報 %s", result.ReportID)
	}
	out := &pb.CreateReportResponse{Report: ToStoreReport(*result.Report), Supplemented: result.Supplemented}
	if result.Supplemented {
		out.Notice = rpc.LocalizedMessage(result.Notice)
	}
	return connect.NewResponse(out), nil
}

func (h *Reports) GetMyReport(ctx context.Context, req *connect.Request[pb.GetMyReportRequest]) (*connect.Response[pb.GetMyReportResponse], error) {
	_, buyerID, err := h.callerBuyer(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseUUID("report_id", req.Msg.GetReportId())
	if err != nil {
		return nil, err
	}
	r, err := h.m.BuyerReport(ctx, buyerID, id)
	if err != nil {
		return nil, err
	}
	report, supplements, evidence := toReportDetail(r)
	return connect.NewResponse(&pb.GetMyReportResponse{
		Report: report, Supplements: supplements, Evidence: evidence, CanSupplement: r.CanSupplement(), SupplementMax: moderation.MaxSupplements,
	}), nil
}

var addSupplementPaths = rpc.FieldPaths{"Description": "description", "EvidenceTokens[]": "evidence_staged_tokens[]"}

func (h *Reports) AddReportSupplement(ctx context.Context, req *connect.Request[pb.AddReportSupplementRequest]) (*connect.Response[pb.AddReportSupplementResponse], error) {
	accountID, buyerID, err := h.callerBuyer(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	id, err := rpc.ParseUUID("report_id", msg.GetReportId())
	if err != nil {
		return nil, err
	}
	if err := h.countSubmit(ctx, accountID, sellerv1alpha1connect.SellerReportAppServiceAddReportSupplementProcedure); err != nil {
		return nil, err
	}
	r, err := h.m.AddReportSupplement(ctx, moderation.AddSupplementInput{
		ReportID: id, BuyerID: buyerID, AccountID: accountID, Description: msg.GetDescription(), EvidenceTokens: msg.GetEvidenceStagedTokens(),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, addSupplementPaths)
	}
	report, supplements, evidence := toReportDetail(r)
	return connect.NewResponse(&pb.AddReportSupplementResponse{
		Report: report, Supplements: supplements, Evidence: evidence, CanSupplement: r.CanSupplement(), SupplementMax: moderation.MaxSupplements,
	}), nil
}

func toReportDetail(r moderation.StoreReport) (*pb.StoreReport, []*pb.ReportSupplement, []*pb.ReportEvidence) {
	supplements := make([]*pb.ReportSupplement, len(r.Supplements))
	for i, sp := range r.Supplements {
		positions := make([]int32, len(sp.EvidencePositions))
		for j, p := range sp.EvidencePositions {
			positions[j] = int32(p) //nolint:gosec // 位置最多 MaxReportEvidence
		}
		supplements[i] = &pb.ReportSupplement{Id: sp.ID.String(), Description: sp.Description, CreateTime: timestamppb.New(sp.CreatedAt), EvidencePositions: positions}
	}
	evidence := make([]*pb.ReportEvidence, len(r.Evidence))
	for i := range r.Evidence {
		evidence[i] = &pb.ReportEvidence{Position: int32(i)} //nolint:gosec // 位置最多 MaxReportEvidence
	}
	return ToStoreReport(r), supplements, evidence
}
