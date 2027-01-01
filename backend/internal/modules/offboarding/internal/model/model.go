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
	AccountID       int64
	Requester       Requester
	OperatorAdminID *uuid.UUID
	Reason          string
}

type StoreDeletionPending struct {
	EventID    uuid.UUID
	OccurredAt time.Time
	AccountID  int64
	StoreID    int64
}
