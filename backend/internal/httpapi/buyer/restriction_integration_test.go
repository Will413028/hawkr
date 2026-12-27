//go:build integration

package buyer_test

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/buyer/v1alpha1"
	reviewpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/review/v1alpha1"
	reviewconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/review/v1alpha1/reviewv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

func TestRestrictedBuyerSeesTheReasonOnReviewAndStillWritesAnAddress(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	if _, _, err := f.module.RestrictBuyer(ctx, buyer.RestrictInput{BuyerID: f.buyerID, Category: policy.Fraud, SourceRef: "case:1"}); err != nil {
		t.Fatal(err)
	}
	_, err := reviewconnect.NewReviewAppServiceClient(f.http, f.base, clientOptions(f.buyerToken)...).CreateReview(ctx, connect.NewRequest(&reviewpb.CreateReviewRequest{}))
	wantCode(t, err, connect.CodePermissionDenied, "BUYER_RESTRICTED")
	if _, err := f.app.CreateAddress(ctx, connect.NewRequest(&pb.CreateAddressRequest{Address: address("王小明收件人")})); err != nil {
		t.Fatalf("受限的買家寫地址要照常：%v", err)
	}
}
