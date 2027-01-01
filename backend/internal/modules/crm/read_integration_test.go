//go:build integration

package crm_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *fixture) seedKeysetStore(base uuid.UUID, n int) {
	f.t.Helper()
	for i := 0; i < n; i++ {
		buyer := idfixture.Offset(base, int64(i))
		f.mustOrder(f.storeA, buyer, int64(100*(i%3+1)))
		if i%2 == 0 {
			f.mustOrder(f.storeA, buyer, 0)
		}
	}
}

func (f *fixture) allCustomers(in crm.CustomerListInput) []crm.Customer {
	f.t.Helper()
	in.StoreID = f.storeA
	in.Size = 4
	var out []crm.Customer
	for pages := 0; ; pages++ {
		if pages > 100 {
			f.t.Fatal("分頁沒有結束")
		}
		page, err := f.m.ListCustomers(context.Background(), in)
		if err != nil {
			f.t.Fatal(err)
		}
		if len(page.Customers) > 4 {
			f.t.Fatalf("一頁 %d 筆，超過要求的 4", len(page.Customers))
		}
		out = append(out, page.Customers...)
		if page.Next == nil {
			return out
		}
		in.After = page.Next
	}
}

func TestKeysetPaginationWithTies(t *testing.T) {
	t.Parallel()
	f := setup(t)
	const n = 25
	f.seedKeysetStore(buyer1, n)
	for _, sort := range []crm.SortBy{crm.SortTotalSpent, crm.SortOrderCount, crm.SortFirstOrderAt} {
		for _, desc := range []bool{true, false} {
			t.Run(fmt.Sprintf("sort=%d desc=%v", sort, desc), func(t *testing.T) {
				got := f.allCustomers(crm.CustomerListInput{Sort: sort, Desc: desc})
				if len(got) != n {
					t.Fatalf("共 %d 筆，預期 %d", len(got), n)
				}
				seen := map[uuid.UUID]bool{}
				for _, c := range got {
					if seen[c.BuyerID] {
						t.Fatalf("買家 %s 重複出現", c.BuyerID)
					}
					seen[c.BuyerID] = true
				}
				key := func(c crm.Customer) customerKey {
					switch sort {
					case crm.SortTotalSpent:
						return customerKey{c.TotalSpent, c.BuyerID}
					case crm.SortOrderCount:
						return customerKey{int64(c.OrderCount), c.BuyerID}
					case crm.SortFirstOrderAt:
						return customerKey{c.FirstOrderAt.UnixNano(), c.BuyerID}
					}
					panic("unknown sort")
				}
				ok := slices.IsSortedFunc(got, func(a, b crm.Customer) int {
					ka, kb := key(a), key(b)
					c := 0
					switch {
					case ka.value != kb.value:
						c = cmpInt(ka.value, kb.value)
					default:
						c = ka.buyer.Compare(kb.buyer)
					}
					if desc {
						return -c
					}
					return c
				})
				if !ok {
					t.Fatalf("排序不是 (排序鍵, buyer_id) %v 序", map[bool]string{true: "遞減", false: "遞增"}[desc])
				}
			})
		}
	}
}

