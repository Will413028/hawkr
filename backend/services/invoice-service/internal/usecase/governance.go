package usecase

import (
	"context"
	"time"

	"github.com/Will413028/hawkr/go-pkg/timeutil"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"go.uber.org/zap"
)

const govBatch = 500

const reapplyCooldown = 7 * 24 * time.Hour

type CrossPeriodWindow string

const (
	WindowOpen CrossPeriodWindow = "open"

	WindowClosing CrossPeriodWindow = "closing"

	WindowClosed CrossPeriodWindow = "closed"
)

func crossPeriodWindow(now time.Time) CrossPeriodWindow {
	lt := now.In(timeutil.LocationTaipei)
	if int(lt.Month())%2 == 0 {
		return WindowClosed
	}
	switch d := lt.Day(); {
	case d <= 2:
		return WindowOpen
	case d <= 5:
		return WindowClosing
	default:
		return WindowClosed
	}
}

type GovernanceStore interface {
	ExpirePending(ctx context.Context, now, cooldownUntil time.Time, limit int32) ([]domain.SellerTaxProfile, error)

	CountApprovalRecheckDue(ctx context.Context, now time.Time) (int64, error)
}

type InboxPayloadPurger interface {
	PurgeProcessedPayloads(ctx context.Context, now, cutoff time.Time, limit int32) (int64, error)
}

type OutboxCleaner interface {
	DeleteDoneBefore(ctx context.Context, cutoff time.Time, limit int32) (int64, error)
}

type CrossPeriodCounter interface {
	CountCrossPeriodPending(ctx context.Context, now time.Time) (int64, error)
}

type GovernanceObserver interface {
	ObserveCrossPeriodPending(window CrossPeriodWindow, count int64)

	ObserveApprovalRecheckDue(count int64)
}

type Governance struct {
	profiles   GovernanceStore
	counter    CrossPeriodCounter
	obs        GovernanceObserver
	inbox      InboxPayloadPurger
	outboxRows OutboxCleaner
	log        *zap.Logger
	now        func() time.Time
}

func (u *Governance) WithRetention(inbox InboxPayloadPurger, outboxRows OutboxCleaner) *Governance {
	u.inbox = inbox
	u.outboxRows = outboxRows
	return u
}

const (
	inboxPayloadRetention       = 90 * 24 * time.Hour
	outboxDoneRetention         = 30 * 24 * time.Hour
	retentionBatch        int32 = 500
)

func NewGovernance(
	profiles GovernanceStore,
	counter CrossPeriodCounter,
	obs GovernanceObserver,
	log *zap.Logger,
	now func() time.Time,
) *Governance {
	return &Governance{
		profiles: profiles, counter: counter, obs: obs,
		log: orNop(log), now: now,
	}
}

func (u *Governance) RunOnce(ctx context.Context) error {
	now := u.now()

	expired, err := u.profiles.ExpirePending(ctx, now, now.Add(reapplyCooldown), govBatch)
	if err != nil {
		u.log.Error("invoice.gov.expire_pending_failed", zap.Error(err))
	}

	count, cErr := u.counter.CountCrossPeriodPending(ctx, now)
	if cErr != nil {
		u.log.Error("invoice.gov.cross_period_count_failed", zap.Error(cErr))
	} else {
		active := crossPeriodWindow(now)
		for _, w := range []CrossPeriodWindow{WindowOpen, WindowClosing, WindowClosed} {
			if w == active {
				u.obs.ObserveCrossPeriodPending(w, count)
			} else {
				u.obs.ObserveCrossPeriodPending(w, 0)
			}
		}
	}

	if due, dErr := u.profiles.CountApprovalRecheckDue(ctx, now); dErr != nil {
		u.log.Error("invoice.gov.approval_recheck_count_failed", zap.Error(dErr))
	} else {
		u.obs.ObserveApprovalRecheckDue(due)
	}

	if u.inbox != nil {
		n, pErr := u.inbox.PurgeProcessedPayloads(ctx, now, now.Add(-inboxPayloadRetention), retentionBatch)
		switch {
		case pErr != nil:
			u.log.Error("invoice.gov.inbox_payload_purge_failed", zap.Error(pErr))
		case n > 0:
			u.log.Info("invoice.gov.inbox_payloads_purged", zap.Int64("count", n))
		}
	}
	if u.outboxRows != nil {
		n, cErr := u.outboxRows.DeleteDoneBefore(ctx, now.Add(-outboxDoneRetention), retentionBatch)
		switch {
		case cErr != nil:
			u.log.Error("invoice.gov.outbox_cleanup_failed", zap.Error(cErr))
		case n > 0:
			u.log.Info("invoice.gov.outbox_done_deleted", zap.Int64("count", n))
		}
	}

	u.log.Info("invoice.gov.scanned",
		zap.Int("expired_profiles", len(expired)),
		zap.String("cross_period_window", string(crossPeriodWindow(now))),
		zap.Int64("cross_period_pending", count))
	if err != nil {
		return err
	}
	return cErr
}
