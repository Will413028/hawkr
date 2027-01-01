package model

import (
	"time"
	"uuid"
)

type BlockedBuyerCursor struct {
	Time    time.Time
	BuyerID uuid.UUID
}

func (c BlockedBuyerCursor) Valid() bool { return c.BuyerID != uuid.Nil() && !c.Time.IsZero() }

type BlockedBuyerListInput struct {
	StoreID  uuid.UUID
	PageSize int32
	After    *BlockedBuyerCursor
}

type BlockedBuyer struct {
	BuyerID   uuid.UUID
	BlockedAt time.Time
}

type BlockedBuyerPage struct {
	Items []BlockedBuyer
	Next  *BlockedBuyerCursor
}
