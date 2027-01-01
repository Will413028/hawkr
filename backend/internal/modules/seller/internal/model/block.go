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
	StoreID  uuid.UUID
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
