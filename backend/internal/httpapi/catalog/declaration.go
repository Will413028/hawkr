package catalog

import (
	"fmt"
	"slices"

	"google.golang.org/protobuf/reflect/protoreflect"

	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1/catalogv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

type declaration struct {
	capability seller.Capability
	delegated  moddelegation.DelegatedMethod
}

func requires(c seller.Capability, delegated moddelegation.DelegatedMethod) declaration {
	return declaration{capability: c, delegated: delegated}
}

func writeMethod(e any) moddelegation.DelegatedMethod {
	w, ok := moddelegation.ProductWriteFor(e)
	if !ok {
		panic(fmt.Sprintf("httpapi/catalog：%T 不是代行會稽核的商品寫入事件", e))
	}
	return productMethod(w.Capability, w.Action)
}

func productMethod(c moddelegation.Capability, a moddelegation.AuditAction) moddelegation.DelegatedMethod {
	return moddelegation.DelegatedMethod{Capability: c, Action: a, Resource: moddelegation.ResourceProduct}
}

var productRead = productMethod(moddelegation.CapabilityProductsRead, moddelegation.AuditProductRead)

var declarations = map[string]declaration{
	catalogv1alpha1connect.SellerCatalogAppServiceListMyProductsProcedure:       requires(seller.CapProductManage, productRead),
	catalogv1alpha1connect.SellerCatalogAppServiceGetMyProductProcedure:         requires(seller.CapProductManage, productRead),
	catalogv1alpha1connect.SellerCatalogAppServiceCountMyProductsProcedure:      requires(seller.CapProductManage, productRead),
	catalogv1alpha1connect.SellerCatalogAppServiceCreateProductProcedure:        requires(seller.CapProductManage, writeMethod(catalog.ProductCreated{})),
	catalogv1alpha1connect.SellerCatalogAppServiceUpdateProductProcedure:        requires(seller.CapProductManage, writeMethod(catalog.ProductUpdated{})),
	catalogv1alpha1connect.SellerCatalogAppServiceSetProductStatusProcedure:     requires(seller.CapProductManage, writeMethod(catalog.ProductPublished{})),
	catalogv1alpha1connect.SellerCatalogAppServiceDeleteProductProcedure:        requires(seller.CapProductManage, writeMethod(catalog.ProductDeleted{})),
	catalogv1alpha1connect.SellerCatalogAppServiceAdjustStockProcedure:          requires(seller.CapProductManage, writeMethod(catalog.ProductStockAdjusted{})),
	catalogv1alpha1connect.SellerCatalogAppServiceSetStockProcedure:             requires(seller.CapProductManage, writeMethod(catalog.ProductStockSet{})),
	catalogv1alpha1connect.SellerCatalogAppServiceBatchArchiveProductsProcedure: requires(seller.CapProductManage, writeMethod(catalog.ProductsUnpublished{})),
}

var statusMethods = map[catalog.ProductStatus]moddelegation.DelegatedMethod{
	catalog.StatusActive:   writeMethod(catalog.ProductPublished{}),
	catalog.StatusArchived: writeMethod(catalog.ProductUnpublished{}),
	catalog.StatusDraft:    writeMethod(catalog.ProductDrafted{}),
}

var DelegatedDeclaration = delegatedDeclaration(declarations)

func delegatedDeclaration(table map[string]declaration) httpdelegation.Declaration {
	methods := make(map[string]moddelegation.DelegatedMethod, len(table))
	for p, d := range table {
		methods[p] = d.delegated
	}
	return httpdelegation.Declaration{Service: serviceDescriptor(), Methods: methods}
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

func serviceDescriptor() protoreflect.ServiceDescriptor {
	return pb.File_hawkr_catalog_v1alpha1_catalog_proto.Services().ByName("SellerCatalogAppService")
}

func checkDeclarations(table map[string]declaration, svc protoreflect.ServiceDescriptor) error {
	return rpc.CheckDeclarations("httpapi/catalog", table, []protoreflect.ServiceDescriptor{svc}, func(d declaration) string {
		switch {
		case d.capability == "" || !slices.Contains(seller.Capabilities(), d.capability):
			return "的宣告必須是一個存在的賣家能力"
		case !d.delegated.Capability.Valid():
			return "的宣告必須是一個存在的代行能力"
		case d.delegated.Action == "" || d.delegated.Resource == "":
			return "必須宣告代行稽核的動作與資源種類"
		}
		return ""
	})
}
