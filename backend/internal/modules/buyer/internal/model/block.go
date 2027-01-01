package model

import (
	"time"
	"uuid"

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
	StoreID uuid.UUID
}

func (c BlockedStoreCursor) Valid() bool { return c.StoreID != uuid.Nil() && !c.Time.IsZero() }

type BlockedStoreListInput struct {
	BuyerID  ids.BuyerID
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
