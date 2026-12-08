package grpc

import (
	"context"
	"errors"
	"time"

	pb "github.com/Will413028/hawkr/go-pkg/proto/invoice"
	"github.com/Will413028/hawkr/invoice-service/internal/usecase"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *InvoiceServer) PutSellerProviderCredentials(
	ctx context.Context, req *pb.PutSellerProviderCredentialsRequest,
) (*pb.SellerProviderAccountResponse, error) {
	storeID, err := requirePrincipal(req.GetStoreId(), "store_id")
	if err != nil {
		return nil, err
	}
	version, err := parseVersion(req.GetExpectedVersion())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "expected_version: %v", err)
	}
	return s.providerAccount(ctx, "invoice.provider.put_credentials.failed", func() (usecase.ProviderAccountView, error) {
		return s.providerAccounts.PutCredentials(ctx, usecase.PutProviderCredentialsInput{
			StoreID:         storeID,
			Provider:        req.GetProvider(),
			SellerTaxID:     req.GetSellerTaxId(),
			AppKey:          req.GetAppKey(),
			ConsentVersion:  req.GetConsentVersion(),
			ExpectedVersion: version,
			IdempotencyKey:  req.GetIdempotencyKey(),
		})
	})
}

func (s *InvoiceServer) VerifySellerProviderAccount(
	ctx context.Context, req *pb.VerifySellerProviderAccountRequest,
) (*pb.SellerProviderAccountResponse, error) {
	storeID, err := requirePrincipal(req.GetStoreId(), "store_id")
	if err != nil {
		return nil, err
	}
	version, err := parseVersion(req.GetExpectedVersion())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "expected_version: %v", err)
	}
	return s.providerAccount(ctx, "invoice.provider.verify.failed", func() (usecase.ProviderAccountView, error) {
		return s.providerAccounts.Verify(ctx, usecase.VerifyProviderAccountInput{
			StoreID:         storeID,
			ExpectedVersion: version,
			IdempotencyKey:  req.GetIdempotencyKey(),
		})
	})
}

func (s *InvoiceServer) ActivateSellerProviderAccount(
	ctx context.Context, req *pb.ActivateSellerProviderAccountRequest,
) (*pb.SellerProviderAccountResponse, error) {
	storeID, err := requirePrincipal(req.GetStoreId(), "store_id")
	if err != nil {
		return nil, err
	}
	cutoverAt, err := parseISO8601(req.GetCutoverAt())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "cutover_at: %v", err)
	}
	version, err := parseVersion(req.GetExpectedVersion())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "expected_version: %v", err)
	}
	return s.providerAccount(ctx, "invoice.provider.activate.failed", func() (usecase.ProviderAccountView, error) {
		return s.providerAccounts.Activate(ctx, usecase.ActivateProviderAccountInput{
			StoreID:         storeID,
			CutoverAt:       cutoverAt,
			ExpectedVersion: version,
			IdempotencyKey:  req.GetIdempotencyKey(),
		})
	})
}

func (s *InvoiceServer) RotateSellerProviderCredentials(
	ctx context.Context, req *pb.RotateSellerProviderCredentialsRequest,
) (*pb.SellerProviderAccountResponse, error) {
	storeID, err := requirePrincipal(req.GetStoreId(), "store_id")
	if err != nil {
		return nil, err
	}
	version, err := parseVersion(req.GetExpectedVersion())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "expected_version: %v", err)
	}
	return s.providerAccount(ctx, "invoice.provider.rotate.failed", func() (usecase.ProviderAccountView, error) {
		return s.providerAccounts.RotateCredentials(ctx, usecase.RotateProviderCredentialsInput{
			StoreID:         storeID,
			AppKey:          req.GetAppKey(),
			ExpectedVersion: version,
			IdempotencyKey:  req.GetIdempotencyKey(),
		})
	})
}

