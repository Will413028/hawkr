//go:build integration

package characterization

import (
	"context"
	"time"
	"uuid"

	ch "github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1alpha1/orderingv1alpha1connect"
)

type Product struct {
	StoreID string
	SkuID   uuid.UUID
	Price   int64
	Stock   int32
}

type Driver interface {
	Client(c ch.Caller) orderingv1alpha1connect.OrderingAppServiceClient
	BuyerID(c ch.Caller) string
	NewProduct(ctx context.Context, t ch.T, seller ch.Caller, price int64, stock int32) Product
	Pay(ctx context.Context, t ch.T, buyer ch.Caller, orderNo string)
	Advance(d time.Duration)
	CancelExpiredPayments(ctx context.Context, t ch.T)
	CompleteDueOrders(ctx context.Context, t ch.T)
}

func eventually(t ch.T, what string, ok func() bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for !ok() {
		select {
		case <-ctx.Done():
			t.Fatalf("等了 20 秒還是沒有：%s", what)
		case <-tick.C:
		}
	}
}
