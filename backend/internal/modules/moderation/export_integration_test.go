//go:build integration

package moderation

func (m *Module) SetRequestHooks(afterPreRead, afterLock func()) {
	m.measure.SetRequestHooks(afterPreRead, afterLock)
}
