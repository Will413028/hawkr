package registry

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func TestOrderTypesGoldenRendering(t *testing.T) {
	const checkout = "0190a000-0000-7000-8000-0000000000e1"
	const order = "0190a000-0000-7000-8000-0000000000c2"
	cases := []struct {
		name   string
		typ    string
		locale uitext.Locale
		params string
		want   Rendered
	}{
		{
			name: "paid group of two", typ: "order_paid_buyer", locale: uitext.ZhTW,
			params: `{"buyer_id":"00000000-0000-7000-800b-000000000009","checkout_id":"` + checkout + `","order_nos":["O7K3M9Q2X4ZB","O8N4P1R5Y6WC"],"occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "訂單已成立", Body: "你的 2 張訂單已付款成立，各賣家會分別安排出貨。", DeepLink: "/account/orders",
				Presentation: model.PresentationOrder, StateHint: model.StateHintOrder, Locale: uitext.ZhTW,
			},
		},
		{
			name: "paid single order links to the detail page", typ: "order_paid_buyer", locale: uitext.EN,
			params: `{"buyer_id":"00000000-0000-7000-800b-000000000009","checkout_id":"` + checkout + `","order_nos":["O7K3M9Q2X4ZB"],"occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "Order confirmed", Body: "Your order O7K3M9Q2X4ZB is confirmed. The seller will ship it soon.", DeepLink: "/en/account/orders/O7K3M9Q2X4ZB",
				Presentation: model.PresentationOrder, StateHint: model.StateHintOrder, Locale: uitext.EN,
			},
		},
		{
			name: "payment timeout single", typ: "order_payment_timeout_buyer", locale: uitext.ZhTW,
			params: `{"buyer_id":"00000000-0000-7000-800b-000000000009","checkout_id":"` + checkout + `","order_nos":["O7K3M9Q2X4ZB"],"occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "訂單已取消", Body: "訂單 O7K3M9Q2X4ZB 因超過付款期限已取消。", DeepLink: "/account/orders/O7K3M9Q2X4ZB",
				Presentation: model.PresentationOrder, StateHint: model.StateHintOrder, Locale: uitext.ZhTW,
			},
		},
		{
			name: "store suspended does not state a count", typ: "order_store_suspended_buyer", locale: uitext.EN,
			params: `{"buyer_id":"00000000-0000-7000-800b-000000000009","suspension_event_id":"` + order + `","occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "Order cancelled", Body: "Your unpaid orders were cancelled because one of the sellers' stores was suspended by the platform. See your orders for details.", DeepLink: "/en/account/orders",
				Presentation: model.PresentationOrder, StateHint: model.StateHintOrder, Locale: uitext.EN,
			},
		},
		{
			name: "store closed refunds the paid order", typ: "order_store_closed_buyer", locale: uitext.ZhTW,
			params: `{"buyer_id":"00000000-0000-7000-800b-000000000009","order_id":"` + order + `","order_no":"O7K3M9Q2X4ZB","occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "訂單已取消", Body: "訂單 O7K3M9Q2X4ZB 因賣家停止營業而取消，款項會全額退款。", DeepLink: "/account/orders/O7K3M9Q2X4ZB",
				Presentation: model.PresentationOrder, StateHint: model.StateHintOrder, Locale: uitext.ZhTW,
			},
		},
		{
			name: "store closed refund in English", typ: "order_store_closed_buyer", locale: uitext.EN,
			params: `{"buyer_id":"00000000-0000-7000-800b-000000000009","order_id":"` + order + `","order_no":"O7K3M9Q2X4ZB","occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "Order cancelled", Body: "Order O7K3M9Q2X4ZB was cancelled because the seller stopped operating. You will receive a full refund.", DeepLink: "/en/account/orders/O7K3M9Q2X4ZB",
				Presentation: model.PresentationOrder, StateHint: model.StateHintOrder, Locale: uitext.EN,
			},
		},
		{
			name: "handling overdue buyer is a refund presentation", typ: "order_handling_overdue_buyer", locale: uitext.ZhTW,
			params: `{"buyer_id":"00000000-0000-7000-800b-000000000009","order_id":"` + order + `","order_no":"O7K3M9Q2X4ZB","occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "訂單因賣家逾期未出貨已取消", Body: "訂單 O7K3M9Q2X4ZB 因賣家未在期限內出貨已取消。若你已付款，款項會全額退回原付款方式。", DeepLink: "/account/orders/O7K3M9Q2X4ZB",
				Presentation: model.PresentationRefund, StateHint: model.StateHintOrder, Locale: uitext.ZhTW,
			},
		},
		{
			name: "shipped with a listed carrier", typ: "order_shipped_buyer", locale: uitext.ZhTW,
			params: `{"buyer_id":"00000000-0000-7000-800b-000000000009","order_id":"` + order + `","order_no":"O7K3M9Q2X4ZB","carrier":"BLACK_CAT","tracking_no":"TRK0123456789","occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "訂單已出貨", Body: "訂單 O7K3M9Q2X4ZB 已交由黑貓宅急便寄出，追蹤號碼 TRK0123456789。", DeepLink: "/account/orders/O7K3M9Q2X4ZB",
				Presentation: model.PresentationOrder, StateHint: model.StateHintOrder, Locale: uitext.ZhTW,
			},
		},
		{
			name: "shipped with the other carrier names no carrier", typ: "order_shipped_buyer", locale: uitext.EN,
			params: `{"buyer_id":"00000000-0000-7000-800b-000000000009","order_id":"` + order + `","order_no":"O7K3M9Q2X4ZB","carrier":"OTHER","tracking_no":"TRK0123456789","occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "Your order has shipped", Body: "Order O7K3M9Q2X4ZB has shipped. Tracking number: TRK0123456789.", DeepLink: "/en/account/orders/O7K3M9Q2X4ZB",
				Presentation: model.PresentationOrder, StateHint: model.StateHintOrder, Locale: uitext.EN,
			},
		},
		{
			name: "delegate cancel with a refund", typ: "order_cancelled_by_delegate_seller", locale: uitext.ZhTW,
			params: `{"store_id":"00000000-0000-7000-800c-000000000007","order_id":"` + order + `","order_no":"O7K3M9Q2X4ZB","reason":"缺貨","currency":"TWD","refund_amount":1234567,"occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "平台人員已替你取消訂單", Body: "平台人員以你的店家名義取消訂單 O7K3M9Q2X4ZB，將全額退款 NT$1,234,567 給買家。原因：缺貨", DeepLink: "/seller-center/orders/O7K3M9Q2X4ZB",
				Presentation: model.PresentationRefund, StateHint: model.StateHintOrder, Locale: uitext.ZhTW,
			},
		},
		{
			name: "delegate cancel without a refund", typ: "order_cancelled_by_delegate_seller", locale: uitext.ZhTW,
			params: `{"store_id":"00000000-0000-7000-800c-000000000007","order_id":"` + order + `","order_no":"O7K3M9Q2X4ZB","reason":"缺貨","currency":"TWD","refund_amount":0,"occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "平台人員已替你取消訂單", Body: "平台人員以你的店家名義取消訂單 O7K3M9Q2X4ZB。原因：缺貨", DeepLink: "/seller-center/orders/O7K3M9Q2X4ZB",
				Presentation: model.PresentationRefund, StateHint: model.StateHintOrder, Locale: uitext.ZhTW,
			},
		},
		{
			name: "delegate cancel in English", typ: "order_cancelled_by_delegate_seller", locale: uitext.EN,
			params: `{"store_id":"00000000-0000-7000-800c-000000000007","order_id":"` + order + `","order_no":"O7K3M9Q2X4ZB","reason":"缺貨","currency":"TWD","refund_amount":660,"occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "Platform staff cancelled an order for you", Body: "Platform staff cancelled order O7K3M9Q2X4ZB in your store's name. NT$660 will be refunded to the buyer in full. Reason: 缺貨", DeepLink: "/en/seller-center/orders/O7K3M9Q2X4ZB",
				Presentation: model.PresentationRefund, StateHint: model.StateHintOrder, Locale: uitext.EN,
			},
		},
		{
			name: "seller cancel with a refund", typ: "order_cancelled_by_seller_buyer", locale: uitext.ZhTW,
			params: `{"buyer_id":"00000000-0000-7000-800b-000000000009","order_id":"` + order + `","order_no":"O7K3M9Q2X4ZB","reason":"缺貨","refund_amount":660,"occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "賣家取消了你的訂單", Body: "訂單 O7K3M9Q2X4ZB 已被賣家取消，款項會全額退款。取消原因：缺貨", DeepLink: "/account/orders/O7K3M9Q2X4ZB",
				Presentation: model.PresentationRefund, StateHint: model.StateHintOrder, Locale: uitext.ZhTW,
			},
		},
		{
			name: "seller cancel without a refund", typ: "order_cancelled_by_seller_buyer", locale: uitext.ZhTW,
			params: `{"buyer_id":"00000000-0000-7000-800b-000000000009","order_id":"` + order + `","order_no":"O7K3M9Q2X4ZB","reason":"缺貨","refund_amount":0,"occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "賣家取消了你的訂單", Body: "訂單 O7K3M9Q2X4ZB 已被賣家取消。取消原因：缺貨", DeepLink: "/account/orders/O7K3M9Q2X4ZB",
				Presentation: model.PresentationRefund, StateHint: model.StateHintOrder, Locale: uitext.ZhTW,
			},
		},
		{
			name: "seller cancel without a refund in English", typ: "order_cancelled_by_seller_buyer", locale: uitext.EN,
			params: `{"buyer_id":"00000000-0000-7000-800b-000000000009","order_id":"` + order + `","order_no":"O7K3M9Q2X4ZB","reason":"缺貨","refund_amount":0,"occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "The seller cancelled your order", Body: "The seller cancelled order O7K3M9Q2X4ZB. Reason: 缺貨", DeepLink: "/en/account/orders/O7K3M9Q2X4ZB",
				Presentation: model.PresentationRefund, StateHint: model.StateHintOrder, Locale: uitext.EN,
			},
		},
		{
			name: "new order merges unread rows per store", typ: "order_new_seller", locale: uitext.ZhTW,
			params: `{"store_id":"00000000-0000-7000-800c-000000000007","order_id":"` + order + `","order_no":"O7K3M9Q2X4ZB","occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "有新訂單", Body: "訂單 O7K3M9Q2X4ZB 已付款成立，請盡快安排出貨。", DeepLink: "/seller-center/orders/O7K3M9Q2X4ZB",
				Presentation: model.PresentationOrder, StateHint: model.StateHintOrder, AggregationKey: "order_new_seller:new_order:00000000-0000-7000-800c-000000000007", Locale: uitext.ZhTW,
			},
		},
		{
			name: "handling due soon shows the deadline", typ: "order_handling_due_soon_seller", locale: uitext.ZhTW,
			params: `{"store_id":"00000000-0000-7000-800c-000000000007","order_id":"` + order + `","order_no":"O7K3M9Q2X4ZB","handling_due_at":"2026-11-23T16:00:00Z","occurred_at":"2026-11-22T16:00:00Z"}`,
			want: Rendered{
				Title: "訂單即將逾期未出貨", Body: "訂單 O7K3M9Q2X4ZB 須在 2026/11/24 00:00 前出貨，逾期系統會自動取消，已收的款項會退回買家。", DeepLink: "/seller-center/orders/O7K3M9Q2X4ZB",
				Presentation: model.PresentationOrder, StateHint: model.StateHintOrder, Locale: uitext.ZhTW,
			},
		},
		{
			name: "handling overdue seller", typ: "order_handling_overdue_seller", locale: uitext.EN,
			params: `{"store_id":"00000000-0000-7000-800c-000000000007","order_id":"` + order + `","order_no":"O7K3M9Q2X4ZB","occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "Order cancelled for late shipping", Body: "Order O7K3M9Q2X4ZB was cancelled by the system because it was not shipped before the deadline. Any payment received will be refunded to the buyer.", DeepLink: "/en/seller-center/orders/O7K3M9Q2X4ZB",
				Presentation: model.PresentationOrder, StateHint: model.StateHintOrder, Locale: uitext.EN,
			},
		},
		{
			name: "transfer merges unread rows per store and Taipei day", typ: "transfer_succeeded_seller", locale: uitext.ZhTW,
			params: `{"store_id":"00000000-0000-7000-800c-000000000007","transfer_id":"` + order + `","occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "款項已轉入收款帳戶", Body: "訂單款項已於 2026/11/23 12:30 轉入你的收款帳戶，明細請到「收入」查看。", DeepLink: "/seller-center/earnings",
				Presentation: model.PresentationPayout, AggregationKey: "transfer_succeeded_seller:transfer:00000000-0000-7000-800c-000000000007:20261123", Locale: uitext.ZhTW,
			},
		},
	}
	for _, tc := range cases {
		e, ok := Lookup(tc.typ)
		if !ok {
			t.Fatalf("%s：沒有型別 %s", tc.name, tc.typ)
		}
		got, err := e.Render(tc.locale, []byte(tc.params))
		if err != nil {
			t.Errorf("%s：%v", tc.name, err)
			continue
		}
		if got.Title != tc.want.Title || got.Body != tc.want.Body || got.DeepLink != tc.want.DeepLink || got.Presentation != tc.want.Presentation ||
			got.StateHint != tc.want.StateHint || got.AggregationKey != tc.want.AggregationKey || got.Locale != tc.want.Locale {
			t.Errorf("%s：\n got %+v\nwant %+v", tc.name, got, tc.want)
		}
	}
}

