package domain

import "time"

const (
	ManualUnlockAwaitingSecondApproval = "AWAITING_SECOND_APPROVAL"

	ManualUnlockApproved = "APPROVED"

	ManualUnlockRejected = "REJECTED"

	ManualUnlockExpired = "EXPIRED"
)

const ManualUnlockExpiry = 24 * time.Hour

func ProjectManualUnlockStatus(status string, expiresAt, now time.Time) string {
	if status == ManualUnlockAwaitingSecondApproval && !now.Before(expiresAt) {
		return ManualUnlockExpired
	}
	return status
}
