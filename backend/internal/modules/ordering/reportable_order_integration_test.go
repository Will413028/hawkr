//go:build integration

package ordering

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func TestReportableOrderIsTheReportersOwnOrderOfThatStoreHoldingTheProduct(t *testing.T) {
	seed, reads := newReadSeed(t)
	product, other := uuid.NewV7(), uuid.NewV7()
	mine := seed.order(orderSpec{buyer: 1, store: 10, payable: 120, status: StatusCompleted})
	seed.item(mine.id, product)
	check := func(buyer, store int64, productID *uuid.UUID, no string) error {
		return seed.d.InTx(context.Background(), func(ctx context.Context) error {
			return reads.ReportableOrder(ctx, buyer, store, productID, no)
		})
	}

	if err := check(1, 10, &product, mine.no); err != nil {
		t.Fatalf("檢舉商品附自己含該商品的訂單：%v", err)
	}
	if err := check(1, 10, nil, mine.no); err != nil {
		t.Fatalf("檢舉店家附自己在該店的訂單：%v", err)
	}

	var first string
	for name, err := range map[string]error{
		"別人的訂單":   check(2, 10, &product, mine.no),
		"別家店的訂單":  check(1, 11, &product, mine.no),
		"不含該商品":   check(1, 10, &other, mine.no),
		"不存在的訂單":  check(1, 10, &product, "OREAD99999999"),
		"沒有訂單編號":  check(1, 10, nil, ""),
		"店家檢舉別人的": check(2, 10, nil, mine.no),
	} {
		if !errors.Is(err, ErrOrderNotFound) || apperr.KindOf(err) != apperr.KindNotFound {
			t.Errorf("%s：err = %v，要找不到訂單", name, err)
			continue
		}
		if first == "" {
			first = err.Error()
		}
		if err.Error() != first {
			t.Errorf("%s 的錯誤與其他情況不同：%q、%q", name, err.Error(), first)
		}
	}
}
