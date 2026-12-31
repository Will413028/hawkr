package moderation

import (
	"google.golang.org/protobuf/reflect/protoreflect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1alpha1/moderationv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

const (
	buyerOnlyReason = "只有買家身分能做的動作（店家有對應的店家版方法），沒有賣家能力可宣告"
	ownStoreReason  = "moderation.MyStoreReports 只以 handler 推導的店家 ID 讀這家店送出的檢舉，模組不檢查賣家能力，停權的店家仍可讀自己店的檢舉"
)

var declarations = map[string]rpc.SellerAccess{
	moderationv1alpha1connect.ModerationAppServiceSubmitReportProcedure: rpc.InModule(seller.CapChatRead),

	moderationv1alpha1connect.ModerationAppServiceGetMyReportProcedure:             rpc.Exempt(buyerOnlyReason),
	moderationv1alpha1connect.ModerationAppServiceAddReportSupplementProcedure:     rpc.Exempt(buyerOnlyReason),
	moderationv1alpha1connect.ModerationAppServiceListMyStoreReportsProcedure:      rpc.Exempt(ownStoreReason),
	moderationv1alpha1connect.ModerationAppServiceListMyReportsProcedure:           rpc.Exempt(buyerOnlyReason),
	moderationv1alpha1connect.ModerationAppServiceListMyEnforcementsProcedure:      rpc.Exempt(buyerOnlyReason),
	moderationv1alpha1connect.ModerationAppServiceGetMyEnforcementProcedure:        rpc.Exempt(buyerOnlyReason),
	moderationv1alpha1connect.ModerationAppServiceSubmitEnforcementAppealProcedure: rpc.Exempt(buyerOnlyReason),
}

func SellerDeclarations() map[string]rpc.SellerAccess {
	return rpc.SellerAccessTable(declarations)
}

func serviceDescriptor() protoreflect.ServiceDescriptor {
	return pb.File_hawkr_moderation_v1alpha1_moderation_proto.Services().ByName("ModerationAppService")
}
