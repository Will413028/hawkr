package imageai

import (
	"slices"

	"google.golang.org/protobuf/reflect/protoreflect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/imageai/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/imageai/v1alpha1/imageaiv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

type declaration struct {
	capability   seller.Capability
	exemptReason string
}

func exempt(reason string) declaration { return declaration{exemptReason: reason} }

const currentStoreReason = "只要求呼叫者有店家，handler 與模組都不檢查賣家能力"

var declarations = map[string]declaration{
	imageaiv1alpha1connect.ImageAiAppServiceTransformImageProcedure: exempt(currentStoreReason),
	imageaiv1alpha1connect.ImageAiAppServiceListAiStylesProcedure:   exempt(currentStoreReason),
}

func Capabilities() map[string]seller.Capability {
	out := map[string]seller.Capability{}
	for p, d := range declarations {
		if d.capability != "" {
			out[p] = d.capability
		}
	}
	return out
}

func CheckDeclarations() error {
	return checkDeclarations(declarations, serviceDescriptor())
}

func serviceDescriptor() protoreflect.ServiceDescriptor {
	return pb.File_hawkr_imageai_v1alpha1_imageai_proto.Services().ByName("ImageAiAppService")
}

func checkDeclarations(table map[string]declaration, svc protoreflect.ServiceDescriptor) error {
	return rpc.CheckDeclarations("httpapi/imageai", table, []protoreflect.ServiceDescriptor{svc}, func(d declaration) string {
		switch {
		case (d.capability == "") == (d.exemptReason == ""):
			return "的宣告必須是一個能力或一個有理由的豁免"
		case d.capability != "" && !slices.Contains(seller.Capabilities(), d.capability):
			return "宣告了不存在的能力 " + string(d.capability)
		}
		return ""
	})
}
