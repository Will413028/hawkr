package testdb

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

func MeetBeforeCommit(t *testing.T, d *db.DB, first, second func(context.Context) error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
	defer cancel()
	works := []func(context.Context) error{first, second}
	arrived, release, done := make(chan struct{}, len(works)), make(chan struct{}), make(chan error, len(works))
	attempts := make([]atomic.Int32, len(works))
	for i, work := range works {
		go func() {
			done <- d.InTx(ctx, func(ctx context.Context) error {
				if attempts[i].Add(1) == 1 {
					err := db.BeforeCommit(ctx, func(ctx context.Context) error {
						arrived <- struct{}{}
						select {
						case <-release:
							return nil
						case <-ctx.Done():
							return ctx.Err()
						}
					})
					if err != nil {
						return err
					}
				}
				return work(ctx)
			})
		}()
	}
	for range works {
		select {
		case <-arrived:
		case err := <-done:
			t.Fatalf("兩邊都到提交前之前就有一邊結束：%v", err)
		}
	}
	close(release)
	for range works {
		if err := <-done; err != nil {
			t.Errorf("同時提交：%v", err)
		}
	}
	for i := range attempts {
		if n := attempts[i].Load(); n != 1 {
			t.Errorf("第 %d 邊的 transaction 跑了 %d 次，不相干的工作不該死結重試", i+1, n)
		}
	}
}
