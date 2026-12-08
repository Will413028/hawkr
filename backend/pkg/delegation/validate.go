package delegation

import (
	"context"
	"fmt"

	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	commonpb "github.com/Will413028/hawkr/go-pkg/proto/common"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Capability string

const (
	CapStorefrontRead  Capability = "storefront.read"
	CapStorefrontWrite Capability = "storefront.write"
	CapProductsRead    Capability = "products.read"
	CapProductsWrite   Capability = "products.write"
	CapProductsPublish Capability = "products.publish"
	CapPostsRead       Capability = "posts.read"
	CapPostsWrite      Capability = "posts.write"
	CapPostsPublish    Capability = "posts.publish"
	CapOrdersRead      Capability = "orders.read"
)

var AllCapabilities = []Capability{
	CapStorefrontRead,
	CapStorefrontWrite,
	CapProductsRead,
	CapProductsWrite,
	CapProductsPublish,
	CapPostsRead,
	CapPostsWrite,
	CapPostsPublish,
	CapOrdersRead,
}

var knownCapabilities = func() map[Capability]struct{} {
	m := make(map[Capability]struct{}, len(AllCapabilities))
	for _, c := range AllCapabilities {
		m[c] = struct{}{}
	}
	return m
}()

func IsKnown(cap Capability) bool {
	_, ok := knownCapabilities[cap]
	return ok
}

func requiresAuditLogID(cap Capability) bool {
	switch cap {
	case CapStorefrontWrite, CapProductsWrite, CapProductsPublish, CapPostsWrite, CapPostsPublish:
		return true
	default:
		return false
	}
}

type Option func(*options)

type options struct {
	requestIdempotencyKey    string
	requestIdempotencyKeySet bool
}

func WithRequestIdempotencyKey(key string) Option {
	return func(o *options) {
		o.requestIdempotencyKey = key
		o.requestIdempotencyKeySet = true
	}
}

func bizStatus(c codes.Code, code int32, msg string) error {
	return status.Error(c, fmt.Sprintf("[%d] %s", code, msg))
}

func InvalidCommand(msg string) error {
	return bizStatus(codes.InvalidArgument, bizcode.DelegationInvalidCommand, msg)
}

func contractMismatch(c codes.Code, msg string) error {
	return bizStatus(c, bizcode.DelegationInternalContractMismatch, msg)
}

func Validate(_ context.Context, d *commonpb.DelegationContext, storeID int64, cap Capability, opts ...Option) error {
	if d == nil {
		return nil
	}

	var o options
	for _, opt := range opts {
		opt(&o)
	}

	if d.GetSessionId() == "" || d.GetOperatorAdminId() == "" || d.GetCapability() == "" {
		return contractMismatch(codes.InvalidArgument,
			"delegation context is missing session_id / operator_admin_id / capability")
	}

	if requiresAuditLogID(cap) && d.GetAuditLogId() == "" {
		return contractMismatch(codes.InvalidArgument,
			"delegation context is missing audit_log_id for a mutating capability")
	}

	if !IsKnown(Capability(d.GetCapability())) {
		return contractMismatch(codes.PermissionDenied,
			"delegation capability is not recognised")
	}

	if Capability(d.GetCapability()) != cap {
		return contractMismatch(codes.PermissionDenied,
			"delegation capability does not match the capability this RPC requires")
	}

	if storeID <= 0 {
		return contractMismatch(codes.InvalidArgument,
			"delegation request is missing its owner store id")
	}

	if o.requestIdempotencyKeySet &&
		o.requestIdempotencyKey != "" && d.GetIdempotencyKey() != "" &&
		o.requestIdempotencyKey != d.GetIdempotencyKey() {
		return contractMismatch(codes.InvalidArgument,
			"idempotency_key differs between request and delegation context")
	}

	return nil
}

func IsDelegated(d *commonpb.DelegationContext) bool { return d != nil }

type ctxKey struct{}

func NewContext(ctx context.Context, d *commonpb.DelegationContext) context.Context {
	return context.WithValue(ctx, ctxKey{}, d)
}

func FromContext(ctx context.Context) (*commonpb.DelegationContext, bool) {
	d, ok := ctx.Value(ctxKey{}).(*commonpb.DelegationContext)
	if !ok || d == nil {
		return nil, false
	}
	return d, true
}
