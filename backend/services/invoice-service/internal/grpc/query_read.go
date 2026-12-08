package grpc

import (
	"context"
	"errors"
	"strconv"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	pb "github.com/Will413028/hawkr/go-pkg/proto/invoice"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/usecase"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *InvoiceServer) ListBuyerInvoiceDocuments(
	ctx context.Context, req *pb.ListBuyerInvoiceDocumentsRequest,
) (*pb.ListBuyerInvoiceDocumentsResponse, error) {
	buyerID, err := requirePrincipal(req.GetBuyerId(), "buyer_id")
	if err != nil {
		return nil, err
	}
	page, pageSize, err := parseListPaging(req.GetPage(), req.GetPageSize())
	if err != nil {
		return nil, err
	}
	dates, err := parseDates(req.GetDateFrom(), req.GetDateTo())
	if err != nil {
		return nil, err
	}

	out, err := s.query.ListBuyerDocuments(ctx, usecase.BuyerDocumentsInput{
		BuyerID:      buyerID,
		Dates:        dates,
		Status:       req.GetStatus(),
		DocumentKind: req.GetDocumentKind(),
		Page:         page,
		PageSize:     pageSize,
	})
	if err != nil {
		if code, msg, ok := bizOf(err); ok {
			return &pb.ListBuyerInvoiceDocumentsResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.query.list_buyer_documents.failed", err)
	}

	records := make([]*pb.BuyerInvoiceDocumentItem, 0, len(out.Records))
	for _, item := range out.Records {
		records = append(records, &pb.BuyerInvoiceDocumentItem{
			Summary:    s.toSummary(item.Document, item.RecipientNote),
			IssuerName: item.Document.IssuerNameSnapshot,
		})
	}
	return &pb.ListBuyerInvoiceDocumentsResponse{
		Code: 0, Message: msgSuccess,
		Data: &pb.ListBuyerInvoiceDocumentsData{
			Records: records, Total: fmtInt32(out.Total),
			Page: fmtInt32(out.Page), PageSize: fmtInt32(out.PageSize),
		},
	}, nil
}

func (s *InvoiceServer) GetBuyerInvoiceDocument(
	ctx context.Context, req *pb.GetBuyerInvoiceDocumentRequest,
) (*pb.GetInvoiceDocumentResponse, error) {
	buyerID, err := requirePrincipal(req.GetBuyerId(), "buyer_id")
	if err != nil {
		return nil, err
	}
	documentID, err := parseID(req.GetDocumentId())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "document_id: %v", err)
	}

	view, err := s.query.GetBuyerDocument(ctx, buyerID, documentID)
	if err != nil {
		if code, msg, ok := bizOf(err); ok {
			return &pb.GetInvoiceDocumentResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.query.get_buyer_document.failed", err)
	}
	return &pb.GetInvoiceDocumentResponse{Code: 0, Message: msgSuccess, Data: s.toDetail(view)}, nil
}

func (s *InvoiceServer) GetInvoiceDocument(
	ctx context.Context, req *pb.GetInvoiceDocumentRequest,
) (*pb.GetInvoiceDocumentResponse, error) {
	buyerID, err := requirePrincipal(req.GetBuyerId(), "buyer_id")
	if err != nil {
		return nil, err
	}
	documentID, err := parseID(req.GetDocumentId())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "document_id: %v", err)
	}

	view, err := s.query.GetBuyerOrderDocument(ctx, buyerID, req.GetOrderNo(), documentID)
	if err != nil {
		if code, msg, ok := bizOf(err); ok {
			return &pb.GetInvoiceDocumentResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.query.get_order_document.failed", err)
	}
	return &pb.GetInvoiceDocumentResponse{Code: 0, Message: msgSuccess, Data: s.toDetail(view)}, nil
}

func (s *InvoiceServer) GetOrderInvoice(
	ctx context.Context, req *pb.GetOrderInvoiceRequest,
) (*pb.GetOrderInvoiceResponse, error) {
	buyerID, err := requirePrincipal(req.GetBuyerId(), "buyer_id")
	if err != nil {
		return nil, err
	}
	if req.GetOrderNo() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "order_no: %v", errEmptyID)
	}

	view, err := s.query.GetOrderInvoice(ctx, buyerID, req.GetOrderNo())
	if err != nil {
		if code, msg, ok := bizOf(err); ok {
			return &pb.GetOrderInvoiceResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.query.get_order_invoice.failed", err)
	}

	documents := make([]*pb.InvoiceDocumentSummary, 0, len(view.Documents))
	latestKind := ""
	for i, d := range view.Documents {
		if i == 0 {
			latestKind = d.Document.DocumentKind
		}
		documents = append(documents, s.toSummaryWithCarrier(d.Document, d.CarrierSummary, d.CarrierType))
	}
	return &pb.GetOrderInvoiceResponse{
		Code: 0, Message: msgSuccess,
		Data: &pb.OrderInvoiceData{
			OrderNo:              view.OrderNo,
			InvoiceMode:          view.Mode,
			State:                view.State,
			StateNotice:          view.StateNotice,
			Documents:            documents,
			CanRequestCorrection: view.CanRequestCorrection,
			CanFileComplaint:     view.CanFileComplaint,
			ComplaintOpensAt:     fmtTime(view.ComplaintOpensAt),
			ExistingComplaintId:  fmtID(view.ExistingComplaintID),
			LatestCorrectionId:   fmtID(view.LatestCorrectionID),
			NotifiedEmailMasked:  view.NotifiedEmailMasked,
			SnapshotVersion:      fmtInt32(view.SnapshotVersion),
			ShippingFeeNotice:    usecase.ShippingFeeNoticeFor(latestKind),
		},
	}, nil
}

