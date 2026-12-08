package model

import "time"

type BlockedBuyerCursor struct {
	Time    time.Time
	BuyerID int64
}

func (c BlockedBuyerCursor) Valid() bool { return c.BuyerID > 0 && !c.Time.IsZero() }

type BlockedBuyerListInput struct {
	BuyerID  int64
	PageSize int32
	After    *BlockedBuyerCursor
}

type BlockedBuyerItem struct {
	BuyerID int64
	Time    time.Time
}

type BlockedBuyerPage struct {
	Items []BlockedBuyerItem
	Next  *BlockedBuyerCursor
}

type BlockedStoreCursor struct {
	Time    time.Time
	StoreID int64
}

func (c BlockedStoreCursor) Valid() bool { return c.StoreID > 0 && !c.Time.IsZero() }

type BlockedStoreListInput struct {
	BuyerID  int64
	PageSize int32
	After    *BlockedStoreCursor
}

type BlockedStoreItem struct {
	StoreID int64
	Time    time.Time
}

type BlockedStorePage struct {
	Items []BlockedStoreItem
	Next  *BlockedStoreCursor
}
