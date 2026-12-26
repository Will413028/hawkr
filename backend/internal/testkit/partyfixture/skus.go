//go:build integration

package partyfixture

import (
	"context"
	"uuid"
)

type SKUs struct{}

func (SKUs) LockForSubscription(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return true, nil
}