func (s *InvoiceServer) GetInvoiceCorrection(
	ctx context.Context, req *pb.GetInvoiceCorrectionRequest,
) (*pb.InvoiceCorrectionResponse, error) {
	buyerID, err := requirePrincipal(req.GetBuyerId(), "buyer_id")
	if err != nil {
		return nil, err
	}
	correctionID, err := parseID(req.GetCorrectionId())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "correction_id: %v", err)
	}
	if req.GetOrderNo() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "order_no: %v", errEmptyID)
	}

	row, err := s.query.GetBuyerCorrection(ctx, buyerID, req.GetOrderNo(), correctionID)
	if err != nil {
		if code, msg, ok := bizOf(err); ok {
			return &pb.InvoiceCorrectionResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.query.get_correction.failed", err)
	}
	return &pb.InvoiceCorrectionResponse{Code: 0, Message: msgSuccess, Data: toCorrectionData(row)}, nil
}

func toCorrectionData(r domain.CorrectionRequest) *pb.InvoiceCorrectionData {
	return &pb.InvoiceCorrectionData{
		CorrectionId:     fmtID(r.ID),
		HandlingMode:     str(r.HandlingMode),
		Status:           r.Status,
		CreatedAt:        fmtTimeValue(r.CreatedAt),
		StatusNotice:     usecase.CorrectionStatusNotices[r.Status],
		RejectReasonCode: str(r.RejectReasonCode),
	}
}

func (s *InvoiceServer) ListOrderInvoiceComplaints(
	ctx context.Context, req *pb.ListOrderInvoiceComplaintsRequest,
) (*pb.ListInvoiceComplaintsResponse, error) {
	buyerID, err := requirePrincipal(req.GetBuyerId(), "buyer_id")
	if err != nil {
		return nil, err
	}
	if req.GetOrderNo() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "order_no: %v", errEmptyID)
	}
	page, pageSize, err := parseListPaging(req.GetPage(), req.GetPageSize())
	if err != nil {
		return nil, err
	}

	out, err := s.query.ListBuyerOrderComplaints(ctx, buyerID, req.GetOrderNo(), page, pageSize)
	if err != nil {
		if code, msg, ok := bizOf(err); ok {
			return &pb.ListInvoiceComplaintsResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.query.list_order_complaints.failed", err)
	}
	return s.complaintListResponse(ctx, out, toBuyerComplaintInfo, false), nil
}

func (s *InvoiceServer) complaintListResponse(
	ctx context.Context,
	out usecase.ComplaintPage, conv func(usecase.ComplaintView) *pb.InvoiceComplaintInfo,
	withBuyerNames bool,
) *pb.ListInvoiceComplaintsResponse {
	records := make([]*pb.InvoiceComplaintInfo, 0, len(out.Records))
	for _, c := range out.Records {
		records = append(records, conv(c))
	}
	if withBuyerNames {
		s.fillBuyerNames(ctx, records, out.Records)
	}
	return &pb.ListInvoiceComplaintsResponse{
		Code: 0, Message: msgSuccess,
		Data: &pb.ListInvoiceComplaintsData{
			Records: records, Total: fmtInt32(out.Total),
			Page: fmtInt32(out.Page), PageSize: fmtInt32(out.PageSize),
		},
	}
}

