package accounttype

import "github.com/Will413028/hawkr/backend/internal/modules/identity"

const (
	Buyer  = 1
	Seller = 2
	Admin  = 4
)

func OfLiveAccount(roles []identity.Role) int {
	bits := Buyer
	for _, r := range roles {
		if r == identity.RoleSeller {
			bits |= Seller
		}
	}
	return bits
}

func OfLoginRole(p identity.Principal, hint string) int {
	if p.Kind != identity.PrincipalAccount {
		return 0
	}
	if hint == "SELLER" && p.HasRole(identity.RoleSeller) {
		return Seller
	}
	return Buyer
}
