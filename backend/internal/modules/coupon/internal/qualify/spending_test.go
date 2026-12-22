package qualify

import (
	"context"
	"testing"
)

type countingSpending struct{ calls int }

func (c *countingSpending) HasStoreSpending(context.Context, int64, int64) (bool, error) {
	c.calls++
	return true, nil
}

func TestPerRequestAsksSpendingOncePerBuyerAndStore(t *testing.T) {
	spending := &countingSpending{}
	q := New(Deps{Spending: spending}).PerRequest()
	for _, pair := range [][2]int64{{1, 10}, {1, 10}, {1, 20}, {2, 10}, {1, 10}} {
		if ok, err := q.d.Spending.HasStoreSpending(context.Background(), pair[0], pair[1]); err != nil || !ok {
			t.Fatalf("HasStoreSpending(%v) = %v, %v", pair, ok, err)
		}
	}
	if spending.calls != 3 {
		t.Fatalf("查了 %d 次，預期 3", spending.calls)
	}
}
