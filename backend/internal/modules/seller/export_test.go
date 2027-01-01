//go:build integration

package seller

import "uuid"

func (m *Module) SetPurgeAfterCandidates(fn func()) { m.purge.SetAfterCandidates(fn) }

func (m *Module) SetPurgeAfterPurgeCandidates(fn func()) { m.purge.SetAfterPurgeCandidates(fn) }

func (m *Module) SetPurgeBeforePurgeBatch(fn func()) { m.purge.SetBeforePurgeBatch(fn) }

func (m *Module) SetPurgeAfterHashCandidates(fn func()) { m.purge.SetAfterHashCandidates(fn) }

func NewForTest(p Ports) *Module {
	if p.NewID == nil {
		p.NewID = uuid.NewV7
	}
	return newModule(p)
}

type Ports = ports
