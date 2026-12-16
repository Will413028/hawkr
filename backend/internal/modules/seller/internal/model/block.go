package model

import "time"

type BlockedBuyerCursor struct {
	Time    time.Time
	BuyerID int64
}

func (c BlockedBuyerCursor) Valid() bool { return c.BuyerID > 0 && !c.Time.IsZero() }

type BlockedBuyerListInput struct {
	StoreID  int64
	PageSize int32
	After    *BlockedBuyerCursor
}

type BlockedBuyer struct {
	BuyerID   int64
	BlockedAt time.Time
}

type BlockedBuyerPage struct {
	Items []BlockedBuyer
	Next  *BlockedBuyerCursor
}
