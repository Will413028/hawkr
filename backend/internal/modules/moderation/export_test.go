package moderation

import "context"

func (m *Module) CreateContentMatchMeasureInTx(ctx context.Context, in CreateContentMatchMeasureInput) (CreateMeasureResult, error) {
	return m.measure.CreateContentMatchInTx(ctx, in)
}
