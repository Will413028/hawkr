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
	BuyerID  uuid.UUID
	PageSize int32
	After    *BlockedBuyerCursor
}

type BlockedBuyerItem struct {
	BuyerID uuid.UUID
	Time    time.Time
}

type BlockedBuyerPage struct {
	Items []BlockedBuyerItem
	Next  *BlockedBuyerCursor
}

type BlockedStoreCursor struct {
	Time    time.Time
	StoreID uuid.UUID
}

func (c BlockedStoreCursor) Valid() bool { return c.StoreID != uuid.Nil() && !c.Time.IsZero() }

type BlockedStoreListInput struct {
	BuyerID  uuid.UUID
	PageSize int32
	After    *BlockedStoreCursor
}

type BlockedStoreItem struct {
	StoreID uuid.UUID
	Time    time.Time
}

type BlockedStorePage struct {
	Items []BlockedStoreItem
	Next  *BlockedStoreCursor
}
