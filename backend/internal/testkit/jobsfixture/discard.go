//go:build integration

package jobsfixture

import (
	"context"

	"github.com/riverqueue/river"
)

type Discard struct{}

func (Discard) Enqueue(context.Context, river.JobArgs, *river.InsertOpts) error { return nil }
