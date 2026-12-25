package jobs

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

func EnqueuePages[K any](ctx context.Context, database *db.DB, size int,
	list func(ctx context.Context, after K) ([]K, error), enqueue func(context.Context, K) error,
) (int, error) {
	var after K
	total := 0
	for {
		var keys []K
		err := database.InTx(ctx, func(ctx context.Context) error {
			var err error
			if keys, err = list(ctx, after); err != nil {
				return err
			}
			for _, key := range keys {
				if err := enqueue(ctx, key); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return total, err
		}
		total += len(keys)
		if len(keys) < size {
			return total, nil
		}
		after = keys[len(keys)-1]
	}
}
