package rpc

import (
	"slices"

	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

type CheckSite uint8

const (
	CheckedByResolver CheckSite = iota + 1
	CheckedByModule
	CheckedByInterceptor
)

type SellerAccess struct {
	Capability seller.Capability
	Site       CheckSite
	Exemption  string
}

func AtResolver(c seller.Capability) SellerAccess {
	return SellerAccess{Capability: c, Site: CheckedByResolver}
}

func InModule(c seller.Capability) SellerAccess {
	return SellerAccess{Capability: c, Site: CheckedByModule}
}

func AtInterceptor(c seller.Capability) SellerAccess {
	return SellerAccess{Capability: c, Site: CheckedByInterceptor}
}

func Exempt(reason string) SellerAccess { return SellerAccess{Exemption: reason} }

func (a SellerAccess) Access() SellerAccess { return a }

func (a SellerAccess) Declared() bool { return a.Capability != "" || a.Exemption != "" }

func (a SellerAccess) Invalid() string {
	switch {
	case (a.Capability == "") == (a.Exemption == ""):
		return "的宣告必須是一個能力或一個有理由的豁免"
	case a.Capability == "" && a.Site != 0:
		return "的豁免不能宣告檢查位置"
	case a.Capability == "":
		return ""
	case a.Site < CheckedByResolver || a.Site > CheckedByInterceptor:
		return "的能力沒有宣告在哪裡檢查"
	case a.Capability == seller.CapPublicListing:
		return "宣告了 " + string(a.Capability) + "：它是店家的狀態不是動作，沒有任何方法可以需要它"
	case !slices.Contains(seller.Capabilities(), a.Capability):
		return "宣告了不存在的能力 " + string(a.Capability)
	}
	return ""
}

type SellerDeclaration interface {
	Access() SellerAccess
	Invalid() string
}

func CheckSellerDeclarations[D SellerDeclaration](scope string, table map[string]D, service protoreflect.ServiceDescriptor) error {
	return CheckDeclarations(scope, table, []protoreflect.ServiceDescriptor{service}, D.Invalid)
}

func SellerAccessTable[D SellerDeclaration](tables ...map[string]D) map[string]SellerAccess {
	out := map[string]SellerAccess{}
	for _, table := range tables {
		for procedure, d := range table {
			out[procedure] = d.Access()
		}
	}
	return out
}