func (s *InvoiceServer) GetSellerInvoiceOverview(
	ctx context.Context, req *pb.GetSellerInvoiceOverviewRequest,
) (*pb.GetSellerInvoiceOverviewResponse, error) {
	storeID, err := requirePrincipal(req.GetStoreId(), "store_id")
	if err != nil {
		return nil, err
	}

	view, err := s.query.GetSellerInvoiceOverview(ctx, storeID)
	if err != nil {
		if code, msg, ok := bizOf(err); ok {
			return &pb.GetSellerInvoiceOverviewResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.query.get_seller_overview.failed", err)
	}

	recent := make([]*pb.InvoiceDocumentSummary, 0, len(view.RecentDocuments))
	for _, d := range view.RecentDocuments {
		recent = append(recent, s.toSummaryWithCarrier(d.Document, d.CarrierSummary, d.CarrierType))
	}
	return &pb.GetSellerInvoiceOverviewResponse{
		Code: 0, Message: msgSuccess,
		Data: &pb.SellerInvoiceOverviewData{
			TaxReviewStatus:       view.Capability.TaxReviewStatus,
			InvoiceMode:           view.Capability.InvoiceMode,
			ProviderStatus:        view.Capability.ProviderStatus,
			PendingDocumentCount:  fmtInt64(view.PendingDocumentCount),
			OpenComplaintCount:    fmtInt64(view.OpenComplaintCount),
			OverdueComplaintCount: fmtInt64(view.OverdueComplaintCount),
			DeadlineAt:            fmtTime(view.Capability.DeadlineAt),
			ExtensionCount:        fmtInt64(int64(view.Capability.ExtensionCount)),
			CanRequestExtension:   view.Capability.CanRequestExtension,
			SelfIssueEffective:    view.Capability.SelfIssueEffective,
			IntakeLimit:           toIntakeLimit(view.Capability.IntakeLimit),
			RecentDocuments:       recent,
		},
	}, nil
}

func (s *InvoiceServer) ListSellerInvoiceDocuments(
	ctx context.Context, req *pb.ListSellerInvoiceDocumentsRequest,
) (*pb.ListSellerInvoiceDocumentsResponse, error) {
	storeID, err := requirePrincipal(req.GetStoreId(), "store_id")
	if err != nil {
		return nil, err
	}
	page, pageSize, err := parseListPaging(req.GetPage(), req.GetPageSize())
	if err != nil {
		return nil, err
	}
	dates, err := parseDates(req.GetDateFrom(), req.GetDateTo())
	if err != nil {
		return nil, err
	}

	out, err := s.query.ListSellerDocuments(ctx, usecase.SellerDocumentsInput{
		StoreID:      storeID,
		Dates:        dates,
		Mode:         req.GetMode(),
		Status:       req.GetStatus(),
		OrderNo:      req.GetOrderNo(),
		AbnormalOnly: req.GetAbnormalOnly(),
		Page:         page,
		PageSize:     pageSize,
	})
	if err != nil {
		if code, msg, ok := bizOf(err); ok {
			return &pb.ListSellerInvoiceDocumentsResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.query.list_seller_documents.failed", err)
	}
	return &pb.ListSellerInvoiceDocumentsResponse{
		Code: 0, Message: msgSuccess,
		Data: &pb.ListSellerInvoiceDocumentsData{
			Records: s.toSellerDocumentItems(out.Records), Total: fmtInt32(out.Total),
			Page: fmtInt32(out.Page), PageSize: fmtInt32(out.PageSize),
		},
	}, nil
}

func (s *InvoiceServer) toSellerDocumentItems(rows []usecase.DocumentListItem) []*pb.SellerInvoiceDocumentItem {
	out := make([]*pb.SellerInvoiceDocumentItem, 0, len(rows))
	for _, item := range rows {
		doc := item.Document
		orderNo := ""
		if doc.SourceType == sourceTypeOrder {
			orderNo = str(doc.SourceRef)
		}
		out = append(out, &pb.SellerInvoiceDocumentItem{
			Summary:     s.toSummary(doc, ""),
			OrderNo:     orderNo,
			BuyerKind:   buyerKindOf(doc),
			InvoiceMode: doc.FulfillmentMode,
			UpdatedAt:   fmtTimeValue(doc.UpdatedAt),
			LatestJobId: fmtID(item.LatestOperationID),
			PaidAt:      fmtTime(doc.PaidAt),
		})
	}
	return out
}

func buyerKindOf(doc domain.Document) string {
	if domain.IsBusinessTaxID(doc.RecipientTaxID) {
		return "B2B"
	}
	return "B2C"
}

func (s *InvoiceServer) GetSellerInvoiceDocument(
	ctx context.Context, req *pb.GetSellerInvoiceDocumentRequest,
) (*pb.GetSellerInvoiceDocumentResponse, error) {
	storeID, err := requirePrincipal(req.GetStoreId(), "store_id")
	if err != nil {
		return nil, err
	}
	documentID, err := parseID(req.GetDocumentId())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "document_id: %v", err)
	}

	view, err := s.query.GetSellerDocument(ctx, storeID, documentID)
	if err != nil {
		if code, msg, ok := bizOf(err); ok {
			return &pb.GetSellerInvoiceDocumentResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.query.get_seller_document.failed", err)
	}

	doc := view.Detail.Document
	return &pb.GetSellerInvoiceDocumentResponse{
		Code: 0, Message: msgSuccess,
		Data: &pb.SellerInvoiceDocumentDetail{
			Detail:                s.toDetail(view.Detail),
			FundedBy:              fundedByUndetermined,
			CutoverVersion:        fmtIDPtr(doc.ProviderAccountVersion),
			ProviderRequestId:     str(doc.ProviderRequestNo),
			ManualReasonCode:      str(doc.ManualReasonCode),
			LatestJobId:           fmtID(view.Detail.LatestOperationID),
			NextResendAvailableAt: fmtTime(view.NextResendAvailableAt),
		},
	}, nil
}

func (s *InvoiceServer) ListSellerReceivedInvoiceDocuments(
	ctx context.Context, req *pb.ListSellerReceivedInvoiceDocumentsRequest,
) (*pb.ListSellerReceivedInvoiceDocumentsResponse, error) {
	storeID, err := requirePrincipal(req.GetStoreId(), "store_id")
	if err != nil {
		return nil, err
	}
	page, pageSize, err := parseListPaging(req.GetPage(), req.GetPageSize())
	if err != nil {
		return nil, err
	}
	dates, err := parseDates(req.GetDateFrom(), req.GetDateTo())
	if err != nil {
		return nil, err
	}

	out, err := s.query.ListSellerReceivedDocuments(ctx, usecase.ReceivedDocumentsInput{
		StoreID: storeID, Dates: dates, Status: req.GetStatus(),
		Page: page, PageSize: pageSize,
	})
	if err != nil {
		if code, msg, ok := bizOf(err); ok {
			return &pb.ListSellerReceivedInvoiceDocumentsResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.query.list_received_documents.failed", err)
	}

	records := make([]*pb.SellerReceivedInvoiceItem, 0, len(out.Records))
	for _, item := range out.Records {
		records = append(records, &pb.SellerReceivedInvoiceItem{
			Summary:       s.toSummary(item.Document, ""),
			IssuerName:    item.Document.IssuerNameSnapshot,
			RecipientNote: item.RecipientNote,
		})
	}
	return &pb.ListSellerReceivedInvoiceDocumentsResponse{
		Code: 0, Message: msgSuccess,
		Data: &pb.ListSellerReceivedInvoiceDocumentsData{
			Records: records, Total: fmtInt32(out.Total),
			Page: fmtInt32(out.Page), PageSize: fmtInt32(out.PageSize),
		},
	}, nil
}

func (s *InvoiceServer) GetSellerInvoiceJob(
	ctx context.Context, req *pb.GetSellerInvoiceJobRequest,
) (*pb.GetSellerInvoiceJobResponse, error) {
	storeID, err := requirePrincipal(req.GetStoreId(), "store_id")
	if err != nil {
		return nil, err
	}
	jobID, err := parseID(req.GetJobId())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "job_id: %v", err)
	}

	view, err := s.query.GetSellerJob(ctx, storeID, jobID)
	if err != nil {
		if code, msg, ok := bizOf(err); ok {
			return &pb.GetSellerInvoiceJobResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.query.get_seller_job.failed", err)
	}
	return &pb.GetSellerInvoiceJobResponse{Code: 0, Message: msgSuccess, Data: s.toJobInfoView(view)}, nil
}

func (s *InvoiceServer) ListOrderExternalIssuances(
	ctx context.Context, req *pb.ListOrderExternalIssuancesRequest,
) (*pb.ListOrderExternalIssuancesResponse, error) {
	storeID, err := requirePrincipal(req.GetStoreId(), "store_id")
	if err != nil {
		return nil, err
	}
	if req.GetOrderNo() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "order_no: %v", errEmptyID)
	}
	page, pageSize, err := parseListPaging(req.GetPage(), req.GetPageSize())
	if err != nil {
		return nil, err
	}

	out, err := s.query.ListOrderExternalIssuances(ctx, storeID, req.GetOrderNo(), page, pageSize)
	if err != nil {
		if code, msg, ok := bizOf(err); ok {
			return &pb.ListOrderExternalIssuancesResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.query.list_external_issuances.failed", err)
	}
	return &pb.ListOrderExternalIssuancesResponse{
		Code: 0, Message: msgSuccess,
		Data: &pb.ListOrderExternalIssuancesData{
			Records: s.toJobInfoViews(out.Records), Total: fmtInt32(out.Total),
			Page: fmtInt32(out.Page), PageSize: fmtInt32(out.PageSize),
		},
	}, nil
}

