package rpc

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"
)

func CheckDeclarations[D any](scope string, table map[string]D, services []protoreflect.ServiceDescriptor, invalid func(D) string) error {
	var problems []string
	procedures := map[string]bool{}
	for _, svc := range services {
		methods := svc.Methods()
		for i := range methods.Len() {
			procedure := "/" + string(svc.FullName()) + "/" + string(methods.Get(i).Name())
			procedures[procedure] = true
			if _, ok := table[procedure]; !ok {
				problems = append(problems, procedure+" 沒有授權宣告")
			}
		}
	}
	for procedure, d := range table {
		if !procedures[procedure] {
			problems = append(problems, procedure+" 有宣告，但 service 沒有這個方法")
		} else if why := invalid(d); why != "" {
			problems = append(problems, procedure+" "+why)
		}
	}
	if len(problems) == 0 {
		return nil
	}
	slices.Sort(problems)
	return fmt.Errorf("%s：%s", scope, strings.Join(problems, "；"))
}

var DeferredServices = map[string]string{
	"hawkr.admin.catalog.v1alpha1.CatalogAdminService": "B4-6",
	"hawkr.catalog.v1alpha1.CatalogPublicService":      "B4-6",
	"hawkr.catalog.v1alpha1.SellerCatalogAppService":   "B4-6",
	"hawkr.catalog.v1alpha1.CatalogDelegatedService":   "B4-6",
}

func WithoutUnmountedDeferred[D any](table map[string]D, mounted []protoreflect.ServiceDescriptor) map[string]D {
	out := maps.Clone(table)
	for name := range DeferredServices {
		if slices.ContainsFunc(mounted, func(sd protoreflect.ServiceDescriptor) bool { return string(sd.FullName()) == name }) {
			continue
		}
		for procedure := range out {
			if strings.HasPrefix(procedure, "/"+name+"/") {
				delete(out, procedure)
			}
		}
	}
	return out
}
