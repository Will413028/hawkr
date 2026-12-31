package delegation

import (
	"google.golang.org/protobuf/reflect/protoreflect"

	dpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/delegation/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/delegation/v1alpha1/delegationv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

var declarations = map[string]rpc.SellerAccess{
	delegationv1alpha1connect.DelegationAppServiceListMyDelegationSessionsProcedure: rpc.AtResolver(seller.CapAccountSelfRead),
	delegationv1alpha1connect.DelegationAppServiceListMyDelegationActionsProcedure:  rpc.AtResolver(seller.CapAccountSelfRead),
}

func CheckDeclarations() error {
	return rpc.CheckSellerDeclarations("httpapi/delegation", declarations, serviceDescriptor())
}

func SellerDeclarations() map[string]rpc.SellerAccess {
	return rpc.SellerAccessTable(declarations)
}

func serviceDescriptor() protoreflect.ServiceDescriptor {
	return dpb.File_hawkr_delegation_v1alpha1_delegation_app_proto.Services().ByName("DelegationAppService")
}