const sellerComplaintSortCreatedDesc = "created_at_desc"

func (s *InvoiceServer) ListSellerInvoiceComplaints(
	ctx context.Context, req *pb.ListSellerInvoiceComplaintsRequest,
) (*pb.ListInvoiceComplaintsResponse, error) {
	storeID, err := requirePrincipal(req.GetStoreId(), "store_id")
	if err != nil {
		return nil, err
	}
	page, pageSize, err := parseListPaging(req.GetPage(), req.GetPageSize())
	if err != nil {
		return nil, err
	}

	out, err := s.query.ListSellerComplaints(ctx, usecase.SellerComplaintsInput{
		StoreID:   storeID,
		View:      req.GetStatus(),
		SortByDue: req.GetSort() != sellerComplaintSortCreatedDesc,
		Page:      page,
		PageSize:  pageSize,
	})
	if err != nil {
		if invalid := invalidViewError(err, "status"); invalid != nil {
			return nil, invalid
		}
		if code, msg, ok := bizOf(err); ok {
			return &pb.ListInvoiceComplaintsResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.query.list_seller_complaints.failed", err)
	}
	return s.complaintListResponse(ctx, out, toComplaintInfo, true), nil
}

func (s *InvoiceServer) GetSellerInvoiceComplaint(
	ctx context.Context, req *pb.GetSellerInvoiceComplaintRequest,
) (*pb.InvoiceComplaintResponse, error) {
	storeID, err := requirePrincipal(req.GetStoreId(), "store_id")
	if err != nil {
		return nil, err
	}
	complaintID, err := parseID(req.GetComplaintId())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "complaint_id: %v", err)
	}

	view, err := s.query.GetSellerComplaint(ctx, storeID, complaintID)
	if err != nil {
		if code, msg, ok := bizOf(err); ok {
			return &pb.InvoiceComplaintResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.query.get_seller_complaint.failed", err)
	}
	info := toComplaintInfo(view)
	s.fillOneBuyerName(ctx, info, view)
	return &pb.InvoiceComplaintResponse{Code: 0, Message: msgSuccess, Data: info}, nil
}

