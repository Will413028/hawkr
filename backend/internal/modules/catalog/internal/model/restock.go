package model

import (
	"time"
	"uuid"
)

const MaxRestockBatch = 100

type RestockCursor struct {
	Time time.Time
	ID   uuid.UUID
}

func (c RestockCursor) Valid() bool { return c.ID != (uuid.UUID{}) && !c.Time.IsZero() }

type RestockListInput struct {
	BuyerID  uuid.UUID
	PageSize int32
	After    *RestockCursor
}

type Restock struct {
	BuyerID   uuid.UUID
	ProductID uuid.UUID
	SKUID     uuid.UUID
	CreatedAt time.Time
}

type RestockPage struct {
	Items []Restock
	Next  *RestockCursor
}

type RestockTargeted struct {
	OccurredAt  time.Time
	EventID     uuid.UUID
	BuyerID     uuid.UUID
	ProductID   uuid.UUID
	SKUID       uuid.UUID
	ProductName string
	ImageKey    string
}