func cmpInt(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func TestListCustomersFilters(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.seedKeysetStore(buyer1, 10)
	for _, b := range []uuid.UUID{buyer1, idfixture.Buyer(idfixture.Number(idfixture.Offset(buyer1, int64(3)))), idfixture.Buyer(idfixture.Number(idfixture.Offset(buyer1, int64(7))))} {
		if _, err := f.m.SetCustomerType(ctx, f.storeA, b, crm.TypeVIP); err != nil {
			t.Fatal(err)
		}
	}
	f.mustAddTags(f.storeA, idfixture.Buyer(idfixture.Number(idfixture.Offset(buyer1, int64(3)))), "常客")
	f.mustAddTags(f.storeA, idfixture.Buyer(idfixture.Number(idfixture.Offset(buyer1, int64(4)))), "常客", "團購")
	tags, _ := f.m.ListTags(ctx, f.storeA)
	var regular crm.Tag
	for _, tg := range tags {
		if tg.Name == "常客" {
			regular = tg
		}
	}
	vip := crm.TypeVIP
	got := f.allCustomers(crm.CustomerListInput{Type: &vip, Sort: crm.SortFirstOrderAt})
	if ids := buyerIDs(got); !slices.Equal(ids, []uuid.UUID{buyer1, idfixture.Buyer(idfixture.Number(idfixture.Offset(buyer1, int64(3)))), idfixture.Buyer(idfixture.Number(idfixture.Offset(buyer1, int64(7))))}) {
		t.Fatalf("VIP 篩選 %v", ids)
	}
	got = f.allCustomers(crm.CustomerListInput{TagID: &regular.ID, Sort: crm.SortFirstOrderAt})
	if ids := buyerIDs(got); !slices.Equal(ids, []uuid.UUID{idfixture.Buyer(idfixture.Number(idfixture.Offset(buyer1, int64(3)))), idfixture.Buyer(idfixture.Number(idfixture.Offset(buyer1, int64(4))))}) {
		t.Fatalf("標籤篩選 %v", ids)
	}
	got = f.allCustomers(crm.CustomerListInput{TagID: &regular.ID, Type: &vip, Sort: crm.SortFirstOrderAt})
	if ids := buyerIDs(got); !slices.Equal(ids, []uuid.UUID{idfixture.Buyer(idfixture.Number(idfixture.Offset(buyer1, int64(3))))}) {
		t.Fatalf("標籤加 VIP 篩選 %v", ids)
	}
	all := f.allCustomers(crm.CustomerListInput{Sort: crm.SortFirstOrderAt})
	for _, c := range all {
		if c.Tags == nil {
			t.Fatalf("買家 %s 的 Tags 是 nil", c.BuyerID)
		}
		if c.BuyerID == idfixture.Buyer(idfixture.Number(idfixture.Offset(buyer1, int64(4)))) && (len(c.Tags) != 2 || c.Tags[0].Name != "團購" && c.Tags[0].Name != "常客") {
			t.Fatalf("買家 %s 的標籤 %+v", c.BuyerID, c.Tags)
		}
	}
	if _, err := f.m.ListCustomers(ctx, crm.CustomerListInput{StoreID: f.storeA, Type: ptr(crm.CustomerType("BLOCKLIST"))}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("未知分類：err=%v，預期 InvalidInput", err)
	}
	other, err := f.m.ListCustomers(ctx, crm.CustomerListInput{StoreID: f.storeB})
	if err != nil || len(other.Customers) != 0 || other.Next != nil {
		t.Fatalf("店 B：%+v err=%v", other, err)
	}
}

func ptr[T any](v T) *T { return &v }

func buyerIDs(cs []crm.Customer) []uuid.UUID {
	out := make([]uuid.UUID, len(cs))
	for i, c := range cs {
		out[i] = c.BuyerID
	}
	slices.SortFunc(out, uuid.UUID.Compare)
	return out
}

func TestSetCustomerType(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	wantKind(t, errOnly(f.m.SetCustomerType(ctx, f.storeA, buyer1, crm.TypeVIP)), apperr.KindNotFound, crm.ReasonCustomerNotFound)
	f.mustOrder(f.storeA, buyer1, 100)
	for _, bad := range []crm.CustomerType{"BLOCKLIST", "blocklist", "", "vip", "ADMIN"} {
		if _, err := f.m.SetCustomerType(ctx, f.storeA, buyer1, bad); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%q：err=%v，預期 InvalidInput", bad, err)
		}
	}
	if _, err := f.m.SetCustomerType(ctx, f.storeA, buyer1, crm.TypeVIP); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Pool().Exec(ctx, "UPDATE crm.customers SET customer_type = 'BLOCKLIST'"); err == nil {
		t.Fatal("DB 接受了 BLOCKLIST")
	}
	c, err := f.m.GetCustomer(ctx, f.storeA, buyer1)
	if err != nil || c.Type != crm.TypeVIP {
		t.Fatalf("customer=%+v err=%v", c, err)
	}
	wantKind(t, errOnly(f.m.SetCustomerType(ctx, f.storeB, buyer1, crm.TypeVIP)), apperr.KindNotFound, crm.ReasonCustomerNotFound)
}

