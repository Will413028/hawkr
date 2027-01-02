package model

import (
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type BlockedBuyerCursor struct {
	Time    time.Time
	BuyerID ids.BuyerID
}

func (c BlockedBuyerCursor) Valid() bool { return !c.BuyerID.IsZero() && !c.Time.IsZero() }

type BlockedBuyerListInput struct {
	BuyerID  ids.BuyerID
	PageSize int32
	After    *BlockedBuyerCursor
}

type BlockedBuyerItem struct {
	BuyerID ids.BuyerID
	Time    time.Time
}

type BlockedBuyerPage struct {
	Items []BlockedBuyerItem
	Next  *BlockedBuyerCursor
}

type BlockedStoreCursor struct {
	Time    time.Time
	StoreID ids.StoreID
}

func (c BlockedStoreCursor) Valid() bool { return !c.StoreID.IsZero() && !c.Time.IsZero() }

type BlockedStoreListInput struct {
	BuyerID  ids.BuyerID
	PageSize int32
	After    *BlockedStoreCursor
}

type BlockedStoreItem struct {
	StoreID ids.StoreID
	Time    time.Time
}

type BlockedStorePage struct {
	Items []BlockedStoreItem
	Next  *BlockedStoreCursor
}
