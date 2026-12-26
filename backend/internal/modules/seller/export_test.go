//go:build integration

package seller

import (
	"context"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
)

func (m *Module) SetPurgeAfterCandidates(fn func()) { m.purge.SetAfterCandidates(fn) }

func (m *Module) SetPurgeAfterPurgeCandidates(fn func()) { m.purge.SetAfterPurgeCandidates(fn) }

func (m *Module) SetRequestHooks(afterPreRead, afterLock func()) {
	m.measure.SetRequestHooks(afterPreRead, afterLock)
}

func (m *Module) SetPurgeBeforePurgeBatch(fn func()) { m.purge.SetBeforePurgeBatch(fn) }

func (m *Module) SetPurgeAfterHashCandidates(fn func()) { m.purge.SetAfterHashCandidates(fn) }

func (m *Module) RecomputeSuspension(ctx context.Context, accountID int64, at time.Time) error {
	return m.suspension.Recompute(ctx, accountID, at)
}

func NewForTest(p Ports) *Module { return newModule(p) }

type (
	Ports = ports
	Media = model.Media
)
