package coupon

import (
	"google.golang.org/protobuf/reflect/protoreflect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/coupon/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/coupon/v1alpha1/couponv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

const buyerOnlyReason = "只有買家身分能做的動作（店家沒有對應的動作），沒有賣家能力可宣告"

var declarations = map[string]rpc.SellerAccess{
	couponv1alpha1connect.CouponAppServiceCreateCampaignProcedure: rpc.AtResolver(seller.CapMarketing),
	couponv1alpha1connect.CouponAppServiceListCampaignsProcedure:  rpc.AtResolver(seller.CapContentContract),
	couponv1alpha1connect.CouponAppServiceGetCampaignProcedure:    rpc.AtResolver(seller.CapContentContract),
	couponv1alpha1connect.CouponAppServiceEndCampaignProcedure:    rpc.AtResolver(seller.CapContentContract),

	couponv1alpha1connect.CouponAppServiceListMyVouchersProcedure: rpc.Exempt(buyerOnlyReason),
	couponv1alpha1connect.CouponAppServiceClaimCouponProcedure:    rpc.Exempt(buyerOnlyReason),
}

func SellerDeclarations() map[string]rpc.SellerAccess {
	return rpc.SellerAccessTable(declarations)
}

func serviceDescriptor() protoreflect.ServiceDescriptor {
	return pb.File_hawkr_coupon_v1alpha1_coupon_proto.Services().ByName("CouponAppService")
}
