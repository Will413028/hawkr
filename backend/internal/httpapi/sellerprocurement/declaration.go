package sellerprocurement

import (
	"google.golang.org/protobuf/reflect/protoreflect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1/procurementv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
)

var declarations = map[string]rpc.SellerAccess{
	procurementv1connect.SellerProcurementAppServiceListSellerPublicationsProcedure: rpc.InModule(procurement.RequiredSellerCapability),
	procurementv1connect.SellerProcurementAppServiceGetSellerPublicationProcedure:   rpc.InModule(procurement.RequiredSellerCapability),
	procurementv1connect.SellerProcurementAppServiceSubmitSellerResponseProcedure:   rpc.InModule(procurement.RequiredSellerCapability),
	procurementv1connect.SellerProcurementAppServiceWithdrawSellerResponseProcedure: rpc.InModule(procurement.RequiredSellerCapability),
	procurementv1connect.SellerProcurementAppServiceDeclineRfqPublicationProcedure:  rpc.InModule(procurement.RequiredSellerCapability),
}

func SellerDeclarations() map[string]rpc.SellerAccess {
	return rpc.SellerAccessTable(declarations)
}

func serviceDescriptor() protoreflect.ServiceDescriptor {
	return pb.File_hawkr_procurement_v1_procurement_proto.Services().ByName("SellerProcurementAppService")
}