func TestGetCustomer(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, err := f.m.GetCustomer(ctx, f.storeA, buyer1)
	wantKind(t, err, apperr.KindNotFound, crm.ReasonCustomerNotFound)
	f.mustOrder(f.storeA, buyer1, 800)
	f.mustOrder(f.storeA, buyer1, 200)
	f.mustAddTags(f.storeA, buyer1, "乙", "甲")
	c, err := f.m.GetCustomer(ctx, f.storeA, buyer1)
	if err != nil {
		t.Fatal(err)
	}
	if c.StoreID != f.storeA || c.BuyerID != buyer1 || c.Type != crm.TypeNormal || c.TotalSpent != 1000 || c.Currency != "TWD" || c.OrderCount != 2 || c.FirstOrderAt.IsZero() {
		t.Fatalf("customer = %+v", c)
	}
	if len(c.Tags) != 2 || c.Tags[0].Name != "乙" && c.Tags[0].Name != "甲" {
		t.Fatalf("tags = %+v", c.Tags)
	}
	names := []string{c.Tags[0].Name, c.Tags[1].Name}
	if !slices.IsSorted(names) {
		t.Fatalf("標籤不是名稱升序：%v", names)
	}
}

func TestCustomersAmong(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.mustOrder(f.storeA, buyer1, 100)
	f.mustOrder(f.storeB, buyer2, 100)
	got, err := f.m.CustomersAmong(ctx, f.storeA, []uuid.UUID{buyer1, buyer2, buyer1})
	if err != nil || len(got) != 1 || !got[buyer1] {
		t.Fatalf("got %v err=%v，預期只有 buyer1", got, err)
	}
	if got, err := f.m.CustomersAmong(ctx, f.storeA, nil); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("空清單：%v %v", got, err)
	}
	var tooMany []uuid.UUID
	for n := int64(1); n <= int64(crm.MaxBuyerIDs)+1; n++ {
		i := idfixture.Store(n)
		tooMany = append(tooMany, i)
	}
	if _, err := f.m.CustomersAmong(ctx, f.storeA, tooMany); err == nil {
		t.Fatal("超過上限要失敗")
	}
	if _, err := f.m.CustomersAmong(ctx, f.storeA, []uuid.UUID{buyer1, uuid.Nil()}); err == nil {
		t.Fatal("非正整數要失敗")
	}
	f.markInactive("BUYER", buyer1)
	if got, err := f.m.CustomersAmong(ctx, f.storeA, []uuid.UUID{buyer1}); err != nil || len(got) != 0 {
		t.Fatalf("已關閉的買家：%v %v", got, err)
	}
	f.markInactive("STORE", f.storeB)
	wantKind(t, errOnly(f.m.CustomersAmong(ctx, f.storeB, []uuid.UUID{buyer2})), apperr.KindNotFound, crm.ReasonCustomerNotFound)
}

func TestVIPStatuses(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.mustOrder(f.storeA, buyer1, 100)
	f.mustOrder(f.storeB, buyer1, 100)
	f.mustOrder(f.storeA, buyer2, 100)
	if _, err := f.m.SetCustomerType(ctx, f.storeA, buyer1, crm.TypeVIP); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.SetCustomerType(ctx, f.storeA, buyer2, crm.TypeVIP); err != nil {
		t.Fatal(err)
	}
	got, err := f.m.VIPStatuses(ctx, buyer1, []uuid.UUID{f.storeA, f.storeB, f.storeC, f.storeA})
	if err != nil {
		t.Fatal(err)
	}
	want := map[uuid.UUID]bool{f.storeA: true, f.storeB: false, f.storeC: false}
	if len(got) != len(want) || got[f.storeA] != true || got[f.storeB] != false || got[f.storeC] != false {
		t.Fatalf("got %v，預期 %v", got, want)
	}
	if got, err := f.m.VIPStatuses(ctx, buyer1, nil); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("空清單：%v %v，預期空 map", got, err)
	}
	var tooMany []uuid.UUID
	for n := int64(1); n <= int64(crm.MaxStoreIDs)+1; n++ {
		i := idfixture.Store(n)
		tooMany = append(tooMany, i)
	}
	if _, err := f.m.VIPStatuses(ctx, buyer1, tooMany); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("超過上限：err=%v", err)
	}
	if _, err := f.m.VIPStatuses(ctx, buyer1, []uuid.UUID{f.storeA, uuid.Nil()}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("非正整數：err=%v", err)
	}
}

type customerKey struct {
	value int64
	buyer uuid.UUID
}
