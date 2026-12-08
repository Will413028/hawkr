package grpc

import (
	"context"
	"errors"

	pb "github.com/Will413028/hawkr/go-pkg/proto/invoice"
	"github.com/Will413028/hawkr/invoice-service/internal/usecase"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *InvoiceServer) RespondSellerInvoiceComplaint(
	ctx context.Context, req *pb.RespondSellerInvoiceComplaintRequest,
) (*pb.InvoiceComplaintResponse, error) {
	storeID, err := requirePrincipal(req.GetStoreId(), "store_id")
	if err != nil {
		return nil, err
	}
	complaintID, err := parseID(req.GetComplaintId())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "complaint_id: %v", err)
	}
	version, err := parseVersion(req.GetExpectedVersion())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "expected_version: %v", err)
	}

	view, err := s.sellerComplaints.Respond(ctx, usecase.RespondComplaintInput{
		StoreID:         storeID,
		ComplaintID:     complaintID,
		Action:          req.GetAction(),
		Note:            req.GetNote(),
		ExpectedVersion: version,
		IdempotencyKey:  req.GetIdempotencyKey(),
	})
	if err != nil {
		if errors.Is(err, usecase.ErrComplaintActionInvalid) {
			return nil, status.Errorf(codes.InvalidArgument, "action: %v", err)
		}
		if st, ok := complaintInvalidArgument(err); ok {
			return nil, st
		}
		if code, msg, ok := bizOf(err); ok {
			return &pb.InvoiceComplaintResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.complaint.seller_respond.failed", err)
	}
	info := toComplaintInfo(view)
	s.fillOneBuyerName(ctx, info, view)
	return &pb.InvoiceComplaintResponse{Code: 0, Message: msgSuccess, Data: info}, nil
}

func (s *InvoiceServer) ReportExternalIssuance(
	ctx context.Context, req *pb.ReportExternalIssuanceRequest,
) (*pb.GetSellerInvoiceJobResponse, error) {
	storeID, err := requirePrincipal(req.GetStoreId(), "store_id")
	if err != nil {
		return nil, err
	}
	jobID, err := parseID(req.GetJobId())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "job_id: %v", err)
	}
	version, err := parseVersion(req.GetExpectedVersion())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "expected_version: %v", err)
	}

	view, err := s.sellerJobs.ReportExternalIssuance(ctx, usecase.ReportExternalIssuanceInput{
		StoreID:           storeID,
		JobID:             jobID,
		InvoiceNo:         req.GetInvoiceNumber(),
		InvoiceDate:       req.GetInvoiceDate(),
		EvidenceAssetKeys: req.GetEvidenceAssetKeys(),
		Note:              req.GetNote(),
		ExpectedVersion:   version,
		IdempotencyKey:    req.GetIdempotencyKey(),
	})
	if err != nil {
		if st, ok := externalIssuanceInvalidArgument(err); ok {
			return nil, st
		}
		if code, msg, ok := bizOf(err); ok {
			return &pb.GetSellerInvoiceJobResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.seller.external_issuance.failed", err)
	}
	return &pb.GetSellerInvoiceJobResponse{Code: 0, Message: msgSuccess, Data: s.toJobInfoView(view)}, nil
}

func externalIssuanceInvalidArgument(err error) (error, bool) {
	switch {
	case errors.Is(err, usecase.ErrExternalInvoiceNoInvalid),
		errors.Is(err, usecase.ErrExternalInvoiceDateInvalid),
		errors.Is(err, usecase.ErrExternalInvoiceDateTooEarly),
		errors.Is(err, usecase.ErrJobNoteTooLong),
		errors.Is(err, usecase.ErrExternalEvidenceTooMany),
		errors.Is(err, usecase.ErrExternalEvidenceInvalid):
		return status.Errorf(codes.InvalidArgument, "%v", err), true
	}
	return nil, false
}
