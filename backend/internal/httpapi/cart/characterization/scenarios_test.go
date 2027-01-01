//go:build integration

package characterization

import (
	"context"
	"errors"

	ch "github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
)

const unknownSku = "00000000-0000-7000-8000-000000000001"

func listed(ctx context.Context, t ch.T, d *connectDriver, seller ch.Caller, price int64, stock int32) Sku {
	t.Helper()
	return ch.Must(t, ch.Ret(d.Listed(ctx, seller, price, stock)))
}

func lineOf(t ch.T, c Cart, sku string) Line {
	t.Helper()
	l, ok := c.Line(sku)
	if !ok {
		t.Fatalf("購物車沒有 %s：%+v", sku, c)
	}
	return l
}

func wantStock(t ch.T, err error, available int64) {
	t.Helper()
	var se *StockError
	if !errors.As(err, &se) {
		t.Fatalf("錯誤 %v，預期庫存不足", err)
	}
	if se.Available != available {
		t.Errorf("availableQuantity %d，預期 %d", se.Available, available)
	}
}

var scenarios = []ch.Scenario[*connectDriver]{
	{Name: "only signed-in customers have a cart (D1)", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		_, err := d.Get(ctx, ch.Anonymous)
		ch.WantKind(t, err, ch.ErrUnauthenticated)
		_, err = d.Add(ctx, ch.Anonymous, unknownSku, 1)
		ch.WantKind(t, err, ch.ErrUnauthenticated)
	}},
	{Name: "new buyer starts with an empty cart", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		c := ch.Must(t, ch.Ret(d.Get(ctx, ch.Buyer)))
		if len(c.Groups) != 0 || c.TotalQuantity != 0 {
			t.Errorf("新買家的購物車 %+v，預期空的", c)
		}
	}},
	{Name: "added line reads back with live catalog data", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		s := listed(ctx, t, d, ch.Seller, 120, 10)
		added := ch.Must(t, ch.Ret(d.Add(ctx, ch.Buyer, s.SkuID, 2)))
		got := ch.Must(t, ch.Ret(d.Get(ctx, ch.Buyer)))
		for _, c := range []Cart{added, got} {
			l := lineOf(t, c, s.SkuID)
			if l.Quantity != 2 || l.ProductID != s.ProductID || l.Title != s.Title || l.Price == nil || *l.Price != 120 || l.Available != 10 || l.Unavailable != Available {
				t.Errorf("列 %+v，預期 2 件、商品 %s、%q、120 元、可買 10 件、能買", l, s.ProductID, s.Title)
			}
			if c.TotalQuantity != 2 || len(c.Groups) != 1 || c.Groups[0].StoreID != s.StoreID {
				t.Errorf("購物車 %+v，預期一組店家 %s、共 2 件", c, s.StoreID)
			}
		}
	}},
	{Name: "adding the same sku again sums the quantity (D5)", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		s := listed(ctx, t, d, ch.Seller, 100, 10)
		ch.Must(t, ch.Ret(d.Add(ctx, ch.Buyer, s.SkuID, 2)))
		c := ch.Must(t, ch.Ret(d.Add(ctx, ch.Buyer, s.SkuID, 3)))
		if l := lineOf(t, c, s.SkuID); l.Quantity != 5 {
			t.Errorf("加兩次後 %d 件，預期 5", l.Quantity)
		}
	}},
	{Name: "update sets an absolute quantity and repeating it is idempotent (D5)", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		s := listed(ctx, t, d, ch.Seller, 100, 10)
		ch.Must(t, ch.Ret(d.Add(ctx, ch.Buyer, s.SkuID, 2)))
		for range 2 {
			c := ch.Must(t, ch.Ret(d.Update(ctx, ch.Buyer, s.SkuID, 7)))
			if l := lineOf(t, c, s.SkuID); l.Quantity != 7 || c.TotalQuantity != 7 {
				t.Errorf("改成 7 後 %d 件、共 %d 件", l.Quantity, c.TotalQuantity)
			}
		}
	}},
	{Name: "update rejects zero and a sku that is not in the cart", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		s := listed(ctx, t, d, ch.Seller, 100, 10)
		_, err := d.Update(ctx, ch.Buyer, s.SkuID, 3)
		ch.WantKind(t, err, ch.ErrNotFound)
		ch.Must(t, ch.Ret(d.Add(ctx, ch.Buyer, s.SkuID, 1)))
		_, err = d.Update(ctx, ch.Buyer, s.SkuID, 0)
		ch.WantKind(t, err, ch.ErrInvalid)
	}},
	{Name: "remove drops lines and ignores skus that are not in the cart", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		a := listed(ctx, t, d, ch.Seller, 100, 10)
		b := listed(ctx, t, d, ch.Seller, 200, 10)
		ch.Must(t, ch.Ret(d.Add(ctx, ch.Buyer, a.SkuID, 1)))
		ch.Must(t, ch.Ret(d.Add(ctx, ch.Buyer, b.SkuID, 2)))
		c := ch.Must(t, ch.Ret(d.Remove(ctx, ch.Buyer, a.SkuID, unknownSku)))
		if _, ok := c.Line(a.SkuID); ok {
			t.Errorf("移除後仍有 %s", a.SkuID)
		}
		if l := lineOf(t, c, b.SkuID); l.Quantity != 2 || c.TotalQuantity != 2 {
			t.Errorf("另一列 %+v、共 %d 件，預期 2 件", l, c.TotalQuantity)
		}
		again := ch.Must(t, ch.Ret(d.Remove(ctx, ch.Buyer, a.SkuID)))
		if again.TotalQuantity != 2 {
			t.Errorf("重複移除後共 %d 件，預期 2", again.TotalQuantity)
		}
	}},
	{Name: "carts are per buyer", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		s := listed(ctx, t, d, ch.Seller, 100, 10)
		ch.Must(t, ch.Ret(d.Add(ctx, ch.Buyer, s.SkuID, 1)))
		c := ch.Must(t, ch.Ret(d.Get(ctx, ch.Buyer2)))
		if _, ok := c.Line(s.SkuID); ok {
			t.Errorf("另一位買家看得到別人的列：%+v", c)
		}
	}},
	{Name: "lines group by store and only selected purchasable lines count toward the subtotal (D10)", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		a := listed(ctx, t, d, ch.Seller, 100, 10)
		b := listed(ctx, t, d, ch.Seller, 30, 10)
		other := listed(ctx, t, d, ch.Seller2, 500, 10)
		if err := d.SetDefaultAddress(ctx, ch.Buyer); err != nil {
			t.Fatalf("設預設地址：%v", err)
		}
		ch.Must(t, ch.Ret(d.Add(ctx, ch.Buyer, a.SkuID, 2)))
		ch.Must(t, ch.Ret(d.Add(ctx, ch.Buyer, other.SkuID, 1)))
		ch.Must(t, ch.Ret(d.Add(ctx, ch.Buyer, b.SkuID, 3)))
		c := ch.Must(t, ch.Ret(d.Get(ctx, ch.Buyer, a.SkuID)))
		if len(c.Groups) != 2 || c.Groups[0].StoreID != a.StoreID || c.Groups[1].StoreID != other.StoreID {
			t.Fatalf("分組 %+v，預期先 %s 後 %s（依組內最早加入）", c.Groups, a.StoreID, other.StoreID)
		}
		first := c.Groups[0]
		if len(first.Lines) != 2 || first.Lines[0].SkuID != a.SkuID || first.Lines[1].SkuID != b.SkuID {
			t.Errorf("組內順序 %+v，預期依加入時間", first.Lines)
		}
		if first.SelectedSubtotal != 200 || first.FeeAmount == nil || *first.FeeAmount != 60 || c.Destination != "63000050" {
			t.Errorf("勾選小計 %d、運費金額 %v、目的地 %q，預期 200、60（測試店家的區域運費是固定 60）、63000050（買家預設地址）", first.SelectedSubtotal, first.FeeAmount, c.Destination)
		}
		if second := c.Groups[1]; second.SelectedSubtotal != 0 || second.HasFeePreview {
			t.Errorf("沒勾選的組 %+v，預期小計 0、沒有運費預覽", second)
		}
	}},
	{Name: "a buyer without a default address gets address_required instead of a fee preview", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		s := listed(ctx, t, d, ch.Seller, 100, 10)
		ch.Must(t, ch.Ret(d.Add(ctx, ch.Buyer, s.SkuID, 2)))
		c := ch.Must(t, ch.Ret(d.Get(ctx, ch.Buyer, s.SkuID)))
		g := c.Groups[0]
		if !g.FeeAddressNeeded || g.FeeAmount != nil || g.FeeNotConfigured || c.Destination != "" {
			t.Errorf("運費預覽 %+v、目的地 %q，預期 address_required、沒有金額、沒有目的地", g, c.Destination)
		}
	}},
	{Name: "adding more than the stock is rejected with the available quantity, not truncated (D4)", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		s := listed(ctx, t, d, ch.Seller, 100, 3)
		_, err := d.Add(ctx, ch.Buyer, s.SkuID, 4)
		wantStock(t, err, 3)
		ch.Must(t, ch.Ret(d.Add(ctx, ch.Buyer, s.SkuID, 2)))
		_, err = d.Add(ctx, ch.Buyer, s.SkuID, 2)
		wantStock(t, err, 3)
		_, err = d.Update(ctx, ch.Buyer, s.SkuID, 4)
		wantStock(t, err, 3)
		if l := lineOf(t, ch.Must(t, ch.Ret(d.Get(ctx, ch.Buyer))), s.SkuID); l.Quantity != 2 {
			t.Errorf("被拒後 %d 件，預期仍是 2", l.Quantity)
		}
	}},
	{Name: "a line holds at most 99 units", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		s := listed(ctx, t, d, ch.Seller, 10, 200)
		ch.Must(t, ch.Ret(d.Add(ctx, ch.Buyer, s.SkuID, 50)))
		_, err := d.Add(ctx, ch.Buyer, s.SkuID, 50)
		ch.WantKind(t, err, ErrRejected)
		_, err = d.Update(ctx, ch.Buyer, s.SkuID, 100)
		ch.WantKind(t, err, ch.ErrInvalid)
		if l := lineOf(t, ch.Must(t, ch.Ret(d.Get(ctx, ch.Buyer))), s.SkuID); l.Quantity != 50 {
			t.Errorf("被拒後 %d 件，預期仍是 50", l.Quantity)
		}
	}},
	{Name: "out of stock sku is rejected with zero available (D4)", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		s := listed(ctx, t, d, ch.Seller, 100, 1)
		ch.Must(t, ch.Ret(struct{}{}, d.SetStock(ctx, ch.Seller, s, 0)))
		_, err := d.Add(ctx, ch.Buyer, s.SkuID, 1)
		wantStock(t, err, 0)
	}},
	{Name: "unknown and unlisted skus cannot be added (D4)", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		_, err := d.Add(ctx, ch.Buyer, unknownSku, 1)
		ch.WantKind(t, err, ch.ErrNotFound)
		s := listed(ctx, t, d, ch.Seller, 100, 5)
		ch.Must(t, ch.Ret(struct{}{}, d.Unlist(ctx, ch.Seller, s)))
		_, err = d.Add(ctx, ch.Buyer, s.SkuID, 1)
		ch.WantKind(t, err, ErrNotPurchasable)
	}},
	{Name: "sellers cannot add their own store's products (D4)", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		s := listed(ctx, t, d, ch.Seller, 100, 5)
		_, err := d.Add(ctx, ch.Seller, s.SkuID, 1)
		ch.WantKind(t, err, ErrRejected)
		if c := ch.Must(t, ch.Ret(d.Get(ctx, ch.Seller))); c.TotalQuantity != 0 {
			t.Errorf("被拒後購物車 %+v，預期空的", c)
		}
	}},
	{Name: "lines show why they cannot be checked out after the catalog changes (D3)", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		short := listed(ctx, t, d, ch.Seller, 100, 5)
		empty := listed(ctx, t, d, ch.Seller, 100, 5)
		gone := listed(ctx, t, d, ch.Seller, 100, 5)
		for _, s := range []Sku{short, empty, gone} {
			ch.Must(t, ch.Ret(d.Add(ctx, ch.Buyer, s.SkuID, 3)))
		}
		ch.Must(t, ch.Ret(struct{}{}, d.SetStock(ctx, ch.Seller, short, 2)))
		ch.Must(t, ch.Ret(struct{}{}, d.SetStock(ctx, ch.Seller, empty, 0)))
		ch.Must(t, ch.Ret(struct{}{}, d.Unlist(ctx, ch.Seller, gone)))
		c := ch.Must(t, ch.Ret(d.Get(ctx, ch.Buyer, short.SkuID, empty.SkuID, gone.SkuID)))
		for _, w := range []struct {
			sku       Sku
			want      Unavailable
			available int32
		}{{short, InsufficientStock, 2}, {empty, OutOfStock, 0}, {gone, NotPurchasable, 0}} {
			l := lineOf(t, c, w.sku.SkuID)
			if l.Unavailable != w.want || !l.HasMessage || l.Available != w.available || l.Quantity != 3 {
				t.Errorf("列 %+v，預期 %s、帶句子、可買 %d、數量仍是 3", l, w.want, w.available)
			}
		}
		if c.Groups[0].SelectedSubtotal != 0 || c.Groups[0].HasFeePreview {
			t.Errorf("都不能買的組 %+v，預期小計 0、沒有運費預覽", c.Groups[0])
		}
	}},
	{Name: "malformed sku id is invalid", Run: func(ctx context.Context, t ch.T, d *connectDriver) {
		_, err := d.Add(ctx, ch.Buyer, "not-a-uuid", 1)
		ch.WantKind(t, err, ch.ErrInvalid)
		_, err = d.Remove(ctx, ch.Buyer, "not-a-uuid")
		ch.WantKind(t, err, ch.ErrInvalid)
	}},
}
