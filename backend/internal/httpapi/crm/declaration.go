package crm

import (
	"google.golang.org/protobuf/reflect/protoreflect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/crm/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/crm/v1alpha1/crmv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/crm"
)

var declarations = map[string]rpc.SellerAccess{
	crmv1alpha1connect.CrmAppServiceListCustomersProcedure:     rpc.InModule(crm.RequiredCapability),
	crmv1alpha1connect.CrmAppServiceGetCustomerProcedure:       rpc.InModule(crm.RequiredCapability),
	crmv1alpha1connect.CrmAppServiceUpdateCustomerProcedure:    rpc.InModule(crm.RequiredCapability),
	crmv1alpha1connect.CrmAppServiceCreateTagProcedure:         rpc.InModule(crm.RequiredCapability),
	crmv1alpha1connect.CrmAppServiceListTagsProcedure:          rpc.InModule(crm.RequiredCapability),
	crmv1alpha1connect.CrmAppServiceUpdateTagProcedure:         rpc.InModule(crm.RequiredCapability),
	crmv1alpha1connect.CrmAppServiceDeleteTagProcedure:         rpc.InModule(crm.RequiredCapability),
	crmv1alpha1connect.CrmAppServiceAddCustomerTagsProcedure:   rpc.InModule(crm.RequiredCapability),
	crmv1alpha1connect.CrmAppServiceRemoveCustomerTagProcedure: rpc.InModule(crm.RequiredCapability),
}

func SellerDeclarations() map[string]rpc.SellerAccess {
	return rpc.SellerAccessTable(declarations)
}

func serviceDescriptor() protoreflect.ServiceDescriptor {
	return pb.File_hawkr_crm_v1alpha1_crm_proto.Services().ByName("CrmAppService")
}
