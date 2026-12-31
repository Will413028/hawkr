package imageai

import (
	"google.golang.org/protobuf/reflect/protoreflect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/imageai/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/imageai/v1alpha1/imageaiv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
)

const currentStoreReason = "只要求呼叫者有店家，handler 與模組都不檢查賣家能力"

var declarations = map[string]rpc.SellerAccess{
	imageaiv1alpha1connect.ImageAiAppServiceTransformImageProcedure: rpc.Exempt(currentStoreReason),
	imageaiv1alpha1connect.ImageAiAppServiceListAiStylesProcedure:   rpc.Exempt(currentStoreReason),
}

func CheckDeclarations() error {
	return rpc.CheckSellerDeclarations("httpapi/imageai", declarations, serviceDescriptor())
}

func SellerDeclarations() map[string]rpc.SellerAccess {
	return rpc.SellerAccessTable(declarations)
}

func serviceDescriptor() protoreflect.ServiceDescriptor {
	return pb.File_hawkr_imageai_v1alpha1_imageai_proto.Services().ByName("ImageAiAppService")
}
