package delegation

import (
	"context"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const AuditPurgeInterval = 24 * time.Hour

type AuditPurgeArgs struct{}

func (AuditPurgeArgs) Kind() string { return "delegation.purge_audit_logs" }

func (AuditPurgeArgs) InsertOpts() river.InsertOpts { return jobs.SweepOpts(AuditPurgeInterval) }

type auditPurgeWorker struct {
	river.WorkerDefaults[AuditPurgeArgs]
	m *Module
}

func (w *auditPurgeWorker) Work(ctx context.Context, _ *river.Job[AuditPurgeArgs]) error {
	_, err := w.m.PurgeExpiredAuditLogs(ctx)
	return err
}

func (w *auditPurgeWorker) Timeout(*river.Job[AuditPurgeArgs]) time.Duration { return 5 * time.Minute }
