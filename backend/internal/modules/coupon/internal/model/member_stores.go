package model

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type MemberStores struct {
	provided bool
	buyerID  ids.BuyerID
	members  []ids.StoreID
}

func NewMemberStores(buyerID ids.BuyerID, members []ids.StoreID) MemberStores {
	return MemberStores{provided: true, buyerID: buyerID, members: slices.Clone(members)}
}

func (m MemberStores) Spent(buyerID ids.BuyerID, storeID ids.StoreID) (bool, error) {
	if !m.provided {
		return false, errors.New("coupon：呼叫端沒有提供買家消費過的店家")
	}
	if m.buyerID != buyerID {
		return false, fmt.Errorf("coupon：消費過的店家是買家 %s 的，不是買家 %s 的", m.buyerID, buyerID)
	}
	return slices.Contains(m.members, storeID), nil
}
