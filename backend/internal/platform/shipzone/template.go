package shipzone

import "github.com/Will413028/hawkr/backend/internal/platform/postaladdr"

type Template struct {
	Key     string
	Members []Member
}

const TemplateTaiwanOffshoreIslands = "TW_OFFSHORE_ISLANDS"

var templates = []Template{
	{
		Key: TemplateTaiwanOffshoreIslands,
		Members: []Member{
			{RegionCode: postaladdr.SellerRegion, AdministrativeArea: "10016"},
			{RegionCode: postaladdr.SellerRegion, AdministrativeArea: "09020"},
			{RegionCode: postaladdr.SellerRegion, AdministrativeArea: "09007"},
			{RegionCode: postaladdr.SellerRegion, AdministrativeArea: "10014", Locality: "10014110"},
			{RegionCode: postaladdr.SellerRegion, AdministrativeArea: "10014", Locality: "10014160"},
			{RegionCode: postaladdr.SellerRegion, AdministrativeArea: "10013", Locality: "10013220"},
		},
	},
}

func Templates() []Template {
	out := make([]Template, len(templates))
	for i, t := range templates {
		out[i] = Template{Key: t.Key, Members: append([]Member(nil), t.Members...)}
	}
	return out
}
