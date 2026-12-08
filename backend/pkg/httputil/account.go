package httputil

import (
	"strconv"

	"github.com/Will413028/hawkr/go-pkg/identity"
)

func ParseAccountID(headerVal string) (int64, bool) {
	id, err := strconv.ParseInt(headerVal, 10, 64)
	if err != nil || id == 0 {
		return 0, false
	}
	return id, true
}

func ParseAccountType(headerVal string) int32 {
	v, _ := strconv.ParseInt(headerVal, 10, 32)
	return int32(v)
}

func ParseStoreID(headerVal string) (identity.StoreID, bool) {
	id, err := strconv.ParseInt(headerVal, 10, 64)
	if err != nil || id == 0 {
		return 0, false
	}
	return identity.StoreID(id), true
}

func ParseBuyerID(headerVal string) (identity.BuyerID, bool) {
	id, err := strconv.ParseInt(headerVal, 10, 64)
	if err != nil || id == 0 {
		return 0, false
	}
	return identity.BuyerID(id), true
}
