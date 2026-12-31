package delegation

import (
	"slices"

	"google.golang.org/protobuf/reflect/protoreflect"

	dpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/delegation/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/delegation/v1alpha1/delegationv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

type declaration struct {
	capability   seller.Capability
	exemptReason string
}

func requires(c seller.Capability) declaration { return declaration{capability: c} }

var declarations = map[string]declaration{
	delegationv1alpha1connect.DelegationAppServiceListMyDelegationSessionsProcedure: requires(seller.CapAccountSelfRead),
	delegationv1alpha1connect.DelegationAppServiceListMyDelegationActionsProcedure:  requires(seller.CapAccountSelfRead),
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
	return dpb.File_hawkr_delegation_v1alpha1_delegation_app_proto.Services().ByName("DelegationAppService")
}

func checkDeclarations(table map[string]declaration, svc protoreflect.ServiceDescriptor) error {
	return rpc.CheckDeclarations("httpapi/delegation", table, []protoreflect.ServiceDescriptor{svc}, func(d declaration) string {
		switch {
		case (d.capability == "") == (d.exemptReason == ""):
			return "的宣告必須是一個能力或一個有理由的豁免"
		case d.capability != "" && !slices.Contains(seller.Capabilities(), d.capability):
			return "宣告了不存在的能力 " + string(d.capability)
		}
		return ""
	})
}
