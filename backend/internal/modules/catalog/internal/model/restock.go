package model

import (
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const MaxRestockBatch = 100

type RestockCursor struct {
	Time time.Time
	ID   ids.SkuID
}

func (c RestockCursor) Valid() bool { return !c.ID.IsZero() && !c.Time.IsZero() }

type RestockListInput struct {
	BuyerID  ids.BuyerID
	PageSize int32
	After    *RestockCursor
}

type Restock struct {
	BuyerID   ids.BuyerID
	ProductID ids.ProductID
	SKUID     ids.SkuID
	CreatedAt time.Time
}

type RestockPage struct {
	Items []Restock
	Next  *RestockCursor
}

type RestockTargeted struct {
	OccurredAt  time.Time
	EventID     uuid.UUID
	BuyerID     ids.BuyerID
	ProductID   ids.ProductID
	SKUID       ids.SkuID
	ProductName string
	ImageKey    string
}