func (s *InvoiceServer) HealthCheckProviderAccountForAdmin(
	ctx context.Context, req *pb.HealthCheckProviderAccountForAdminRequest,
) (*pb.GetProviderAccountForAdminResponse, error) {
	actor, err := requirePrincipal(req.GetActorAccountId(), "actor_account_id")
	if err != nil {
		return nil, err
	}
	storeID, err := parseID(req.GetStoreId())
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "store_id: %v", err)
	}
	view, err := s.providerAccounts.HealthCheckForAdmin(ctx, usecase.AdminProviderHealthCheckInput{
		ActorAccountID: actor,
		StoreID:        storeID,
		IdempotencyKey: req.GetIdempotencyKey(),
	})
	if err != nil {
		if st, ok := providerInvalidArgument(err); ok {
			return nil, st
		}
		if code, msg, ok := bizOf(err); ok {
			return &pb.GetProviderAccountForAdminResponse{
				Code: code, Message: msg, Data: toProviderAccountData(view),
			}, nil
		}
		return nil, s.internal(ctx, "invoice.provider.health_check.failed", err)
	}
	return &pb.GetProviderAccountForAdminResponse{
		Code: 0, Message: msgSuccess, Data: toProviderAccountData(view),
	}, nil
}

func (s *InvoiceServer) ReactivateProviderAccountForAdmin(
	ctx context.Context, req *pb.ReactivateProviderAccountForAdminRequest,
) (*pb.GetProviderAccountForAdminResponse, error) {
	in, err := adminProviderActionInput(req.GetActorAccountId(), req.GetStoreId(),
		req.GetReason(), req.GetConfirmed(), req.GetExpectedVersion(), req.GetIdempotencyKey())
	if err != nil {
		return nil, err
	}
	view, err := s.providerAccounts.ReactivateForAdmin(ctx, in)
	if err != nil {
		if st, ok := providerInvalidArgument(err); ok {
			return nil, st
		}
		if code, msg, ok := bizOf(err); ok {
			return &pb.GetProviderAccountForAdminResponse{
				Code: code, Message: msg, Data: toProviderAccountData(view),
			}, nil
		}
		return nil, s.internal(ctx, "invoice.provider.reactivate.failed", err)
	}
	return &pb.GetProviderAccountForAdminResponse{
		Code: 0, Message: msgSuccess, Data: toProviderAccountData(view),
	}, nil
}

