//go:build integration

package moderation

import (
	"context"
	"uuid"
)

func decideMeasureAppeal(ctx context.Context, module *Module, measureID uuid.UUID, in DecideAppealInput) (Measure, error) {
	current, err := module.Measure(ctx, measureID)
	if err != nil {
		return Measure{}, err
	}
	in.RequestID = uuid.NewV7()
	if appeal := current.Appeal(); appeal != nil {
		in.RequestID = appeal.ID
	}
	result, err := module.DecideAppeal(ctx, in)
	return result.Measure, err
}
