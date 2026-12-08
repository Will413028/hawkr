package delegation

import "github.com/Will413028/hawkr/go-pkg/errors/bizcode"

const (
	storeStatusActive              = "active"
	storeStatusSuspended           = "suspended"
	storeStatusSuspendedGovernance = "suspended_governance"
	storeStatusClosed              = "closed"
)

func StoreOperable(lifecycleStatus string, deleted bool) (ok bool, deniedCode int32) {
	if deleted {
		return false, bizcode.DelegationStoreNotDelegable
	}
	switch lifecycleStatus {
	case storeStatusActive:
		return true, 0
	case storeStatusSuspended, storeStatusSuspendedGovernance, storeStatusClosed:
		return false, bizcode.DelegationStoreNotOperable
	default:
		return false, bizcode.DelegationStoreNotOperable
	}
}