func (s *InvoiceServer) DeactivateProviderAccountForAdmin(
	ctx context.Context, req *pb.DeactivateProviderAccountForAdminRequest,
) (*pb.DeactivateProviderAccountForAdminResponse, error) {
	in, err := adminProviderActionInput(req.GetActorAccountId(), req.GetStoreId(),
		req.GetReason(), req.GetConfirmed(), req.GetExpectedVersion(), req.GetIdempotencyKey())
	if err != nil {
		return nil, err
	}
	res, err := s.providerAccounts.DeactivateForAdmin(ctx, in)
	if err != nil {
		if st, ok := providerInvalidArgument(err); ok {
			return nil, st
		}
		if code, msg, ok := bizOf(err); ok {
			return &pb.DeactivateProviderAccountForAdminResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.provider.deactivate.failed", err)
	}
	return &pb.DeactivateProviderAccountForAdminResponse{
		Code: 0, Message: msgSuccess,
		Data: &pb.DeactivateProviderAccountForAdminData{
			StoreId:             fmtInt64(res.StoreID),
			Status:              res.Status,
			DeactivatedAt:       fmtTimeValue(res.OccurredAt),
			AffectedScopeNotice: res.AffectedScope,
			PendingOrderCount:   fmtInt64(res.PendingOrderCount),
			AuditLogId:          fmtID(res.AuditLogID),
		},
	}, nil
}

func (s *InvoiceServer) RevokeProviderAccountForAdmin(
	ctx context.Context, req *pb.RevokeProviderAccountForAdminRequest,
) (*pb.RevokeProviderAccountForAdminResponse, error) {
	in, err := adminProviderActionInput(req.GetActorAccountId(), req.GetStoreId(),
		req.GetReason(), req.GetConfirmed(), req.GetExpectedVersion(), req.GetIdempotencyKey())
	if err != nil {
		return nil, err
	}
	res, err := s.providerAccounts.RevokeForAdmin(ctx, in)
	if err != nil {
		if st, ok := providerInvalidArgument(err); ok {
			return nil, st
		}
		if code, msg, ok := bizOf(err); ok {
			return &pb.RevokeProviderAccountForAdminResponse{Code: code, Message: msg}, nil
		}
		return nil, s.internal(ctx, "invoice.provider.revoke.failed", err)
	}
	return &pb.RevokeProviderAccountForAdminResponse{
		Code: 0, Message: msgSuccess,
		Data: &pb.RevokeProviderAccountForAdminData{
			StoreId:             fmtInt64(res.StoreID),
			Status:              res.Status,
			RevokedAt:           fmtTimeValue(res.OccurredAt),
			AffectedScopeNotice: res.AffectedScope,
			PendingOrderCount:   fmtInt64(res.PendingOrderCount),
			AuditLogId:          fmtID(res.AuditLogID),
		},
	}, nil
}

func (s *InvoiceServer) providerAccount(
	ctx context.Context, event string, run func() (usecase.ProviderAccountView, error),
) (*pb.SellerProviderAccountResponse, error) {
	view, err := run()
	if err != nil {
		if st, ok := providerInvalidArgument(err); ok {
			return nil, st
		}
		if code, msg, ok := bizOf(err); ok {
			return &pb.SellerProviderAccountResponse{
				Code: code, Message: msg, Data: toProviderAccountData(view),
			}, nil
		}
		return nil, s.internal(ctx, event, err)
	}
	return &pb.SellerProviderAccountResponse{
		Code: 0, Message: msgSuccess, Data: toProviderAccountData(view),
	}, nil
}

func adminProviderActionInput(
	actorAccountID int64, storeID, reason string, confirmed bool, expectedVersion, idempotencyKey string,
) (usecase.AdminProviderActionInput, error) {
	actor, err := requirePrincipal(actorAccountID, "actor_account_id")
	if err != nil {
		return usecase.AdminProviderActionInput{}, err
	}
	id, err := parseID(storeID)
	if err != nil {
		return usecase.AdminProviderActionInput{}, status.Errorf(codes.InvalidArgument, "store_id: %v", err)
	}
	version, err := parseVersion(expectedVersion)
	if err != nil {
		return usecase.AdminProviderActionInput{}, status.Errorf(codes.InvalidArgument, "expected_version: %v", err)
	}
	return usecase.AdminProviderActionInput{
		ActorAccountID:  actor,
		StoreID:         id,
		Reason:          reason,
		Confirmed:       confirmed,
		ExpectedVersion: version,
		IdempotencyKey:  idempotencyKey,
	}, nil
}

func providerInvalidArgument(err error) (error, bool) {
	switch {
	case errors.Is(err, usecase.ErrProviderUnsupported),
		errors.Is(err, usecase.ErrProviderTaxIDInvalid),
		errors.Is(err, usecase.ErrProviderAppKeyRequired),
		errors.Is(err, usecase.ErrProviderAppKeyTooLong),
		errors.Is(err, usecase.ErrProviderCutoverInvalid),
		errors.Is(err, usecase.ErrProviderCutoverInPast),
		errors.Is(err, usecase.ErrProviderReasonRequired),
		errors.Is(err, usecase.ErrProviderReasonTooLong),
		errors.Is(err, usecase.ErrProviderConfirmRequired),
		errors.Is(err, usecase.ErrProviderConsentRequired),
		errors.Is(err, usecase.ErrProviderConsentTooLong):
		return status.Errorf(codes.InvalidArgument, "%v", err), true
	}
	return nil, false
}

func parseISO8601(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, errEmptyID
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, err
	}
	return t.UTC(), nil
}