func (s *InvoiceServer) GetInvoiceOverviewForAdmin(
	ctx context.Context, req *pb.GetInvoiceOverviewForAdminRequest,
) (*pb.GetInvoiceOverviewForAdminResponse, error) {
	if _, err := requirePrincipal(req.GetActorAccountId(), "actor_account_id"); err != nil {
		return nil, err
	}

	view, err := s.query.GetInvoiceOverviewForAdmin(ctx)
	if err != nil {
		if code, msg, ok := bizOf(err); ok {
			return &pb.GetInvoiceOverviewForAdminResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.query.get_admin_overview.failed", err)
	}

	kpis := make([]*pb.InvoiceKpiItem, 0, len(view.KPIs))
	for _, k := range view.KPIs {
		kpis = append(kpis, &pb.InvoiceKpiItem{
			Key:         k.Key,
			Value:       kpiValueOf(k),
			WindowLabel: k.WindowLabel,
			Definition:  k.Definition,
		})
	}
	return &pb.GetInvoiceOverviewForAdminResponse{
		Code: 0, Message: msgSuccess,
		Data: &pb.GetInvoiceOverviewForAdminData{
			Kpis:         kpis,
			PriorityJobs: s.toJobInfoViews(view.PriorityJobs),
		},
	}, nil
}

func kpiValueOf(k usecase.KpiItem) string {
	if !k.Available {
		return ""
	}
	return fmtInt64(k.Value)
}

func (s *InvoiceServer) ListTaxReviewsForAdmin(
	ctx context.Context, req *pb.ListTaxReviewsForAdminRequest,
) (*pb.ListTaxReviewsForAdminResponse, error) {
	if _, err := requirePrincipal(req.GetActorAccountId(), "actor_account_id"); err != nil {
		return nil, err
	}
	page, pageSize, err := parseListPaging(req.GetPage(), req.GetPageSize())
	if err != nil {
		return nil, err
	}

	out, err := s.query.ListTaxReviewsForAdmin(ctx, usecase.AdminTaxReviewsInput{
		Filter: req.GetFilter(), Keyword: req.GetKeyword(), Page: page, PageSize: pageSize,
	})
	if err != nil {
		if invalid := invalidViewError(err, "filter"); invalid != nil {
			return nil, invalid
		}
		if code, msg, ok := bizOf(err); ok {
			return &pb.ListTaxReviewsForAdminResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.query.list_tax_reviews_admin.failed", err)
	}

	storeIDs := make([]int64, 0, len(out.Records))
	for _, item := range out.Records {
		storeIDs = append(storeIDs, item.Item.StoreID)
	}
	names := s.resolveStoreNames(ctx, storeIDs)

	records := make([]*pb.TaxReviewItem, 0, len(out.Records))
	for _, item := range out.Records {
		row := s.toTaxReviewItem(item)
		row.StoreName = names[item.Item.StoreID]
		records = append(records, row)
	}
	return &pb.ListTaxReviewsForAdminResponse{
		Code: 0, Message: msgSuccess,
		Data: &pb.ListTaxReviewsForAdminData{
			Records: records, Total: fmtInt32(out.Total),
			Page: fmtInt32(out.Page), PageSize: fmtInt32(out.PageSize),
		},
	}, nil
}

func (s *InvoiceServer) toTaxReviewItem(v usecase.TaxReviewItemView) *pb.TaxReviewItem {
	p := v.Item.Profile
	out := &pb.TaxReviewItem{
		StoreId:           fmtID(v.Item.StoreID),
		EntityType:        str(p.EntityTaxType),
		ClaimedStatus:     p.ClaimedObligation,
		ReviewStatus:      p.ReviewStatus,
		SubmittedAt:       fmtTime(p.SubmittedAt),
		DeadlineAt:        fmtTime(p.PendingValidUntil),
		RemainingDays:     fmtOptInt64(v.RemainingDays),
		ExtensionCount:    fmtInt64(int64(p.ExtensionCount)),
		SelfIssueAccepted: p.AttestedAt != nil,
		ReceiptAuthorized: p.ReceiptAuthorizedAt != nil,
	}
	if v.Item.OpenComplaintCount > 0 {
		out.RiskFlags = append(out.RiskFlags, riskFlagOpenComplaints)
	}
	return out
}

const riskFlagOpenComplaints = "OPEN_COMPLAINTS"

func fmtOptInt64(v *int64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatInt(*v, 10)
}

func (s *InvoiceServer) ListProviderAccountsForAdmin(
	ctx context.Context, req *pb.ListProviderAccountsForAdminRequest,
) (*pb.ListProviderAccountsForAdminResponse, error) {
	if _, err := requirePrincipal(req.GetActorAccountId(), "actor_account_id"); err != nil {
		return nil, err
	}
	page, pageSize, err := parseListPaging(req.GetPage(), req.GetPageSize())
	if err != nil {
		return nil, err
	}

	out, err := s.query.ListProviderAccountsForAdmin(ctx, usecase.AdminProviderAccountsInput{
		Status: req.GetStatus(), Keyword: req.GetKeyword(), Page: page, PageSize: pageSize,
	})
	if err != nil {
		if code, msg, ok := bizOf(err); ok {
			return &pb.ListProviderAccountsForAdminResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.query.list_provider_accounts_admin.failed", err)
	}

	storeIDs := make([]int64, 0, len(out.Records))
	for _, item := range out.Records {
		storeIDs = append(storeIDs, item.StoreID)
	}
	names := s.resolveStoreNames(ctx, storeIDs)

	records := make([]*pb.ProviderAccountItem, 0, len(out.Records))
	for _, item := range out.Records {
		row := &pb.ProviderAccountItem{
			StoreId:   fmtID(item.StoreID),
			Status:    item.Status,
			StoreName: names[item.StoreID],
		}
		if a := item.Account; a != nil {
			row.SellerTaxId = a.ProviderTaxID
			row.CredentialLast4 = a.CredentialLast4
			row.LastVerifiedAt = fmtTime(a.VerifiedAt)
			row.AutomationCutoverAt = fmtTime(a.AutomationCutoverAt)
		}
		records = append(records, row)
	}
	return &pb.ListProviderAccountsForAdminResponse{
		Code: 0, Message: msgSuccess,
		Data: &pb.ListProviderAccountsForAdminData{
			Records: records, Total: fmtInt32(out.Total),
			Page: fmtInt32(out.Page), PageSize: fmtInt32(out.PageSize),
		},
	}, nil
}

func (s *InvoiceServer) ListInvoiceDocumentsForAdmin(
	ctx context.Context, req *pb.ListInvoiceDocumentsForAdminRequest,
) (*pb.ListInvoiceDocumentsForAdminResponse, error) {
	if _, err := requirePrincipal(req.GetActorAccountId(), "actor_account_id"); err != nil {
		return nil, err
	}
	page, pageSize, err := parseListPaging(req.GetPage(), req.GetPageSize())
	if err != nil {
		return nil, err
	}
	dates, err := parseDates(req.GetDateFrom(), req.GetDateTo())
	if err != nil {
		return nil, err
	}
	storeID, err := parseFilterID(req.GetStoreId(), "store_id")
	if err != nil {
		return nil, err
	}

	out, err := s.query.ListDocumentsForAdmin(ctx, usecase.AdminDocumentsInput{
		StoreID: storeID, OrderNo: req.GetOrderNo(), Status: req.GetStatus(),
		Mode: req.GetMode(), Dates: dates, Page: page, PageSize: pageSize,
	})
	if err != nil {
		if code, msg, ok := bizOf(err); ok {
			return &pb.ListInvoiceDocumentsForAdminResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.query.list_documents_admin.failed", err)
	}
	return &pb.ListInvoiceDocumentsForAdminResponse{
		Code: 0, Message: msgSuccess,
		Data: &pb.ListInvoiceDocumentsForAdminData{
			Records: s.toSellerDocumentItems(out.Records), Total: fmtInt32(out.Total),
			Page: fmtInt32(out.Page), PageSize: fmtInt32(out.PageSize),
		},
	}, nil
}

func (s *InvoiceServer) ListInvoiceJobsForAdmin(
	ctx context.Context, req *pb.ListInvoiceJobsForAdminRequest,
) (*pb.ListInvoiceJobsForAdminResponse, error) {
	if _, err := requirePrincipal(req.GetActorAccountId(), "actor_account_id"); err != nil {
		return nil, err
	}
	page, pageSize, err := parseListPaging(req.GetPage(), req.GetPageSize())
	if err != nil {
		return nil, err
	}
	storeID, err := parseFilterID(req.GetStoreId(), "store_id")
	if err != nil {
		return nil, err
	}

	out, err := s.query.ListJobsForAdmin(ctx, usecase.AdminJobsInput{
		Tab: req.GetTab(), StoreID: storeID, OrderNo: req.GetOrderNo(),
		OperationType: req.GetOperationType(), UploadStatus: req.GetUploadStatus(),
		ManualReason: req.GetManualReason(), Page: page, PageSize: pageSize,
	})
	if err != nil {
		if invalid := invalidViewError(err, "tab/upload_status"); invalid != nil {
			return nil, invalid
		}
		if code, msg, ok := bizOf(err); ok {
			return &pb.ListInvoiceJobsForAdminResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.query.list_jobs_admin.failed", err)
	}
	return &pb.ListInvoiceJobsForAdminResponse{
		Code: 0, Message: msgSuccess,
		Data: &pb.ListInvoiceJobsForAdminData{
			Records: s.toJobInfoViews(out.Records), Total: fmtInt32(out.Total),
			Page: fmtInt32(out.Page), PageSize: fmtInt32(out.PageSize),
		},
	}, nil
}

func (s *InvoiceServer) ListInvoiceComplaintsForAdmin(
	ctx context.Context, req *pb.ListInvoiceComplaintsForAdminRequest,
) (*pb.ListInvoiceComplaintsResponse, error) {
	if _, err := requirePrincipal(req.GetActorAccountId(), "actor_account_id"); err != nil {
		return nil, err
	}
	page, pageSize, err := parseListPaging(req.GetPage(), req.GetPageSize())
	if err != nil {
		return nil, err
	}
	storeID, err := parseFilterID(req.GetStoreId(), "store_id")
	if err != nil {
		return nil, err
	}

	out, err := s.query.ListComplaintsForAdmin(ctx, usecase.AdminComplaintsInput{
		Tab: req.GetTab(), StoreID: storeID, OrderNo: req.GetOrderNo(),
		SortByDue: req.GetSort() != sellerComplaintSortCreatedDesc,
		Page:      page, PageSize: pageSize,
	})
	if err != nil {
		if invalid := invalidViewError(err, "tab"); invalid != nil {
			return nil, invalid
		}
		if code, msg, ok := bizOf(err); ok {
			return &pb.ListInvoiceComplaintsResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.query.list_complaints_admin.failed", err)
	}

	records := make([]*pb.InvoiceComplaintInfo, 0, len(out.Records))
	views := make([]usecase.ComplaintView, 0, len(out.Records))
	for _, item := range out.Records {
		info := toComplaintInfo(item.Complaint)
		info.StoreId = fmtID(item.StoreID)
		records = append(records, info)
		views = append(views, item.Complaint)
	}
	s.fillBuyerNames(ctx, records, views)
	return &pb.ListInvoiceComplaintsResponse{
		Code: 0, Message: msgSuccess,
		Data: &pb.ListInvoiceComplaintsData{
			Records: records, Total: fmtInt32(out.Total),
			Page: fmtInt32(out.Page), PageSize: fmtInt32(out.PageSize),
		},
	}, nil
}

func (s *InvoiceServer) ListInvoiceAuditLogsForAdmin(
	ctx context.Context, req *pb.ListInvoiceAuditLogsForAdminRequest,
) (*pb.ListInvoiceAuditLogsForAdminResponse, error) {
	if _, err := requirePrincipal(req.GetActorAccountId(), "actor_account_id"); err != nil {
		return nil, err
	}
	page, pageSize, err := parseListPaging(req.GetPage(), req.GetPageSize())
	if err != nil {
		return nil, err
	}
	dates, err := parseDates(req.GetDateFrom(), req.GetDateTo())
	if err != nil {
		return nil, err
	}
	targetActor, err := parseFilterID(req.GetTargetActorAccountId(), "target_actor_account_id")
	if err != nil {
		return nil, err
	}
	storeID, err := parseFilterID(req.GetStoreId(), "store_id")
	if err != nil {
		return nil, err
	}
	documentID, err := parseFilterID(req.GetDocumentId(), "document_id")
	if err != nil {
		return nil, err
	}
	jobID, err := parseFilterID(req.GetJobId(), "job_id")
	if err != nil {
		return nil, err
	}

	out, err := s.query.ListAuditLogsForAdmin(ctx, usecase.AdminAuditLogsInput{
		TargetActorAccountID: targetActor, StoreID: storeID, OrderNo: req.GetOrderNo(),
		DocumentID: documentID, JobID: jobID, OperationType: req.GetOperationType(),
		Dates: dates, Page: page, PageSize: pageSize,
	})
	if err != nil {
		if code, msg, ok := bizOf(err); ok {
			return &pb.ListInvoiceAuditLogsForAdminResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.query.list_audit_logs_admin.failed", err)
	}

	records := make([]*pb.InvoiceAuditLogItem, 0, len(out.Records))
	for _, item := range out.Records {
		row := toAuditLogItem(item.Entry)
		if item.ResolvedOperationType != "" {
			row.OperationType = item.ResolvedOperationType
		}
		records = append(records, row)
	}
	return &pb.ListInvoiceAuditLogsForAdminResponse{
		Code: 0, Message: msgSuccess,
		Data: &pb.ListInvoiceAuditLogsForAdminData{
			Records: records, Total: fmtInt32(out.Total),
			Page: fmtInt32(out.Page), PageSize: fmtInt32(out.PageSize),
		},
	}, nil
}

func (s *InvoiceServer) toSummary(doc domain.Document, _ string) *pb.InvoiceDocumentSummary {
	summary, carrierType := carrierSummaryFallback(doc)
	return s.toSummaryWithCarrier(doc, summary, carrierType)
}

func carrierSummaryFallback(doc domain.Document) (summary, carrierType string) {
	if doc.RecipientTaxID == domain.B2CBuyerIdentifier {
		return "", ""
	}
	return doc.RecipientTaxID, ""
}

func (s *InvoiceServer) toSummaryWithCarrier(doc domain.Document, carrierSummary, carrierType string) *pb.InvoiceDocumentSummary {
	available, reason := s.query.FileAvailability(doc)
	return &pb.InvoiceDocumentSummary{
		DocumentId:            fmtID(doc.ID),
		DocumentKind:          doc.DocumentKind,
		Status:                doc.Status,
		InvoiceNumber:         firstNonEmptyStr(doc.ProviderInvoiceNo, doc.ExternalInvoiceNo, doc.ReceiptNo),
		IssuedAt:              fmtTime(doc.ProviderIssuedAt),
		TotalAmount:           fmtInt64(doc.TotalAmount),
		CarrierSummary:        carrierSummary,
		CarrierType:           carrierType,
		RelatedDocumentId:     firstNonEmptyID(doc.OriginalDocumentID, doc.SupersededByID),
		FileAvailable:         available,
		FileUnavailableReason: reason,
	}
}

func (s *InvoiceServer) toDetail(v usecase.DocumentDetailView) *pb.InvoiceDocumentDetail {
	doc := v.Document
	out := &pb.InvoiceDocumentDetail{
		Summary:        s.toSummaryWithCarrier(doc, v.CarrierSummary, v.CarrierType),
		IssuerName:     doc.IssuerNameSnapshot,
		IssuerTaxId:    str(doc.IssuerTaxIDSnapshot),
		RecipientName:  doc.RecipientName,
		RecipientTaxId: doc.RecipientTaxID,
		SalesAmount:    fmtInt64(doc.SalesAmount),
		TaxAmount:      fmtInt64(doc.TaxAmount),
		TotalAmount:    fmtInt64(doc.TotalAmount),
		TaxCategory:    fmtInt64(int64(doc.TaxType)),
		InvoiceFileKey: str(doc.PdfObjectKey),
	}
	for _, l := range v.Lines {
		out.Lines = append(out.Lines, &pb.InvoiceLine{
			LineType:    l.LineType,
			Name:        l.Description,
			Quantity:    fmtInt64(int64(l.Quantity)),
			UnitPrice:   fmtInt64(l.UnitPrice),
			NetAmount:   fmtInt64(l.NetAmount),
			TaxCategory: fmtInt64(int64(l.TaxCategory)),
		})
	}
	for _, t := range v.Timeline {
		out.Timeline = append(out.Timeline, &pb.InvoiceTimelineItem{
			OccurredAt: fmtTimeValue(t.OccurredAt),
			Event:      t.Event,
			Note:       t.Note,
		})
	}
	return out
}

func (s *InvoiceServer) toJobInfoViews(rows []domain.OperationView) []*pb.InvoiceJobInfo {
	out := make([]*pb.InvoiceJobInfo, 0, len(rows))
	for _, v := range rows {
		out = append(out, s.toJobInfoView(v))
	}
	return out
}

func (s *InvoiceServer) toJobInfoView(v domain.OperationView) *pb.InvoiceJobInfo {
	op := v.Operation
	policy := s.query.RetryPolicy()
	summary := op.Status
	if meta, ok := codemeta.InvoiceOperationStatusFromValue(op.Status); ok {
		summary = meta.Label
	}
	return &pb.InvoiceJobInfo{
		JobId:         fmtID(op.ID),
		OrderNo:       v.DocumentSourceRef,
		StoreId:       fmtID(v.IssuerRefID),
		OperationType: op.OperationType,
		Status:        op.Status,
		Summary:       summary,
		AttemptCount:  fmtInt64(int64(op.AttemptCount)),
		MaxAttempts:   fmtInt64(int64(op.MaxAttempts)),
		LastAttemptAt: fmtTime(op.StartedAt),
		NextRetryAt:   fmtTimeValue(op.NextAttemptAt),
		RetryPolicy: &pb.RetryPolicy{
			InitialIntervalSeconds: fmtInt64(policy.InitialIntervalSeconds),
			BackoffMultiplier:      fmtInt64(policy.BackoffMultiplier),
			MaxIntervalSeconds:     fmtInt64(policy.MaxIntervalSeconds),
			MaxAttempts:            fmtInt32(policy.MaxAttempts),
		},
		ShipmentUnaffectedNotice: noticeForKind(v.DocumentKind),
		ProviderRequestId:        op.ProviderRequestNo,
		Version:                  fmtInt64(op.Version),
		CanRetry:                 usecase.CanRetryOperation(op.Status),
		CanCancel:                usecase.CanCancelOperation(op.Status),
		ManualReasonCode:         v.DocumentManualReasonCode,
		ExternalInvoiceNo:        v.ExternalInvoiceNo,
		ExternalInvoiceDate:      fmtDate(v.ExternalInvoiceDate),
		ReportedAt:               fmtTime(v.ExternalReportedAt),
		CanReportExternal:        op.Status == operationStatusManualProcessAllowed,
		DocumentKind:             v.DocumentKind,
		NeedsFundingDecision:     usecase.NeedsFundingDecision(v.DocumentStatus, v.DocumentManualReasonCode),
	}
}

func parseListPaging(page, pageSize string) (int32, int32, error) {
	p, ps, err := parsePaging(page, pageSize)
	if err != nil {
		return 0, 0, err
	}
	if ps > usecase.ListMaxPageSize {
		return 0, 0, status.Errorf(codes.InvalidArgument,
			"page_size: must not exceed %d", usecase.ListMaxPageSize)
	}
	return p, ps, nil
}

func parseDates(from, to string) (domain.DateRange, error) {
	dates, err := usecase.ParseInvoiceDateRange(from, to)
	if err != nil {
		return domain.DateRange{}, status.Errorf(codes.InvalidArgument, "%v", err)
	}
	return dates, nil
}

func parseFilterID(s, field string) (*int64, error) {
	if s == "" {
		return nil, nil
	}
	v, err := parseID(s)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%s: %v", field, err)
	}
	return &v, nil
}

func invalidViewError(err error, field string) error {
	if !errors.Is(err, usecase.ErrUnknownView) {
		return nil
	}
	return status.Errorf(codes.InvalidArgument, "%s: %v", field, err)
}

func (s *InvoiceServer) GetSellerInvoiceCapabilitySimple(
	ctx context.Context, req *pb.GetSellerInvoiceCapabilitySimpleRequest,
) (*pb.GetSellerInvoiceCapabilitySimpleResponse, error) {
	if err := requireInternalCall(ctx); err != nil {
		return nil, err
	}
	storeID, err := parseID(req.GetStoreId())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "store_id: %v", err)
	}

	view, err := s.query.GetSellerCapability(ctx, storeID)
	if err != nil {
		if code, msg, ok := bizOf(err); ok {
			return &pb.GetSellerInvoiceCapabilitySimpleResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.query.get_seller_capability.failed", err)
	}
	return &pb.GetSellerInvoiceCapabilitySimpleResponse{
		Code: 0, Message: msgSuccess,
		Data: &pb.GetSellerInvoiceCapabilitySimpleData{
			StoreId:               fmtID(storeID),
			TaxReviewStatus:       view.TaxReviewStatus,
			InvoiceMode:           view.InvoiceMode,
			ProviderStatus:        view.ProviderStatus,
			CanIssueAutomatically: view.CanIssueAutomatically(),
			IntakeLimit:           toIntakeLimit(view.IntakeLimit),
		},
	}, nil
}

func (s *InvoiceServer) WithCalendarMirror(m *usecase.BusinessCalendarMirror) *InvoiceServer {
	s.calendar = m
	return s
}

func (s *InvoiceServer) ReplaceBusinessDayMirror(
	ctx context.Context, req *pb.ReplaceBusinessDayMirrorRequest,
) (*pb.ReplaceBusinessDayMirrorResponse, error) {
	if err := requireInternalCall(ctx); err != nil {
		return nil, err
	}
	if s.calendar == nil {
		return nil, status.Error(codes.Unavailable, "calendar mirror not configured")
	}
	n, err := s.calendar.Replace(ctx, req.GetCoveredFrom(), req.GetCoveredTo(), req.GetHolidayDates())
	if err != nil {
		if errors.Is(err, usecase.ErrInvalidBusinessDayMirror) {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		return nil, s.internal(ctx, "invoice.calendar.replace.failed", err)
	}
	return &pb.ReplaceBusinessDayMirrorResponse{
		Code: 0, Message: msgSuccess,
		Data: &pb.ReplaceBusinessDayMirrorData{HolidayCount: fmtID(int64(n))},
	}, nil
}
