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
	productpb "github.com/Will413028/hawkr/go-pkg/proto/product"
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

func (c *AccountClient) RecordAuditIntentBatch(ctx context.Context, req *accountpb.RecordAuditIntentBatchRequest, deadlineMs int) (*accountpb.RecordAuditIntentBatchResponse, error) {
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.delegation.RecordAuditIntentBatch(ctx, req)
}

func (c *AccountClient) ConfirmAuditResultBatch(ctx context.Context, req *accountpb.ConfirmAuditResultBatchRequest, deadlineMs int) (*accountpb.ConfirmAuditResultBatchResponse, error) {
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.delegation.ConfirmAuditResultBatch(ctx, req)
}

func (c *AccountClient) ListDelegationAuditLogs(ctx context.Context, req *accountpb.ListAuditLogsRequest, deadlineMs int) (*accountpb.ListAuditLogsResponse, error) {
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.delegation.ListAuditLogs(ctx, req)
}

func (c *AccountClient) GetDelegationSessionSummary(ctx context.Context, sessionID string, deadlineMs int) (*accountpb.GetSessionSummaryResponse, error) {
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.delegation.GetSessionSummary(ctx, &accountpb.GetSessionSummaryRequest{SessionId: sessionID})
}

func (c *AccountClient) ListDelegationSessions(ctx context.Context, req *accountpb.ListSessionsRequest, deadlineMs int) (*accountpb.ListSessionsResponse, error) {
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.delegation.ListSessions(ctx, req)
}

func (c *AccountClient) ListAllDelegationAuditLogs(ctx context.Context, req *accountpb.ListAllAuditLogsRequest, deadlineMs int) (*accountpb.ListAllAuditLogsResponse, error) {
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.delegation.ListAllAuditLogs(ctx, req)
}

func (c *AccountClient) ListDelegationAuthorizations(ctx context.Context, req *accountpb.ListDelegationAuthorizationsRequest, deadlineMs int) (*accountpb.ListDelegationAuthorizationsResponse, error) {
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.delegation.ListDelegationAuthorizations(ctx, req)
}

func (c *AccountClient) GetDelegationAuthorization(ctx context.Context, req *accountpb.GetDelegationAuthorizationRequest, deadlineMs int) (*accountpb.GetDelegationAuthorizationResponse, error) {
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.delegation.GetDelegationAuthorization(ctx, req)
}

func (c *AccountClient) GrantDelegationAuthorization(ctx context.Context, req *accountpb.GrantDelegationAuthorizationRequest, deadlineMs int) (*accountpb.GrantDelegationAuthorizationResponse, error) {
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.delegation.GrantDelegationAuthorization(ctx, req)
}

func (c *AccountClient) UpdateDelegationAuthorization(ctx context.Context, req *accountpb.UpdateDelegationAuthorizationRequest, deadlineMs int) (*accountpb.UpdateDelegationAuthorizationResponse, error) {
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.delegation.UpdateDelegationAuthorization(ctx, req)
}

func (c *AccountClient) RevokeDelegationAuthorization(ctx context.Context, req *accountpb.RevokeDelegationAuthorizationRequest, deadlineMs int) (*accountpb.RevokeDelegationAuthorizationResponse, error) {
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.delegation.RevokeDelegationAuthorization(ctx, req)
}

func (c *AccountClient) ListDelegationAuthorizationHistory(ctx context.Context, req *accountpb.ListDelegationAuthorizationHistoryRequest, deadlineMs int) (*accountpb.ListDelegationAuthorizationHistoryResponse, error) {
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.delegation.ListDelegationAuthorizationHistory(ctx, req)
}

func (c *SellerClient) GetStoreStateForGuard(ctx context.Context, storeID int64, deadlineMs int) (*sellerpb.SellerResponse, error) {
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.client.GetSeller(ctx, &sellerpb.GetSellerRequest{StoreId: storeID})
}

func (c *ProductClient) GetProductListForDelegation(ctx context.Context, req *productpb.GetProductListRequest, deadlineMs int) (*productpb.GetProductListResponse, error) {
	if err := requireCapability(req.GetDelegation(), "ProductService.GetProductList", pkgdelegation.CapProductsRead); err != nil {
		return nil, err
	}
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.client.GetProductList(ctx, req)
}

func (c *ProductClient) GetProductForDelegation(ctx context.Context, req *productpb.GetProductRequest, deadlineMs int) (*productpb.GetProductResponse, error) {
	if err := requireCapability(req.GetDelegation(), "ProductService.GetProduct", pkgdelegation.CapProductsRead); err != nil {
		return nil, err
	}
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.client.GetProduct(ctx, req)
}

func (c *ProductClient) CreateProductForDelegation(ctx context.Context, req *productpb.CreateProductRequest, deadlineMs int) (*productpb.CreateProductResponse, error) {
	if err := requireCapability(req.GetDelegation(), "ProductService.CreateProduct", pkgdelegation.CapProductsWrite); err != nil {
		return nil, err
	}
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.client.CreateProduct(ctx, req)
}

func (c *ProductClient) UpdateProductForDelegation(ctx context.Context, req *productpb.UpdateProductRequest, deadlineMs int) (*productpb.UpdateProductResponse, error) {
	if err := requireCapability(req.GetDelegation(), "ProductService.UpdateProduct", pkgdelegation.CapProductsWrite); err != nil {
		return nil, err
	}
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.client.UpdateProduct(ctx, req)
}

func (c *ProductClient) UpdateSellerProductStatusForDelegation(ctx context.Context, req *productpb.UpdateSellerProductStatusRequest, deadlineMs int) (*productpb.UpdateProductResponse, error) {
	if err := requireCapability(req.GetDelegation(), "ProductService.UpdateSellerProductStatus", pkgdelegation.CapProductsPublish); err != nil {
		return nil, err
	}
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.client.UpdateSellerProductStatus(ctx, req)
}

func (c *ProductClient) BatchGetSellerProductsForDelegation(ctx context.Context, req *productpb.BatchGetSellerProductsForDelegationRequest, deadlineMs int) (*productpb.BatchGetSellerProductsForDelegationResponse, error) {
	if err := requireCapability(req.GetDelegation(), "ProductService.BatchGetSellerProductsForDelegation", pkgdelegation.CapProductsRead); err != nil {
		return nil, err
	}
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.client.BatchGetSellerProductsForDelegation(ctx, req)
}

func (c *ProductClient) BatchUpdateSellerProductStatusForDelegation(ctx context.Context, req *productpb.BatchUpdateSellerProductStatusRequest, deadlineMs int) (*productpb.BatchUpdateSellerProductStatusResponse, error) {
	if err := requireCapability(req.GetDelegation(), "ProductService.BatchUpdateSellerProductStatus", pkgdelegation.CapProductsPublish); err != nil {
		return nil, err
	}
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.client.BatchUpdateSellerProductStatus(ctx, req)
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
