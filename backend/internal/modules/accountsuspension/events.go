package accountsuspension

import (
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

type Suspended struct {
	AccountID    int64
	SuspensionID uuid.UUID
	Category     policy.Category
	SuspendedAt  time.Time
}

type Unsuspended struct {
	AccountID    int64
	SuspensionID uuid.UUID
	Category     policy.Category
	ReleasedAt   time.Time
}