func TestOrderTypesIdempotencyKeysFollowTheCatalog(t *testing.T) {
	const checkout = "0190a000-0000-7000-8000-0000000000e1"
	const order = "0190a000-0000-7000-8000-0000000000c2"
	const suspension = "0190a000-0000-7000-8000-0000000000c1"
	for _, tc := range []struct{ typ, params, want string }{
		{"order_paid_buyer", `{"buyer_id":"00000000-0000-7000-800b-000000000009","checkout_id":"` + checkout + `","order_id":"` + order + `","order_nos":["A","B"],"occurred_at":"2026-11-23T04:30:00Z"}`, "order_paid_buyer:checkout/" + checkout},
		{"order_paid_buyer", `{"buyer_id":"00000000-0000-7000-800b-000000000009","order_id":"` + order + `","order_nos":["A"],"occurred_at":"2026-11-23T04:30:00Z"}`, "order_paid_buyer:order/" + order},
		{"order_payment_timeout_buyer", `{"buyer_id":"00000000-0000-7000-800b-000000000009","checkout_id":"` + checkout + `","order_id":"` + order + `","order_nos":["A"],"occurred_at":"2026-11-23T04:30:00Z"}`, "order_payment_timeout_buyer:checkout/" + checkout},
		{"order_payment_timeout_buyer", `{"buyer_id":"00000000-0000-7000-800b-000000000009","order_id":"` + order + `","order_nos":["A"],"occurred_at":"2026-11-23T04:30:00Z"}`, "order_payment_timeout_buyer:order/" + order},
		{"order_store_suspended_buyer", `{"buyer_id":"00000000-0000-7000-800b-000000000009","suspension_event_id":"` + suspension + `","occurred_at":"2026-11-23T04:30:00Z"}`, "order_store_suspended_buyer:" + suspension + "/00000000-0000-7000-800b-000000000009"},
		{"order_store_suspended_buyer", `{"buyer_id":"00000000-0000-7000-800b-00000000000a","suspension_event_id":"` + suspension + `","occurred_at":"2026-11-23T04:30:00Z"}`, "order_store_suspended_buyer:" + suspension + "/00000000-0000-7000-800b-00000000000a"},
		{"order_store_closed_buyer", `{"buyer_id":"00000000-0000-7000-800b-000000000009","order_id":"` + order + `","order_no":"A","refunded":true,"occurred_at":"2026-11-23T04:30:00Z"}`, "order_store_closed_buyer:" + order},
		{"order_new_seller", `{"store_id":"00000000-0000-7000-800c-000000000007","order_id":"` + order + `","order_no":"A","occurred_at":"2026-11-23T04:30:00Z"}`, "order_new_seller:" + order},
		{"order_shipped_buyer", `{"buyer_id":"00000000-0000-7000-800b-000000000009","order_id":"` + order + `","order_no":"A","carrier":"ECAN","tracking_no":"T","occurred_at":"2026-11-23T04:30:00Z"}`, "order_shipped_buyer:" + order},
		{"order_cancelled_by_delegate_seller", `{"store_id":"00000000-0000-7000-800c-000000000007","order_id":"` + order + `","order_no":"A","reason":"r","currency":"TWD","refund_amount":1,"occurred_at":"2026-11-23T04:30:00Z"}`, "order_cancelled_by_delegate_seller:" + order},
		{"order_handling_due_soon_seller", `{"store_id":"00000000-0000-7000-800c-000000000007","order_id":"` + order + `","order_no":"A","handling_due_at":"2026-11-24T04:30:00Z","occurred_at":"2026-11-23T04:30:00Z"}`, "order_handling_due_soon_seller:" + order},
		{"transfer_succeeded_seller", `{"store_id":"00000000-0000-7000-800c-000000000007","transfer_id":"` + order + `","occurred_at":"2026-11-23T04:30:00Z"}`, "transfer_succeeded_seller:" + order},
	} {
		e, _ := Lookup(tc.typ)
		got, err := e.IdempotencyKey([]byte(tc.params))
		if err != nil || got != tc.want {
			t.Errorf("%s 的冪等鍵 = %q（%v），要 %q", tc.typ, got, err, tc.want)
		}
	}
}

