package usecase

import (
	"time"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

var recheckLadder = []struct {
	after   time.Duration
	backoff time.Duration
}{
	{0, 30 * time.Second},
	{2 * time.Minute, time.Minute},
	{5 * time.Minute, 2 * time.Minute},
	{15 * time.Minute, 5 * time.Minute},
	{45 * time.Minute, 10 * time.Minute},
	{2 * time.Hour, 30 * time.Minute},
}

const recheckGiveUpAfter = 24 * time.Hour

func recheckBackoff(elapsed time.Duration) time.Duration {
	out := recheckLadder[0].backoff
	for _, step := range recheckLadder {
		if elapsed >= step.after {
			out = step.backoff
		}
	}
	return out
}

type RecheckProbe struct {
	Found bool

	NotIssued bool

	InvoiceNumber string

	ProviderCode    *string
	ProviderMessage *string

	WithinProviderRetention bool
}

type RecheckDecision struct {
	Kind          RecheckOutcomeKind
	NextStatus    string
	NextAttemptAt time.Time

	CancelEvidenceKind *string
	CancelConfirmedAt  *time.Time
}

type RecheckOutcomeKind int

const (
	RecheckResolved RecheckOutcomeKind = iota

	RecheckUnresolvedTerminal

	RecheckStillWaiting
)

func decideRecheck(op domain.Operation, probe RecheckProbe, now time.Time) RecheckDecision {
	cancelPending := op.CancelRequestedAt != nil && op.CancelConfirmedAt == nil

	if probe.Found {
		return RecheckDecision{Kind: RecheckResolved, NextStatus: codemeta.InvoiceOperationStatusSucceeded.Value, NextAttemptAt: now}
	}

	if probe.NotIssued {
		if cancelPending {
			ev := codemeta.InvoiceCancelEvidenceKindProviderQuery71.Value
			confirmed := now
			return RecheckDecision{
				Kind:               RecheckResolved,
				NextStatus:         codemeta.InvoiceOperationStatusCancelledByAdmin.Value,
				NextAttemptAt:      now,
				CancelEvidenceKind: &ev,
				CancelConfirmedAt:  &confirmed,
			}
		}
		if probe.WithinProviderRetention {
			return RecheckDecision{Kind: RecheckResolved, NextStatus: codemeta.InvoiceOperationStatusRetryScheduled.Value, NextAttemptAt: now}
		}
	}

	elapsed := time.Duration(0)
	if op.UnknownSince != nil {
		elapsed = now.Sub(*op.UnknownSince)
	}
	next := now.Add(recheckBackoff(elapsed))

	if cancelPending {
		return RecheckDecision{Kind: RecheckUnresolvedTerminal, NextStatus: codemeta.InvoiceOperationStatusCancelBlockedUnknown.Value, NextAttemptAt: next}
	}
	if elapsed > recheckGiveUpAfter {
		return RecheckDecision{Kind: RecheckUnresolvedTerminal, NextStatus: codemeta.InvoiceOperationStatusFailedUnknown.Value, NextAttemptAt: next}
	}
	return RecheckDecision{Kind: RecheckStillWaiting, NextStatus: codemeta.InvoiceOperationStatusWaitingConfirmation.Value, NextAttemptAt: next}
}
