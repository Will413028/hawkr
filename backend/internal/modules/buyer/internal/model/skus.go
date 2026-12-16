package model

import (
	"context"
	"uuid"
)

type SKUs interface {
	LockForSubscription(ctx context.Context, productID, skuID uuid.UUID) (found bool, err error)
}
