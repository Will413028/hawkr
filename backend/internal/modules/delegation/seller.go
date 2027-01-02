package delegation

import (
	"context"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type EndReason = model.EndReason
type SessionEnded = model.SessionEnded
type SellerSession = model.SellerSession
type SellerSessionPage = model.SellerSessionPage
type SellerAction = model.SellerAction
type SellerActionPage = model.SellerActionPage

const (
	EndedByOperator          = model.EndedByOperator
	OperatorSignedOut        = model.OperatorSignedOut
	StoreUnavailable         = model.StoreUnavailable
	EndRevoked               = model.EndRevoked
	OperatorDeauthorized     = model.OperatorDeauthorized
	StoreAuthorizationRevoke = model.StoreAuthorizationRevoke
	EndExpired               = model.EndExpired
	EndIdleExpired           = model.EndIdleExpired
)

func (m *Module) StoreDelegationSessions(ctx context.Context, storeID ids.StoreID, p DelegationPaging[ids.DelegationSessionID]) (SellerSessionPage, error) {
	return m.session.StoreSessions(ctx, storeID, p)
}

func (m *Module) StoreDelegationActions(ctx context.Context, storeID ids.StoreID, sessionID ids.DelegationSessionID, p DelegationPaging[ids.AdminAuditLogID]) (SellerActionPage, error) {
	if _, err := m.session.StoreSession(ctx, storeID, sessionID); err != nil {
		return SellerActionPage{}, err
	}
	return m.audit.StoreSessionActions(ctx, storeID, sessionID, p)
}

func (m *Module) StoreDelegationSession(ctx context.Context, storeID ids.StoreID, sessionID ids.DelegationSessionID) (SellerSession, error) {
	return m.session.StoreSession(ctx, storeID, sessionID)
}

func (m *Module) SweepExpiredDelegations(ctx context.Context) (int, error) {
	return m.session.SweepExpired(ctx)
}

func (m *Module) PurgeExpiredAuditLogs(ctx context.Context) (int64, error) {
	return m.audit.PurgeExpired(ctx)
}

func (m *Module) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &expiryWorker{m: m})
	river.AddWorker(workers, &auditPurgeWorker{m: m})
	river.AddWorker(workers, &publishScheduledWorker{m: m})
}

func (m *Module) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(ExpirySweepInterval),
			func() (river.JobArgs, *river.InsertOpts) { return ExpirySweepArgs{}, nil },
			&river.PeriodicJobOpts{ID: "delegation.expire_sessions", RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(AuditPurgeInterval),
			func() (river.JobArgs, *river.InsertOpts) { return AuditPurgeArgs{}, nil },
			&river.PeriodicJobOpts{ID: "delegation.purge_audit_logs", RunOnStart: true},
		),
	}
}
