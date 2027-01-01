package imageai

import (
	"google.golang.org/protobuf/reflect/protoreflect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/imageai/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/imageai/v1/imageaiv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

const stylesReason = "只讀風格與本店用量，不產生內容也不耗額度，停權或關店中的店家仍可讀"

var declarations = map[string]rpc.SellerAccess{
	imageaiv1connect.ImageAiAppServiceTransformImageProcedure: rpc.AtResolver(seller.CapProductManage),
	imageaiv1connect.ImageAiAppServiceListAiStylesProcedure:   rpc.Exempt(stylesReason),
}

func CheckDeclarations() error {
	return rpc.CheckSellerDeclarations("httpapi/imageai", declarations, serviceDescriptor())
}

func SellerDeclarations() map[string]rpc.SellerAccess {
	return rpc.SellerAccessTable(declarations)
}

func serviceDescriptor() protoreflect.ServiceDescriptor {
	return pb.File_hawkr_imageai_v1_imageai_proto.Services().ByName("ImageAiAppService")
}
