package review

import (
	"google.golang.org/protobuf/reflect/protoreflect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/review/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/review/v1alpha1/reviewv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

const (
	buyerOnlyReason = "只有買家身分能做的動作（店家沒有對應的動作），沒有賣家能力可宣告"
	ownStoreReason  = "review.ListOwnStoreReviews 只以 handler 推導的店家 ID 讀這家店的公開可讀評價，模組不檢查賣家能力，停權的店家仍可讀自己店的評價"
)

var declarations = map[string]rpc.SellerAccess{
	reviewv1alpha1connect.ReviewAppServiceReplyReviewProcedure:         rpc.InModule(seller.CapMarketing),
	reviewv1alpha1connect.ReviewAppServiceListOwnStoreReviewsProcedure: rpc.Exempt(ownStoreReason),

	reviewv1alpha1connect.ReviewAppServiceGetReviewProcedure:     rpc.Exempt(buyerOnlyReason),
	reviewv1alpha1connect.ReviewAppServiceCreateReviewProcedure:  rpc.Exempt(buyerOnlyReason),
	reviewv1alpha1connect.ReviewAppServiceListMyReviewsProcedure: rpc.Exempt(buyerOnlyReason),
}

func SellerDeclarations() map[string]rpc.SellerAccess {
	return rpc.SellerAccessTable(declarations)
}

func serviceDescriptor() protoreflect.ServiceDescriptor {
	return pb.File_hawkr_review_v1alpha1_review_proto.Services().ByName("ReviewAppService")
}