func TestOrderTypesAudienceCategoryAndChannelsFollowTheCatalog(t *testing.T) {
	inboxPushOnly := []model.Channel{model.ChannelInbox, model.ChannelPush}
	all3 := []model.Channel{model.ChannelInbox, model.ChannelPush, model.ChannelEmail}
	for _, tc := range []struct {
		typ      string
		audience model.Audience
		category model.PrefCategory
		channels []model.Channel
		aggreg   bool
	}{
		{"order_paid_buyer", model.AudienceBuyer, model.CategoryOrder, all3, false},
		{"order_payment_timeout_buyer", model.AudienceBuyer, model.CategoryOrder, inboxPushOnly, false},
		{"order_store_suspended_buyer", model.AudienceBuyer, model.CategoryOrder, all3, false},
		{"order_store_closed_buyer", model.AudienceBuyer, model.CategoryOrder, all3, false},
		{"order_handling_overdue_buyer", model.AudienceBuyer, model.CategoryOrder, all3, false},
		{"order_shipped_buyer", model.AudienceBuyer, model.CategoryOrder, all3, false},
		{"order_new_seller", model.AudienceStore, model.CategoryOrder, all3, true},
		{"order_handling_due_soon_seller", model.AudienceStore, model.CategoryOrder, inboxPushOnly, false},
		{"order_handling_overdue_seller", model.AudienceStore, model.CategoryOrder, all3, false},
		{"order_cancelled_by_buyer_seller", model.AudienceStore, model.CategoryOrder, inboxPushOnly, false},
		{"order_cancelled_by_seller_buyer", model.AudienceBuyer, model.CategoryOrder, all3, false},
		{"order_cancelled_by_delegate_seller", model.AudienceStore, model.CategoryOrder, all3, false},
		{"transfer_succeeded_seller", model.AudienceStore, model.CategoryPayout, all3, true},
	} {
		e, ok := Lookup(tc.typ)
		if !ok {
			t.Fatalf("沒有型別 %s", tc.typ)
		}
		s := e.Spec()
		if s.Audience() != tc.audience || s.Category != tc.category || !equalChannels(s.Channels, tc.channels) || s.Aggregatable != tc.aggreg {
			t.Errorf("%s：%+v", tc.typ, s)
		}
		if tc.category == model.CategoryOrder && model.Disableable(tc.audience, tc.category, model.ChannelEmail) {
			t.Errorf("%s：訂單分類的 email 必須不可關", tc.typ)
		}
	}
}

func equalChannels(a, b []model.Channel) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
