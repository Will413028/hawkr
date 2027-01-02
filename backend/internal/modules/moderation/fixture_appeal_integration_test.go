//go:build integration

package moderation

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func decideMeasureAppeal(ctx context.Context, module *Module, measureID ids.MeasureID, in DecideAppealInput) (Measure, error) {
	current, err := module.Measure(ctx, measureID)
	if err != nil {
		return Measure{}, err
	}
	in.RequestID = ids.New[ids.MeasureRequestID](uuid.NewV7)
	if appeal := current.Appeal(); appeal != nil {
		in.RequestID = appeal.ID
	}
	result, err := module.DecideAppeal(ctx, in)
	return result.Measure, err
}
