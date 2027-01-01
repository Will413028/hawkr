//go:build integration

package crm_test

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"

	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func TestOnlyCompletedOrdersMakeACustomerWhoStartsAsNormal(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	for i, status := range []string{"PENDING_PAYMENT", "PAID", "SHIPPED", "CANCELLED"} {
		f.order(f.storeA, ids.From[ids.BuyerID](idfixture.Offset(buyer1.UUID(), int64(i))), 100, status)
	}
	page, err := f.m.ListCustomers(ctx, crm.CustomerListInput{StoreID: f.storeA, Sort: crm.SortTotalSpent})
	if err != nil || len(page.Customers) != 0 {
		t.Fatalf("page=%+v err=%v，預期沒有客戶", page.Customers, err)
	}
	f.mustOrder(f.storeA, buyer1, 300)
	f.mustOrder(f.storeA, buyer1, 200)
	c, err := f.m.GetCustomer(ctx, f.storeA, buyer1)
	if err != nil || c.Type != crm.TypeNormal || c.TotalSpent != 500 || c.OrderCount != 2 || c.Currency != "TWD" || c.FirstOrderAt.IsZero() {
		t.Fatalf("customer=%+v err=%v", c, err)
	}
	normal := crm.TypeNormal
	page, err = f.m.ListCustomers(ctx, crm.CustomerListInput{StoreID: f.storeA, Sort: crm.SortTotalSpent, Type: &normal})
	if err != nil || len(page.Customers) != 1 || page.Customers[0].BuyerID != buyer1 {
		t.Fatalf("NORMAL 篩選：%+v err=%v", page.Customers, err)
	}
	if n := f.count("crm.customers"); n != 0 {
		t.Fatalf("讀取建立了 %d 個註記列", n)
	}
}

func TestPartialRefundReducesSpending(t *testing.T) {
	t.Parallel()
	f := setup(t)
	o := f.mustOrder(f.storeA, buyer1, 1000)
	f.refund(o, 300)
	f.mustOrder(f.storeA, buyer1, 100)
	c, err := f.m.GetCustomer(context.Background(), f.storeA, buyer1)
	if err != nil || c.TotalSpent != 800 || c.OrderCount != 2 {
		t.Fatalf("customer=%+v err=%v，預期消費 800、2 筆", c, err)
	}
}

func TestFullyRefundedAndNotReceivedOrdersKeepTheCustomerWithNoSpending(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.refund(f.mustOrder(f.storeA, buyer1, 1000), 1000)
	f.notReceived(f.mustOrder(f.storeA, buyer2, 500), "APPROVED")
	f.notReceived(f.mustOrder(f.storeA, ids.From[ids.BuyerID](idfixture.Offset(buyer1.UUID(), int64(5))), 500), "REJECTED")
	for buyerID, want := range map[ids.BuyerID]int64{buyer1: 0, buyer2: 0, idfixture.OffsetBuyer(buyer1, 5): 500} {
		c, err := f.m.GetCustomer(ctx, f.storeA, buyerID)
		if err != nil || c.TotalSpent != want || c.OrderCount != 1 {
			t.Errorf("買家 %s：%+v err=%v，預期消費 %d、1 筆", buyerID, c, err, want)
		}
	}
	got, err := f.m.CustomersAmong(ctx, f.storeA, []ids.BuyerID{buyer1, buyer2})
	if err != nil || len(got) != 2 {
		t.Fatalf("CustomersAmong = %v, %v", got, err)
	}
}

func TestWritesForNonCustomersAreNotFoundAndCreateNoRow(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.order(f.storeA, buyer1, 100, "SHIPPED")
	f.mustOrder(f.storeB, buyer1, 100)
	wantKind(t, errOnly(f.m.SetCustomerType(ctx, f.storeA, buyer1, crm.TypeVIP)), apperr.KindNotFound, crm.ReasonCustomerNotFound)
	wantKind(t, errOnly(f.m.AddCustomerTags(ctx, f.storeA, buyer1, []string{"常客"})), apperr.KindNotFound, crm.ReasonCustomerNotFound)
	if n := f.count("crm.customers") + f.count("crm.tags") + f.count("crm.customer_tags"); n != 0 {
		t.Fatalf("非客戶的寫入留下 %d 列", n)
	}
}

func TestTagLimitHoldsUnderConcurrentAdds(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.mustOrder(f.storeA, buyer1, 100)
	var names []string
	for i := 0; i < crm.MaxTagsPerCustomer-1; i++ {
		names = append(names, fmt.Sprintf("c%d", i))
	}
	f.mustAddTags(f.storeA, buyer1, names...)
	var arrived atomic.Int32
	both := make(chan struct{})
	meet := func() {
		if arrived.Add(1) == 2 {
			close(both)
		}
		select {
		case <-both:
		case <-time.After(time.Second):
		}
	}
	f.onNewID.Store(&meet)
	errs := parallel(2, func(i int) error {
		return errOnly(f.m.AddCustomerTags(ctx, f.storeA, buyer1, []string{fmt.Sprintf("n%d", i)}))
	})
	denied := 0
	for _, err := range errs {
		if err != nil {
			wantKind(t, err, apperr.KindFailedPrecondition, crm.ReasonCustomerTagLimit)
			denied++
		}
	}
	if n := f.count("crm.customer_tags"); n != crm.MaxTagsPerCustomer || denied != 1 {
		t.Fatalf("貼標 %d 筆、拒絕 %d 次，預期 %d 筆、1 次", n, denied, crm.MaxTagsPerCustomer)
	}
}

func TestStoreConditionIsPushedIntoThePublishedFunction(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.mustOrder(f.storeA, buyer1, 100)
	tx, err := f.db.Pool().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, "DROP INDEX ordering.orders_buyer_placed, ordering.orders_status_completed_at; SET LOCAL enable_seqscan = off"); err != nil {
		t.Fatal(err)
	}
	rows, err := tx.Query(ctx, "EXPLAIN (COSTS OFF) SELECT * FROM ordering.pub_store_customers('"+f.storeA.String()+"')")
	if err != nil {
		t.Fatal(err)
	}
	var plan strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(line + "\n")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	got := plan.String()
	if strings.Contains(got, "Function Scan") || !strings.Contains(got, "orders_store_placed") || !strings.Contains(got, "Index Cond: (store_id = ") {
		t.Fatalf("店家條件沒有推進函式，執行計畫：\n%s", got)
	}
}
