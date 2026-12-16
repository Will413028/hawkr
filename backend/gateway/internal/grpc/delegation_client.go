package grpc

import (
	"context"
	"fmt"
	"time"

	pkgdelegation "github.com/Will413028/hawkr/go-pkg/delegation"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	accountpb "github.com/Will413028/hawkr/go-pkg/proto/account"
	commonpb "github.com/Will413028/hawkr/go-pkg/proto/common"
	orderpb "github.com/Will413028/hawkr/go-pkg/proto/order"
	sellerpb "github.com/Will413028/hawkr/go-pkg/proto/seller"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func withDeadline(ctx context.Context, deadlineMs int) (context.Context, context.CancelFunc) {
	if deadlineMs <= 0 {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, time.Duration(deadlineMs)*time.Millisecond)
}

func requireCapability(d *commonpb.DelegationContext, rpc string, want pkgdelegation.Capability) error {
	got := pkgdelegation.Capability(d.GetCapability())
	if got == want {
		return nil
	}
	zap.L().Error("Delegation.capability.mismatch",
		zap.String("rpc", rpc), zap.String("want", string(want)), zap.String("got", string(got)))
	return status.Error(codes.PermissionDenied, fmt.Sprintf("[%d] delegation capability mismatch: %s requires %q but the context carries %q",
		bizcode.DelegationInternalContractMismatch, rpc, want, got))
}

func (c *AccountClient) RecordAuditIntent(ctx context.Context, req *accountpb.RecordAuditIntentRequest, deadlineMs int) (*accountpb.RecordAuditIntentResponse, error) {
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.delegation.RecordAuditIntent(ctx, req)
}

func (c *AccountClient) ConfirmAuditResult(ctx context.Context, req *accountpb.ConfirmAuditResultRequest, deadlineMs int) (*accountpb.ConfirmAuditResultResponse, error) {
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.delegation.ConfirmAuditResult(ctx, req)
}

func (c *AccountClient) GetDelegationSessionSummary(ctx context.Context, sessionID string, deadlineMs int) (*accountpb.GetSessionSummaryResponse, error) {
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.delegation.GetSessionSummary(ctx, &accountpb.GetSessionSummaryRequest{SessionId: sessionID})
}

func (c *SellerClient) GetStoreStateForGuard(ctx context.Context, storeID int64, deadlineMs int) (*sellerpb.SellerResponse, error) {
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.client.GetSeller(ctx, &sellerpb.GetSellerRequest{StoreId: storeID})
}

func (c *OrderClient) GetSellerOrdersForDelegation(ctx context.Context, req *orderpb.GetSellerOrdersRequest, deadlineMs int) (*orderpb.GetSellerOrdersResponse, error) {
	if err := requireCapability(req.GetDelegation(), "OrderService.GetSellerOrders", pkgdelegation.CapOrdersRead); err != nil {
		return nil, err
	}
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.orderClient.GetSellerOrders(ctx, req)
}

func (c *OrderClient) GetSellerOrderDetailForDelegation(ctx context.Context, req *orderpb.GetSellerOrderDetailRequest, deadlineMs int) (*orderpb.GetSellerOrderDetailResponse, error) {
	if err := requireCapability(req.GetDelegation(), "OrderService.GetSellerOrderDetail", pkgdelegation.CapOrdersRead); err != nil {
		return nil, err
	}
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.orderClient.GetSellerOrderDetail(ctx, req)
}
