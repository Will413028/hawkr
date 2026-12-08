package grpc

import (
	"context"
	"errors"

	pb "github.com/Will413028/hawkr/go-pkg/proto/invoice"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Will413028/hawkr/invoice-service/internal/usecase"
)

func (s *InvoiceServer) GetInvoiceDocumentFile(
	ctx context.Context, req *pb.GetInvoiceDocumentFileRequest,
) (*pb.GetInvoiceDocumentFileResponse, error) {
	buyerID, err := requirePrincipal(req.GetBuyerId(), "buyer_id")
	if err != nil {
		return nil, err
	}
	documentID, err := parseID(req.GetDocumentId())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "document_id: %v", err)
	}

	res, err := s.files.Resolve(ctx, usecase.FileRequest{
		Actor:      usecase.FileActorBuyer,
		DocumentID: documentID,
		BuyerID:    buyerID,
		Style:      req.GetStyle(),
	})
	if err != nil {
		if errors.Is(err, usecase.ErrInvalidFileStyle) {
			return nil, status.Errorf(codes.InvalidArgument, "style: %v", err)
		}
		if code, msg, ok := bizOf(err); ok {
			return &pb.GetInvoiceDocumentFileResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.document_file.resolve.failed", err)
	}

	return &pb.GetInvoiceDocumentFileResponse{
		Code: 0, Message: msgSuccess,
		Data: &pb.InvoiceFileData{
			DocumentId:     fmtID(res.DocumentID),
			InvoiceFileKey: res.ObjectKey,
			FileName:       res.FileName,
			Style:          res.Style,
		},
	}, nil
}
