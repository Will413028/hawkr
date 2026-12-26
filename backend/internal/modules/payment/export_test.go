package payment

import "context"

func (m *Module) CheckEarnings(ctx context.Context) (int, error) { return m.charges.CheckEarnings(ctx) }

func NewForTest(p ports) *Module { return newModule(p) }
