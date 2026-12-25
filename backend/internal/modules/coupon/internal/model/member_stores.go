package model

import (
	"errors"
	"fmt"
	"slices"
)

type MemberStores struct {
	provided bool
	buyerID  int64
	members  []int64
}

func NewMemberStores(buyerID int64, members []int64) MemberStores {
	return MemberStores{provided: true, buyerID: buyerID, members: slices.Clone(members)}
}

func (m MemberStores) Spent(buyerID, storeID int64) (bool, error) {
	if !m.provided {
		return false, errors.New("coupon：呼叫端沒有提供買家消費過的店家")
	}
	if m.buyerID != buyerID {
		return false, fmt.Errorf("coupon：消費過的店家是買家 %d 的，不是買家 %d 的", m.buyerID, buyerID)
	}
	return slices.Contains(m.members, storeID), nil
}
