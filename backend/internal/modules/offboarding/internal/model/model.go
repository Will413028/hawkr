package model

import "uuid"

import "time"

type Requester string

const (
	AccountOwner Requester = "ACCOUNT_OWNER"
	Admin        Requester = "ADMIN"
)

type State string

const (
	PendingOrders State = "PENDING_ORDERS"
	Completed     State = "COMPLETED"
)

type RequestInput struct {
	AccountID       uuid.UUID
	Requester       Requester
	OperatorAdminID *uuid.UUID
	Reason          string
}

type StoreDeletionPending struct {
	EventID    uuid.UUID
	OccurredAt time.Time
	AccountID  uuid.UUID
	StoreID    int64
}
