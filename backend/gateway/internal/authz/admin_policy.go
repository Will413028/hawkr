package authz

import "github.com/Will413028/hawkr/go-pkg/errors/bizcode"

const (
	DelegationSessionActive  = "active"
	DelegationSessionExpired = "expired"
	DelegationSessionRevoked = "revoked"
)

type AdminDelegationContext struct {
	SessionStatus string

	Capabilities []AdminCapability

	TargetStoreID int64

	RequestedStoreID int64

	RequiredCapability AdminCapability
}

func AdminSessionDenial(status string) int32 {
	switch status {
	case DelegationSessionActive:
		return 0
	case DelegationSessionExpired:
		return bizcode.DelegationSessionExpired
	default:
		return bizcode.DelegationSessionRevoked
	}
}

func GrantedAdminCapabilities(ctx AdminDelegationContext) (granted []AdminCapability, deniedCode int32) {
	if code := AdminSessionDenial(ctx.SessionStatus); code != 0 {
		return nil, code
	}

	if ctx.TargetStoreID <= 0 || ctx.RequestedStoreID <= 0 || ctx.TargetStoreID != ctx.RequestedStoreID {
		return nil, bizcode.DelegationTargetMismatch
	}

	known := make([]AdminCapability, 0, len(ctx.Capabilities))
	holds := false
	for _, c := range ctx.Capabilities {
		if !IsKnownAdmin(c) {
			continue
		}
		known = append(known, c)
		if c == ctx.RequiredCapability {
			holds = true
		}
	}
	if !IsKnownAdmin(ctx.RequiredCapability) || !holds {
		return nil, bizcode.DelegationCapabilityDenied
	}

	return known, 0
}
