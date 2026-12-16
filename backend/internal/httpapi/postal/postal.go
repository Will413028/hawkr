package postal

import (
	"maps"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
)

func FromProto(p *commonpb.PostalAddress) postaladdr.Address {
	if p == nil {
		return postaladdr.Address{}
	}
	return postaladdr.Address{
		RegionCode:         p.GetRegionCode(),
		PostalCode:         p.GetPostalCode(),
		AdministrativeArea: p.GetAdministrativeArea(),
		Locality:           p.GetLocality(),
		Lines:              p.GetAddressLines(),
	}
}

func ToProto(a postaladdr.Address) *commonpb.PostalAddress {
	return &commonpb.PostalAddress{
		RegionCode:         a.RegionCode,
		PostalCode:         a.PostalCode,
		AdministrativeArea: a.AdministrativeArea,
		Locality:           a.Locality,
		AddressLines:       a.Lines,
	}
}

var fieldNames = []string{"region_code", "postal_code", "administrative_area", "locality"}

func Paths(field, path string) rpc.FieldPaths {
	out := rpc.FieldPaths{field: path, field + ".address_lines[]": path + ".address_lines[]"}
	for _, n := range fieldNames {
		out[field+"."+n] = path + "." + n
	}
	return out
}

func Merge(base rpc.FieldPaths, extra ...rpc.FieldPaths) rpc.FieldPaths {
	for _, e := range extra {
		maps.Copy(base, e)
	}
	return base
}
