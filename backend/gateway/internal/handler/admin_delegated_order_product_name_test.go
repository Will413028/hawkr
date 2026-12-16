package handler

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	orderpb "github.com/Will413028/hawkr/go-pkg/proto/order"
)

func TestFirstDelegatedProductName(t *testing.T) {
	cases := []struct {
		name   string
		items  []*orderpb.OrderItemView
		want   string
		reason string
	}{
		{
			name:   "emptyItems",
			items:  nil,
			want:   "",
			reason: "沒有品項就回空字串，由前端走 fallback，不得自造文案",
		},
		{
			name: "prefersProductName",
			items: []*orderpb.OrderItemView{
				{ProductName: "有機小松菜", SkuName: "300g／包"},
			},
			want:   "有機小松菜",
			reason: "product_name 是商品名，sku_name 是規格名；有商品名就用商品名",
		},
		{
			name: "fallsBackToSkuName",
			items: []*orderpb.OrderItemView{
				{ProductName: "", SkuName: "溫室小黃瓜 600g"},
			},
			want: "溫室小黃瓜 600g",
			reason: "order_items.product_name 可為 NULL 而 sku_name NOT NULL；回空字串會讓" +
				"一筆搜得到（keyword 比對 sku_name）的訂單在畫面上顯示破折號",
		},
		{
			name: "blankProductNameIsTreatedAsEmpty",
			items: []*orderpb.OrderItemView{
				{ProductName: "   ", SkuName: "紅蘿蔔 1kg"},
			},
			want:   "紅蘿蔔 1kg",
			reason: "只有空白的商品名在畫面上與空字串沒有分別，不能因為它非空就採用",
		},
		{
			name: "takesOnlyTheFirstItem",
			items: []*orderpb.OrderItemView{
				{ProductName: "青花菜"},
				{ProductName: "高麗菜"},
			},
			want:   "青花菜",
			reason: "這一欄只承載第一件；其餘品名靠 itemCount 表達成「等 N 件」",
		},
		{
			name: "trimsSurroundingSpace",
			items: []*orderpb.OrderItemView{
				{ProductName: "  日光番茄  "},
			},
			want:   "日光番茄",
			reason: "快照欄位帶頭尾空白時，畫面會排出一段對不齊的縮排",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := firstDelegatedProductName(tc.items); got != tc.want {
				t.Errorf("firstDelegatedProductName() = %q, want %q —— %s", got, tc.want, tc.reason)
			}
		})
	}
}

func TestDelegatedOrderListItem_CarriesFirstProductName(t *testing.T) {
	const field = "firstProductName"
	for _, f := range collectJSONFieldNames(reflect.TypeOf(DelegatedOrderListItem{}), map[reflect.Type]bool{}) {
		if strings.EqualFold(f, field) {
			return
		}
	}
	t.Errorf("DelegatedOrderListItem 缺少 %q —— 搜尋比對品名，列表就必須說得出命中的是哪一件", field)
}

func TestListDelegatedOrders_ResponseRowsCarryFirstProductName(t *testing.T) {
	upstream := &orderpb.GetSellerOrdersResponse{
		Code: 0,
		Orders: []*orderpb.OrderSummaryView{
			{
				OrderNo:   "O005001417",
				ItemCount: "2",
				Items: []*orderpb.OrderItemView{
					{ProductName: "有機小松菜", SkuName: "300g／包"},
					{ProductName: "梨山高麗菜", SkuName: "1顆"},
				},
			},
			{
				OrderNo:   "O005001418",
				ItemCount: "1",
				Items: []*orderpb.OrderItemView{
					{ProductName: "   ", SkuName: "溫室小黃瓜 600g"},
				},
			},
			{OrderNo: "O005001419", ItemCount: "0"},
		},
		Meta: &orderpb.PageMeta{TotalItems: "3", CurrentPage: "1"},
	}
	want := map[string]string{
		"O005001417": "有機小松菜",
		"O005001418": "溫室小黃瓜 600g",
		"O005001419": "",
	}

	r, seen := newDelegatedOrderListRouterReturning(t, upstream)
	w := getDelegatedOrders(t, r, "")
	if w.Code != http.StatusOK {
		t.Fatalf("HTTP = %d, want 200；body=%s", w.Code, w.Body.String())
	}
	if len(*seen) != 1 {
		t.Fatalf("上游被呼叫 %d 次，want 1", len(*seen))
	}

	var body struct {
		Data struct {
			Records []map[string]any `json:"records"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("回應不是 JSON envelope：%v（body=%s）", err, w.Body.String())
	}
	if len(body.Data.Records) != len(want) {
		t.Fatalf("records 有 %d 列，want %d —— 列數對不上時逐列斷言驗的是別的東西，此時的綠燈是假的",
			len(body.Data.Records), len(want))
	}

	for _, rec := range body.Data.Records {
		orderNo, _ := rec["orderNo"].(string)
		expected, known := want[orderNo]
		if !known {
			t.Fatalf("回應出現預期外的 orderNo %q", orderNo)
		}
		raw, ok := rec["firstProductName"]
		if !ok {
			t.Errorf("%s 的回應缺少 firstProductName 鍵 —— 前端讀到 undefined，商品欄靜默退回破折號", orderNo)
			continue
		}
		got, _ := raw.(string)
		if got != expected {
			t.Errorf("%s 的 firstProductName = %q, want %q —— 欄位在、值沒帶到，"+
				"畫面上與「沒做這個功能」完全一樣，而四道 gate 全部放行", orderNo, got, expected)
		}
	}
}
