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
	StoreID  ids.StoreID
	PageSize int32
	After    *BlockedBuyerCursor
}

type BlockedBuyer struct {
	BuyerID   ids.BuyerID
	BlockedAt time.Time
}

type BlockedBuyerPage struct {
	Items []BlockedBuyer
	Next  *BlockedBuyerCursor
}
