//go:build integration

package seller

func (m *Module) SetPurgeAfterCandidates(fn func()) { m.purge.SetAfterCandidates(fn) }

func (m *Module) SetPurgeAfterPurgeCandidates(fn func()) { m.purge.SetAfterPurgeCandidates(fn) }

func (m *Module) SetRequestHooks(afterPreRead, afterLock func()) {
	m.measure.SetRequestHooks(afterPreRead, afterLock)
}

func (m *Module) SetPurgeBeforePurgeBatch(fn func()) { m.purge.SetBeforePurgeBatch(fn) }

func (m *Module) SetPurgeAfterHashCandidates(fn func()) { m.purge.SetAfterHashCandidates(fn) }
