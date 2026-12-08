package grpc

import (
	"context"
	"errors"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"

	pb "github.com/Will413028/hawkr/go-pkg/proto/invoice"
	"github.com/Will413028/hawkr/invoice-service/internal/usecase"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const clearDefaultSentinel = "0"

func (s *InvoiceServer) CreateBuyerInvoiceProfile(
	ctx context.Context, req *pb.CreateBuyerInvoiceProfileRequest,
) (*pb.BuyerInvoiceProfileResponse, error) {
	buyerID, err := requirePrincipal(req.GetBuyerId(), "buyer_id")
	if err != nil {
		return nil, err
	}

	profile, err := s.prefs.Create(ctx, usecase.CreateProfileInput{
		BuyerID:        buyerID,
		CarrierType:    req.GetCarrierType(),
		Value:          req.GetValue(),
		BuyerTaxID:     req.GetBuyerTaxId(),
		BuyerName:      req.GetBuyerName(),
		Label:          req.GetLabel(),
		SetDefault:     req.GetSetDefault(),
		IdempotencyKey: req.GetIdempotencyKey(),
	})
	if err != nil {
		if errors.Is(err, usecase.ErrIdempotencyKeyReused) {
			return &pb.BuyerInvoiceProfileResponse{
				Code:    bizcode.InvoiceIdempotencyPayloadMismatch,
				Message: "相同的 Idempotency-Key 已用於不同的請求內容",
			}, nil
		}
		if code, msg, ok := bizOf(err); ok {
			return &pb.BuyerInvoiceProfileResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.preference.create.failed", err)
	}
	return &pb.BuyerInvoiceProfileResponse{Code: 0, Message: msgSuccess, Data: toProfileInfo(profile)}, nil
}

func (s *InvoiceServer) UpdateBuyerInvoiceProfile(
	ctx context.Context, req *pb.UpdateBuyerInvoiceProfileRequest,
) (*pb.BuyerInvoiceProfileResponse, error) {
	buyerID, err := requirePrincipal(req.GetBuyerId(), "buyer_id")
	if err != nil {
		return nil, err
	}
	profileID, err := parseID(req.GetProfileId())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "profile_id: %v", err)
	}

	profile, err := s.prefs.Update(ctx, usecase.UpdateProfileInput{
		BuyerID:    buyerID,
		ProfileID:  profileID,
		Value:      req.GetValue(),
		BuyerTaxID: req.GetBuyerTaxId(),
		BuyerName:  req.GetBuyerName(),
		Label:      req.GetLabel(),
	})
	if err != nil {
		if code, msg, ok := bizOf(err); ok {
			return &pb.BuyerInvoiceProfileResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.preference.update.failed", err)
	}
	return &pb.BuyerInvoiceProfileResponse{Code: 0, Message: msgSuccess, Data: toProfileInfo(profile)}, nil
}

func (s *InvoiceServer) DeleteBuyerInvoiceProfile(
	ctx context.Context, req *pb.DeleteBuyerInvoiceProfileRequest,
) (*pb.DeleteBuyerInvoiceProfileResponse, error) {
	buyerID, err := requirePrincipal(req.GetBuyerId(), "buyer_id")
	if err != nil {
		return nil, err
	}
	profileID, err := parseID(req.GetProfileId())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "profile_id: %v", err)
	}

	if err := s.prefs.Delete(ctx, buyerID, profileID); err != nil {
		if code, msg, ok := bizOf(err); ok {
			return &pb.DeleteBuyerInvoiceProfileResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.preference.delete.failed", err)
	}
	return &pb.DeleteBuyerInvoiceProfileResponse{Code: 0, Message: msgSuccess, Deleted: true}, nil
}

func (s *InvoiceServer) SetDefaultBuyerInvoiceProfile(
	ctx context.Context, req *pb.SetDefaultBuyerInvoiceProfileRequest,
) (*pb.BuyerInvoiceProfileResponse, error) {
	buyerID, err := requirePrincipal(req.GetBuyerId(), "buyer_id")
	if err != nil {
		return nil, err
	}

	if req.GetProfileId() == clearDefaultSentinel {
		if err := s.prefs.ClearDefault(ctx, buyerID); err != nil {
			if code, msg, ok := bizOf(err); ok {
				return &pb.BuyerInvoiceProfileResponse{Code: code, Message: msg}, nil
			}
			return nil, s.internal(ctx, "invoice.preference.clear_default.failed", err)
		}
		return &pb.BuyerInvoiceProfileResponse{
			Code:    0,
			Message: msgSuccess,
			Data:    &pb.InvoiceProfileInfo{ProfileId: clearDefaultSentinel, IsDefault: false},
		}, nil
	}

	profileID, err := parseID(req.GetProfileId())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "profile_id: %v", err)
	}

	profile, err := s.prefs.SetDefault(ctx, buyerID, profileID)
	if err != nil {
		if code, msg, ok := bizOf(err); ok {
			return &pb.BuyerInvoiceProfileResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.preference.set_default.failed", err)
	}
	return &pb.BuyerInvoiceProfileResponse{Code: 0, Message: msgSuccess, Data: toProfileInfo(profile)}, nil
}
