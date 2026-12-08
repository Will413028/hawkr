package grpc

import (
	"context"

	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	pb "github.com/Will413028/hawkr/go-pkg/proto/invoice"
	"github.com/Will413028/hawkr/invoice-service/internal/usecase"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *InvoiceServer) ResendInvoiceNotification(
	ctx context.Context, req *pb.ResendInvoiceNotificationRequest,
) (*pb.ResendInvoiceNotificationResponse, error) {
	storeID, err := requirePrincipal(req.GetStoreId(), "store_id")
	if err != nil {
		return nil, err
	}
	documentID, err := parseID(req.GetDocumentId())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "document_id: %v", err)
	}
	res, err := s.resends.ResendForSeller(ctx, storeID, documentID)
	return s.resendResponse(ctx, "invoice.seller.notification_resend.failed", res, err)
}

func (s *InvoiceServer) ResendBuyerInvoiceNotification(
	ctx context.Context, req *pb.ResendBuyerInvoiceNotificationRequest,
) (*pb.ResendInvoiceNotificationResponse, error) {
	buyerID, err := requirePrincipal(req.GetBuyerId(), "buyer_id")
	if err != nil {
		return nil, err
	}
	documentID, err := parseID(req.GetDocumentId())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "document_id: %v", err)
	}
	res, err := s.resends.ResendForBuyer(ctx, buyerID, documentID)
	return s.resendResponse(ctx, "invoice.buyer.notification_resend.failed", res, err)
}

func (s *InvoiceServer) ResendInvoiceNotificationForAdmin(
	ctx context.Context, req *pb.ResendInvoiceNotificationForAdminRequest,
) (*pb.ResendInvoiceNotificationResponse, error) {
	if _, err := requirePrincipal(req.GetActorAccountId(), "actor_account_id"); err != nil {
		return nil, err
	}
	documentID, err := parseID(req.GetDocumentId())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "document_id: %v", err)
	}
	res, err := s.resends.ResendForAdmin(ctx, documentID)
	return s.resendResponse(ctx, "invoice.admin.notification_resend.failed", res, err)
}

func (s *InvoiceServer) resendResponse(
	ctx context.Context, event string, res usecase.ResendResult, err error,
) (*pb.ResendInvoiceNotificationResponse, error) {
	if err != nil {
		if code, msg, ok := bizOf(err); ok {
			if code == bizcode.InvoiceNotificationResendTooFrequent {
				return nil, status.Errorf(codes.ResourceExhausted, "[%d] %s", code, msg)
			}
			return &pb.ResendInvoiceNotificationResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, event, err)
	}
	return &pb.ResendInvoiceNotificationResponse{
		Code: 0, Message: msgSuccess,
		Data: &pb.ResendInvoiceNotificationData{
			Resent:   res.Resent,
			SentAt:   fmtTimeValue(res.SentAt),
			ToMasked: res.ToMasked,
		},
	}, nil
}
