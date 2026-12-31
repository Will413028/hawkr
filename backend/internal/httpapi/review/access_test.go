package review

import (
	"context"
	"strings"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
)

var testAccess = map[string]rpc.Access{
	"/hawkr.review.v1alpha1.ReviewAppService/CreateReview":             {Identities: rpc.CallerBuyer},
	"/hawkr.review.v1alpha1.ReviewAppService/GetReview":                {Identities: rpc.CallerBuyer},
	"/hawkr.review.v1alpha1.ReviewAppService/ListMyReviews":            {Identities: rpc.CallerBuyer},
	"/hawkr.review.v1alpha1.ReviewAppService/ListOwnStoreReviews":      {Identities: rpc.CallerStore},
	"/hawkr.review.v1alpha1.ReviewAppService/ReplyReview":              {Identities: rpc.CallerAccount | rpc.CallerStore},
	"/hawkr.review.v1alpha1.ReviewPublicService/GetProductReviewStats": {},
	"/hawkr.review.v1alpha1.ReviewPublicService/GetStoreReviewStats":   {},
	"/hawkr.review.v1alpha1.ReviewPublicService/ListProductReviews":    {Identities: rpc.CallerBuyer, ViewerReadable: true},
	"/hawkr.review.v1alpha1.ReviewPublicService/ListStoreReviews":      {Identities: rpc.CallerBuyer, ViewerReadable: true},
}

func init() {
	for procedure, declared := range SellerDeclarations() {
		if access, ok := testAccess[procedure]; ok {
			access.Seller = declared
			testAccess[procedure] = access
		}
	}
}

func accessCtx(method string, ctx context.Context) context.Context {
	for procedure, access := range testAccess {
		if strings.HasSuffix(procedure, "/"+method) {
			return rpc.WithAccess(ctx, procedure, access)
		}
	}
	panic("no access declaration for " + method)
}
