package model

import (
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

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
	AccountID       ids.AccountID
	Requester       Requester
	OperatorAdminID *ids.AdminID
	Reason          string
}

type StoreDeletionPending struct {
	EventID    uuid.UUID
	OccurredAt time.Time
	AccountID  ids.AccountID
	StoreID    ids.StoreID
}
