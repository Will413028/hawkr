package registry

import (
	"errors"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const (
	afterSaleObject = "0190a000-0000-7000-8000-0000000000a5"
	afterSaleOrder  = "0190a000-0000-7000-8000-0000000000c2"
)

func afterSaleJSON(recipient, extra string) []byte {
	s := `{` + recipient + `,"after_sale_id":"` + afterSaleObject + `","order_id":"` + afterSaleOrder + `","order_no":"A1","occurred_at":"2026-11-23T04:30:00Z"`
	if extra != "" {
		s += "," + extra
	}
	return []byte(s + `}`)
}

func TestAfterSaleTypesGoldenRendering(t *testing.T) {
	const buyer = `"buyer_id":"00000000-0000-7000-800b-000000000009"`
	const seller = `"store_id":"00000000-0000-7000-800c-000000000007"`
	const money = `"currency":"TWD","amount":1234567`
	const due = `"due_at":"2026-11-26T04:30:00Z"`
	for _, tc := range []struct {
		typ, recipient, extra string
		locale                uitext.Locale
		title, body           string
	}{
		{"return_requested_seller", seller, due, uitext.ZhTW, "買家申請退貨", "訂單 A1 的買家申請退貨，請在 2026/11/26 12:30 前回覆，逾期系統會自動處理。"},
		{"not_received_reported_seller", seller, due, uitext.ZhTW, "買家回報未收到包裹", "訂單 A1 的買家回報未收到包裹，請在 2026/11/26 12:30 前回覆，逾期系統會同意並全額退款。"},
		{"after_sale_withdrawn_seller", seller, `"kind":"RETURN"`, uitext.ZhTW, "售後申請已撤回", "訂單 A1 的買家撤回了退貨申請。"},
		{"after_sale_withdrawn_seller", seller, `"kind":"NOT_RECEIVED"`, uitext.EN, "Request withdrawn", "The buyer withdrew the missing parcel report for order A1."},
		{"after_sale_withdrawn_seller", seller, `"kind":"NOT_RECEIVED","auto":true`, uitext.ZhTW, "售後申請已撤回", "訂單 A1 的買家已確認收到包裹，未收到回報已自動撤回。"},
		{"return_shipped_seller", seller, due, uitext.ZhTW, "買家已寄回商品", "訂單 A1 的退貨已寄出，請在 2026/11/26 12:30 前確認收貨，逾期系統會視為收到並全額退款。"},
		{"return_auto_approved_seller", seller, due + `,"auto":true`, uitext.ZhTW, "退貨申請已自動同意", "訂單 A1 的退貨申請超過回覆期限，系統已同意，寄回運費由買家負擔，買家會寄到你的店家地址，寄回期限是 2026/11/26 12:30。"},
		{"return_auto_refunded_seller", seller, money + `,"auto":true`, uitext.ZhTW, "退貨已自動退款", "訂單 A1 的退貨申請超過回覆期限，系統已免寄回全額退款 NT$1,234,567。"},
		{"return_auto_refunded_seller", seller, money + `,"auto":true,"shipped_back":true`, uitext.ZhTW, "退貨已自動退款", "訂單 A1 的退貨超過確認收貨期限，系統已視為收到並全額退款 NT$1,234,567。"},
		{"return_lapsed_seller", seller, `"auto":true`, uitext.ZhTW, "退貨申請已結案", "訂單 A1 超過寄回期限仍未寄回，系統已將退貨申請結案。"},
		{"not_received_auto_approved_seller", seller, money + `,"auto":true`, uitext.ZhTW, "未收到回報已自動同意", "訂單 A1 的未收到回報超過回覆期限，系統已同意並全額退款 NT$1,234,567。"},
		{"return_approved_buyer", buyer, due, uitext.ZhTW, "退貨申請已同意", "賣家同意了訂單 A1 的退貨申請，請在 2026/11/26 12:30 前寄回商品。"},
		{"return_approved_buyer", buyer, due + `,"has_return_label":true`, uitext.ZhTW, "退貨申請已同意", "賣家同意了訂單 A1 的退貨申請並附上退貨單，請下載退貨單，在 2026/11/26 12:30 前寄回商品。"},
		{"return_approved_buyer", buyer, due + `,"has_return_label":true`, uitext.EN, "Return approved", "The seller approved your return request for order A1 and attached a return label. Download the label and send the item back by 2026/11/26 12:30."},
		{"return_approved_buyer", buyer, due + `,"auto":true`, uitext.ZhTW, "退貨申請已同意", "賣家未在期限內回覆，系統已同意訂單 A1 的退貨申請，寄回運費由你負擔，請在 2026/11/26 12:30 前寄回商品。"},
		{"return_rejected_buyer", buyer, `"reason":"已使用"`, uitext.ZhTW, "退貨申請被拒絕", "賣家拒絕了訂單 A1 的退貨申請。拒絕原因：已使用"},
		{"return_refunded_buyer", buyer, money + `,"shipped_back":true`, uitext.ZhTW, "退貨退款", "賣家已確認收到訂單 A1 的退貨，退款金額 NT$1,234,567。"},
		{"return_refunded_buyer", buyer, money + `,"shipped_back":true,"reason":"外盒破損"`, uitext.ZhTW, "退貨退款", "賣家已確認收到訂單 A1 的退貨，扣款後退款金額 NT$1,234,567。扣款原因：外盒破損"},
		{"return_refunded_buyer", buyer, money, uitext.ZhTW, "退貨退款", "賣家同意訂單 A1 免寄回直接退款，退款金額 NT$1,234,567。"},
		{"return_refunded_buyer", buyer, money + `,"auto":true,"shipped_back":true`, uitext.ZhTW, "退貨退款", "賣家未在期限內確認收貨，系統已就訂單 A1 的退貨全額退款 NT$1,234,567。"},
		{"return_refunded_buyer", buyer, money + `,"auto":true`, uitext.ZhTW, "退貨退款", "賣家未在期限內回覆，訂單 A1 不需寄回，系統已全額退款 NT$1,234,567。"},
		{"return_lapsed_buyer", buyer, `"auto":true`, uitext.ZhTW, "退貨申請已結案", "訂單 A1 超過寄回期限仍未寄回，系統已將退貨申請結案。"},
		{"return_confirmation_delayed_buyer", buyer, due, uitext.ZhTW, "賣家延長確認收貨", "賣家表示尚未收到訂單 A1 的退貨，確認期限延長至 2026/11/26 12:30。"},
		{"not_received_approved_buyer", buyer, money, uitext.ZhTW, "未收到回報已同意", "賣家同意了訂單 A1 的未收到回報，退款金額 NT$1,234,567。"},
		{"not_received_approved_buyer", buyer, money + `,"auto":true`, uitext.EN, "Missing parcel report approved", "The seller did not respond in time, so your missing parcel report for order A1 was approved automatically. Refund amount: NT$1,234,567."},
		{"not_received_rejected_buyer", buyer, `"reason":"已簽收"`, uitext.ZhTW, "未收到回報被拒絕", "賣家拒絕了訂單 A1 的未收到回報。拒絕原因：已簽收"},
		{"seller_refund_buyer", buyer, money + `,"reason":"瑕疵"`, uitext.ZhTW, "賣家主動退款", "賣家就訂單 A1 退款 NT$1,234,567。退款原因：瑕疵"},
		{"order_refunded_by_delegate_seller", seller, money + `,"reason":"少寄一件"`, uitext.ZhTW, "平台人員已替你退款給買家", "平台人員以你的店家名義為訂單 A1 退款 NT$1,234,567 給買家。原因：少寄一件"},
		{"order_refunded_by_delegate_seller", seller, money + `,"reason":"少寄一件"`, uitext.EN, "Platform staff issued a refund for you", "Platform staff refunded NT$1,234,567 to the buyer of order A1 in your store's name. Reason: 少寄一件"},
	} {
		e, ok := Lookup(tc.typ)
		if !ok {
			t.Fatalf("沒有型別 %s", tc.typ)
		}
		got, err := e.Render(tc.locale, afterSaleJSON(tc.recipient, tc.extra))
		if err != nil {
			t.Errorf("%s %s：%v", tc.typ, tc.extra, err)
			continue
		}
		link := "/account/orders/A1"
		if tc.recipient == seller {
			link = "/seller-center/orders/A1"
		}
		if tc.locale == uitext.EN {
			link = "/en" + link
		}
		if got.Title != tc.title || got.Body != tc.body || got.DeepLink != link ||
			got.Presentation != model.PresentationRefund || got.StateHint != model.StateHintAfterSale {
			t.Errorf("%s %s：%+v", tc.typ, tc.extra, got)
		}
	}
}

func TestAfterSaleTypesFollowTheCatalog(t *testing.T) {
	all3 := []model.Channel{model.ChannelInbox, model.ChannelPush, model.ChannelEmail}
	inboxPushOnly := []model.Channel{model.ChannelInbox, model.ChannelPush}
	quiet := map[string]bool{"after_sale_withdrawn_seller": true, "return_shipped_seller": true, "return_confirmation_delayed_buyer": true}
	for _, e := range aftersaleTypes {
		s := e.Spec()
		audience := model.AudienceBuyer
		if strings.HasSuffix(s.Name, "_seller") {
			audience = model.AudienceStore
		}
		want := all3
		if quiet[s.Name] {
			want = inboxPushOnly
		}
		if s.Audience() != audience || s.Category != model.CategoryAftersales || !equalChannels(s.Channels, want) || s.Aggregatable {
			t.Errorf("%s：%+v", s.Name, s)
		}
		raw, _, _ := e.ExampleParams()
		key, err := e.IdempotencyKey(raw)
		if err != nil || key != s.Name+":"+exampleObject.String() {
			t.Errorf("%s 的冪等鍵 = %q（%v）", s.Name, key, err)
		}
	}
}

func TestAfterSaleTextRejectsAnAmountItCannotShow(t *testing.T) {
	e, _ := Lookup("seller_refund_buyer")
	_, err := e.Render(uitext.ZhTW, afterSaleJSON(`"buyer_id":"00000000-0000-7000-800b-000000000009"`, `"currency":"XXX","amount":100,"reason":"x"`))
	if !errors.Is(err, ErrBadParams) {
		t.Fatalf("未知幣別的金額沒有顯示格式，應回 ErrBadParams：%v", err)
	}
}
