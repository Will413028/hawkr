//go:build integration

package buyer_test

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/buyer/v1alpha1"
	reviewpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/review/v1alpha1"
	reviewconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/review/v1alpha1/reviewv1alpha1connect"
	sellerpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	sellerconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1/sellerv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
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

func TestRestrictedBuyerSeesWhyAStoreCannotBeOpened(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	if _, _, err := f.module.RestrictBuyer(ctx, buyer.RestrictInput{BuyerID: f.buyerID, Category: policy.Fraud, SourceRef: "case:1"}); err != nil {
		t.Fatal(err)
	}
	client := sellerconnect.NewSellerAppServiceClient(f.http, f.base, clientOptions(f.buyerToken)...)

	opening, err := client.GetMyStoreOpening(ctx, connect.NewRequest(&sellerpb.GetMyStoreOpeningRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	reasons := opening.Msg.GetUnavailabilities()
	if opening.Msg.GetCanApplyStore() || len(reasons) != 1 ||
		reasons[0].GetReason() != sellerpb.StoreOpeningUnavailableReason_STORE_OPENING_UNAVAILABLE_REASON_BUYER_RESTRICTED || reasons[0].GetMessage().GetMessage() == "" {
		t.Fatalf("受限時的開店入口 = %v", opening.Msg)
	}

	request := &sellerpb.ApplyStoreRequest{StoreName: "測試小店"}
	for _, a := range seller.CurrentApplyAcceptances() {
		request.AcceptedAgreements = append(request.AcceptedAgreements, &sellerpb.AgreementAcceptance{Kind: rpc.EnumToProto[sellerpb.AgreementKind](a.Kind), Version: a.Version})
	}
	_, err = client.ApplyStore(ctx, connect.NewRequest(request))
	wantCode(t, err, connect.CodePermissionDenied, "BUYER_RESTRICTED")
	if got := localizedSentence(t, err); got != reasons[0].GetMessage().GetMessage() {
		t.Fatalf("ApplyStore 的句子 %q 與開店入口的 %q 不同", got, reasons[0].GetMessage().GetMessage())
	}
}

func localizedSentence(t *testing.T, err error) string {
	t.Helper()
	ce, ok := errors.AsType[*connect.Error](err)
	if !ok {
		t.Fatalf("err=%v", err)
	}
	for _, detail := range ce.Details() {
		value, e := detail.Value()
		if e != nil {
			t.Fatal(e)
		}
		if m, ok := value.(*errdetails.LocalizedMessage); ok {
			return m.GetMessage()
		}
	}
	return ""
}
