//go:build integration

package characterization

import (
	"context"
	"time"

	ch "github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Product struct {
	StoreID string
	SkuID   ids.SkuID
	Price   int64
	Stock   int32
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
