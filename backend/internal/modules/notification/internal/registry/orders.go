package registry

import (
	"context"
	"net/url"
	"strconv"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const (
	buyerOrdersPath  = "/account/orders"
	sellerOrdersPath = "/seller-center/orders"
)

type OrderGroupParams struct {
	BuyerID    int64      `json:"buyer_id"`
	CheckoutID *uuid.UUID `json:"checkout_id,omitempty"`
	OrderID    uuid.UUID  `json:"order_id"`
	OrderNos   []string   `json:"order_nos"`
	OccurredAt time.Time  `json:"occurred_at"`
}

type OrderStoreSuspendedParams struct {
	BuyerID           int64     `json:"buyer_id"`
	SuspensionEventID uuid.UUID `json:"suspension_event_id"`
	OccurredAt        time.Time `json:"occurred_at"`
}

type OrderStoreClosedParams struct {
	BuyerID    int64     `json:"buyer_id"`
	OrderID    uuid.UUID `json:"order_id"`
	OrderNo    string    `json:"order_no"`
	Refunded   bool      `json:"refunded"`
	OccurredAt time.Time `json:"occurred_at"`
}

type OrderShippedParams struct {
	BuyerID    int64            `json:"buyer_id"`
	OrderID    uuid.UUID        `json:"order_id"`
	OrderNo    string           `json:"order_no"`
	Carrier    ordering.Carrier `json:"carrier"`
	TrackingNo string           `json:"tracking_no"`
	OccurredAt time.Time        `json:"occurred_at"`
}

type OrderParams struct {
	BuyerID    int64     `json:"buyer_id,omitempty"`
	StoreID    int64     `json:"store_id,omitempty"`
	OrderID    uuid.UUID `json:"order_id"`
	OrderNo    string    `json:"order_no"`
	OccurredAt time.Time `json:"occurred_at"`
}

type OrderSellerCancelledParams struct {
	BuyerID      int64     `json:"buyer_id"`
	OrderID      uuid.UUID `json:"order_id"`
	OrderNo      string    `json:"order_no"`
	Reason       string    `json:"reason"`
	RefundAmount int64     `json:"refund_amount"`
	OccurredAt   time.Time `json:"occurred_at"`
}

type OrderDelegateCancelledParams struct {
	StoreID      int64     `json:"store_id"`
	OrderID      uuid.UUID `json:"order_id"`
	OrderNo      string    `json:"order_no"`
	Reason       string    `json:"reason"`
	Currency     string    `json:"currency"`
	RefundAmount int64     `json:"refund_amount"`
	OccurredAt   time.Time `json:"occurred_at"`
}

type OrderHandlingDueSoonParams struct {
	StoreID       int64     `json:"store_id"`
	OrderID       uuid.UUID `json:"order_id"`
	OrderNo       string    `json:"order_no"`
	HandlingDueAt time.Time `json:"handling_due_at"`
	OccurredAt    time.Time `json:"occurred_at"`
}

type TransferSucceededParams struct {
	StoreID    int64     `json:"store_id"`
	TransferID uuid.UUID `json:"transfer_id"`
	OccurredAt time.Time `json:"occurred_at"`
}

const (
	exampleOrderNo  = "O7K3M9Q2X4ZB"
	exampleOrderNo2 = "O8N4P1R5Y6WC"
)

var exampleCheckoutID = uuid.MustParse("0190a000-0000-7000-8000-0000000000e1")

var exampleDeadline = exampleAt.Add(72 * time.Hour)

var orderTypes = []Entry{
	orderPaidBuyer, orderPaymentTimeoutBuyer, orderStoreSuspendedBuyer, orderStoreClosedBuyer, orderHandlingOverdueBuyer, orderShippedBuyer,
	orderNewSeller, orderCancelledByBuyerSeller, orderCancelledBySellerBuyer, orderCancelledByDelegateSeller, orderHandlingDueSoonSeller, orderHandlingOverdueSeller, transferSucceededSeller,
}

func groupKey(checkoutID *uuid.UUID, orderID uuid.UUID) string {
	if checkoutID != nil {
		return "checkout/" + checkoutID.String()
	}
	return "order/" + orderID.String()
}

func buyerOrderLink(orderNos []string) string {
	if len(orderNos) == 1 {
		return buyerOrdersPath + "/" + url.PathEscape(orderNos[0])
	}
	return buyerOrdersPath
}

func sellerOrderLink(orderNo string) string {
	return sellerOrdersPath + "/" + url.PathEscape(orderNo)
}

func groupText(l uitext.Locale, orderNos []string, single func(uitext.Locale, string) uitext.Message, multiple func(uitext.Locale, int) uitext.Message) uitext.Message {
	if len(orderNos) == 1 {
		return single(l, orderNos[0])
	}
	return multiple(l, len(orderNos))
}

func orderGroupDefinition(name, source string, title func(uitext.Locale) uitext.Message, single func(uitext.Locale, string) uitext.Message, multiple func(uitext.Locale, int) uitext.Message) Definition[OrderGroupParams] {
	return Definition[OrderGroupParams]{
		Name:              name,
		Audiences:         []model.Audience{model.AudienceBuyer},
		Category:          model.CategoryOrder,
		Presentation:      model.PresentationOrder,
		StateHint:         model.StateHintOrder,
		Channels:          inboxPush,
		IdempotencySource: source,
		IdempotencyKey:    func(p OrderGroupParams) string { return groupKey(p.CheckoutID, p.OrderID) },
		OccurredAt:        func(p OrderGroupParams) time.Time { return p.OccurredAt },
		Expand: func(ctx context.Context, r Resolver, p OrderGroupParams) (*Expansion, error) {
			if len(p.OrderNos) == 0 {
				return nil, badParams("訂單通知沒有訂單號")
			}
			return BuyerRecipient(ctx, r, p.BuyerID)
		},
		Text: func(l uitext.Locale, p OrderGroupParams) (Content, error) {
			return Content{Title: title(l), Body: groupText(l, p.OrderNos, single, multiple)}, nil
		},
		DeepLink: func(p OrderGroupParams) string { return buyerOrderLink(p.OrderNos) },
		Example: OrderGroupParams{
			BuyerID: exampleBuyerID, CheckoutID: &exampleCheckoutID, OrderID: exampleObject, OrderNos: []string{exampleOrderNo, exampleOrderNo2}, OccurredAt: exampleAt,
		},
	}
}

var orderPaidBuyer = Define(func() Definition[OrderGroupParams] {
	d := orderGroupDefinition("order_paid_buyer", "ordering.CheckoutPaid.CheckoutID（沒有結帳群組的訂單用 OrderPaid.OrderID）",
		text.OrderPaidBuyerTitle,
		func(l uitext.Locale, no string) uitext.Message {
			return text.OrderPaidBuyerBodySingle(l, text.OrderPaidBuyerBodySingleArgs{OrderNo: no})
		},
		func(l uitext.Locale, n int) uitext.Message {
			return text.OrderPaidBuyerBodyMultiple(l, text.OrderPaidBuyerBodyMultipleArgs{Count: n})
		})
	d.Channels = inboxPushEmail
	return d
}())

var orderPaymentTimeoutBuyer = Define(orderGroupDefinition("order_payment_timeout_buyer", "ordering.OrderCancelled.CheckoutID（沒有結帳群組的訂單用 OrderID）",
	text.OrderPaymentTimeoutBuyerTitle,
	func(l uitext.Locale, no string) uitext.Message {
		return text.OrderPaymentTimeoutBuyerBodySingle(l, text.OrderPaymentTimeoutBuyerBodySingleArgs{OrderNo: no})
	},
	func(l uitext.Locale, n int) uitext.Message {
		return text.OrderPaymentTimeoutBuyerBodyMultiple(l, text.OrderPaymentTimeoutBuyerBodyMultipleArgs{Count: n})
	}))

var orderStoreSuspendedBuyer = Define(Definition[OrderStoreSuspendedParams]{
	Name:              "order_store_suspended_buyer",
	Audiences:         []model.Audience{model.AudienceBuyer},
	Category:          model.CategoryOrder,
	Presentation:      model.PresentationOrder,
	StateHint:         model.StateHintOrder,
	Channels:          inboxPushEmail,
	IdempotencySource: "seller.StoreSuspended.EventID 與買家",
	IdempotencyKey: func(p OrderStoreSuspendedParams) string {
		return p.SuspensionEventID.String() + "/" + strconv.FormatInt(p.BuyerID, 10)
	},
	OccurredAt: func(p OrderStoreSuspendedParams) time.Time { return p.OccurredAt },
	Expand: func(ctx context.Context, r Resolver, p OrderStoreSuspendedParams) (*Expansion, error) {
		return BuyerRecipient(ctx, r, p.BuyerID)
	},
	Text: func(l uitext.Locale, _ OrderStoreSuspendedParams) (Content, error) {
		return Content{Title: text.OrderStoreSuspendedBuyerTitle(l), Body: text.OrderStoreSuspendedBuyerBody(l)}, nil
	},
	DeepLink: func(OrderStoreSuspendedParams) string { return buyerOrdersPath },
	Example:  OrderStoreSuspendedParams{BuyerID: exampleBuyerID, SuspensionEventID: exampleEventID, OccurredAt: exampleAt},
})

var orderStoreClosedBuyer = Define(Definition[OrderStoreClosedParams]{
	Name:              "order_store_closed_buyer",
	Audiences:         []model.Audience{model.AudienceBuyer},
	Category:          model.CategoryOrder,
	Presentation:      model.PresentationOrder,
	StateHint:         model.StateHintOrder,
	Channels:          inboxPushEmail,
	IdempotencySource: "ordering.OrderCancelled.OrderID",
	IdempotencyKey:    func(p OrderStoreClosedParams) string { return p.OrderID.String() },
	OccurredAt:        func(p OrderStoreClosedParams) time.Time { return p.OccurredAt },
	Expand: func(ctx context.Context, r Resolver, p OrderStoreClosedParams) (*Expansion, error) {
		return BuyerRecipient(ctx, r, p.BuyerID)
	},
	Text: func(l uitext.Locale, p OrderStoreClosedParams) (Content, error) {
		body := text.OrderStoreClosedBuyerUnpaid(l, text.OrderStoreClosedBuyerUnpaidArgs{OrderNo: p.OrderNo})
		if p.Refunded {
			body = text.OrderStoreClosedBuyerPaid(l, text.OrderStoreClosedBuyerPaidArgs{OrderNo: p.OrderNo})
		}
		return Content{Title: text.OrderStoreClosedBuyerTitle(l), Body: body}, nil
	},
	DeepLink: func(p OrderStoreClosedParams) string { return buyerOrderLink([]string{p.OrderNo}) },
	Example:  OrderStoreClosedParams{BuyerID: exampleBuyerID, OrderID: exampleObject, OrderNo: exampleOrderNo, Refunded: true, OccurredAt: exampleAt},
})

var orderHandlingOverdueBuyer = Define(Definition[OrderParams]{
	Name:              "order_handling_overdue_buyer",
	Audiences:         []model.Audience{model.AudienceBuyer},
	Category:          model.CategoryOrder,
	Presentation:      model.PresentationRefund,
	StateHint:         model.StateHintOrder,
	Channels:          inboxPushEmail,
	IdempotencySource: "ordering.OrderCancelled.OrderID",
	IdempotencyKey:    func(p OrderParams) string { return p.OrderID.String() },
	OccurredAt:        func(p OrderParams) time.Time { return p.OccurredAt },
	Expand: func(ctx context.Context, r Resolver, p OrderParams) (*Expansion, error) {
		return BuyerRecipient(ctx, r, p.BuyerID)
	},
	Text: func(l uitext.Locale, p OrderParams) (Content, error) {
		return Content{Title: text.OrderHandlingOverdueBuyerTitle(l), Body: text.OrderHandlingOverdueBuyerBody(l, text.OrderHandlingOverdueBuyerBodyArgs{OrderNo: p.OrderNo})}, nil
	},
	DeepLink: func(p OrderParams) string { return buyerOrderLink([]string{p.OrderNo}) },
	Example:  OrderParams{BuyerID: exampleBuyerID, OrderID: exampleObject, OrderNo: exampleOrderNo, OccurredAt: exampleAt},
})

func carrierLabel(l uitext.Locale, code string) (uitext.Message, bool) {
	used := uitext.ZhTW
	if l == uitext.EN {
		used = uitext.EN
	}
	label, ok := uitext.For(used).OrderingCarrier(code)
	return uitext.Message{Text: label, Locale: used}, ok
}

var orderShippedBuyer = Define(Definition[OrderShippedParams]{
	Name:              "order_shipped_buyer",
	Audiences:         []model.Audience{model.AudienceBuyer},
	Category:          model.CategoryOrder,
	Presentation:      model.PresentationOrder,
	StateHint:         model.StateHintOrder,
	Channels:          inboxPushEmail,
	IdempotencySource: "ordering.OrderShipped.OrderID",
	IdempotencyKey:    func(p OrderShippedParams) string { return p.OrderID.String() },
	OccurredAt:        func(p OrderShippedParams) time.Time { return p.OccurredAt },
	Expand: func(ctx context.Context, r Resolver, p OrderShippedParams) (*Expansion, error) {
		return BuyerRecipient(ctx, r, p.BuyerID)
	},
	Text: func(l uitext.Locale, p OrderShippedParams) (Content, error) {
		title := text.OrderShippedBuyerTitle(l)
		if p.Carrier != ordering.CarrierOther {
			label, ok := carrierLabel(l, string(p.Carrier))
			if !ok {
				return Content{}, badParams("承運商代碼 %q 沒有顯示文字", p.Carrier)
			}
			return Content{Title: title, Body: text.OrderShippedBuyerBodyCarrier(l, text.OrderShippedBuyerBodyCarrierArgs{OrderNo: p.OrderNo, Carrier: label.Text, TrackingNo: p.TrackingNo})}, nil
		}
		return Content{Title: title, Body: text.OrderShippedBuyerBodyOther(l, text.OrderShippedBuyerBodyOtherArgs{OrderNo: p.OrderNo, TrackingNo: p.TrackingNo})}, nil
	},
	DeepLink: func(p OrderShippedParams) string { return buyerOrderLink([]string{p.OrderNo}) },
	Example: OrderShippedParams{
		BuyerID: exampleBuyerID, OrderID: exampleObject, OrderNo: exampleOrderNo, Carrier: ordering.CarrierBlackCat, TrackingNo: "TRK0123456789", OccurredAt: exampleAt,
	},
})

func storeOrderDefinition(name, source string, presentation model.Presentation, channels []model.Channel) Definition[OrderParams] {
	return Definition[OrderParams]{
		Name:              name,
		Audiences:         []model.Audience{model.AudienceStore},
		Category:          model.CategoryOrder,
		Presentation:      presentation,
		StateHint:         model.StateHintOrder,
		Channels:          channels,
		IdempotencySource: source,
		IdempotencyKey:    func(p OrderParams) string { return p.OrderID.String() },
		OccurredAt:        func(p OrderParams) time.Time { return p.OccurredAt },
		Expand: func(ctx context.Context, r Resolver, p OrderParams) (*Expansion, error) {
			return StoreRecipient(ctx, r, p.StoreID)
		},
		DeepLink: func(p OrderParams) string { return sellerOrderLink(p.OrderNo) },
		Example:  OrderParams{StoreID: exampleStoreID, OrderID: exampleObject, OrderNo: exampleOrderNo, OccurredAt: exampleAt},
	}
}

var orderNewSeller = Define(func() Definition[OrderParams] {
	d := storeOrderDefinition("order_new_seller", "ordering.OrderPaid.OrderID（0 元成立用 OrderPlaced.OrderID）", model.PresentationOrder, inboxPushEmail)
	d.Aggregatable = true
	d.AggregationKey = func(p OrderParams) string { return "new_order:" + strconv.FormatInt(p.StoreID, 10) }
	d.Text = func(l uitext.Locale, p OrderParams) (Content, error) {
		return Content{Title: text.OrderNewSellerTitle(l), Body: text.OrderNewSellerBody(l, text.OrderNewSellerBodyArgs{OrderNo: p.OrderNo})}, nil
	}
	return d
}())

var orderHandlingOverdueSeller = Define(func() Definition[OrderParams] {
	d := storeOrderDefinition("order_handling_overdue_seller", "ordering.OrderCancelled.OrderID", model.PresentationOrder, inboxPushEmail)
	d.Text = func(l uitext.Locale, p OrderParams) (Content, error) {
		return Content{Title: text.OrderHandlingOverdueSellerTitle(l), Body: text.OrderHandlingOverdueSellerBody(l, text.OrderHandlingOverdueSellerBodyArgs{OrderNo: p.OrderNo})}, nil
	}
	return d
}())

var orderCancelledByBuyerSeller = Define(func() Definition[OrderParams] {
	d := storeOrderDefinition("order_cancelled_by_buyer_seller", "ordering.OrderCancelled.OrderID", model.PresentationOrder, inboxPush)
	d.Text = func(l uitext.Locale, p OrderParams) (Content, error) {
		return Content{Title: text.OrderCancelledByBuyerSellerTitle(l), Body: text.OrderCancelledByBuyerSellerBody(l, text.OrderCancelledByBuyerSellerBodyArgs{OrderNo: p.OrderNo})}, nil
	}
	return d
}())

var orderCancelledBySellerBuyer = Define(Definition[OrderSellerCancelledParams]{
	Name:              "order_cancelled_by_seller_buyer",
	Audiences:         []model.Audience{model.AudienceBuyer},
	Category:          model.CategoryOrder,
	Presentation:      model.PresentationRefund,
	StateHint:         model.StateHintOrder,
	Channels:          inboxPushEmail,
	IdempotencySource: "ordering.OrderCancelled.OrderID",
	IdempotencyKey:    func(p OrderSellerCancelledParams) string { return p.OrderID.String() },
	OccurredAt:        func(p OrderSellerCancelledParams) time.Time { return p.OccurredAt },
	Expand: func(ctx context.Context, r Resolver, p OrderSellerCancelledParams) (*Expansion, error) {
		return BuyerRecipient(ctx, r, p.BuyerID)
	},
	Text: func(l uitext.Locale, p OrderSellerCancelledParams) (Content, error) {
		body := text.OrderCancelledBySellerBuyerNoRefundBody(l, text.OrderCancelledBySellerBuyerNoRefundBodyArgs{OrderNo: p.OrderNo, Reason: p.Reason})
		if p.RefundAmount > 0 {
			body = text.OrderCancelledBySellerBuyerBody(l, text.OrderCancelledBySellerBuyerBodyArgs{OrderNo: p.OrderNo, Reason: p.Reason})
		}
		return Content{Title: text.OrderCancelledBySellerBuyerTitle(l), Body: body}, nil
	},
	DeepLink: func(p OrderSellerCancelledParams) string { return buyerOrderLink([]string{p.OrderNo}) },
	Example:  OrderSellerCancelledParams{BuyerID: exampleBuyerID, OrderID: exampleObject, OrderNo: exampleOrderNo, Reason: "Out of stock", RefundAmount: 660, OccurredAt: exampleAt},
})

var orderCancelledByDelegateSeller = Define(Definition[OrderDelegateCancelledParams]{
	Name:              "order_cancelled_by_delegate_seller",
	Audiences:         []model.Audience{model.AudienceStore},
	Category:          model.CategoryOrder,
	Presentation:      model.PresentationRefund,
	StateHint:         model.StateHintOrder,
	Channels:          inboxPushEmail,
	IdempotencySource: "ordering.OrderCancelled.OrderID",
	IdempotencyKey:    func(p OrderDelegateCancelledParams) string { return p.OrderID.String() },
	OccurredAt:        func(p OrderDelegateCancelledParams) time.Time { return p.OccurredAt },
	Expand: func(ctx context.Context, r Resolver, p OrderDelegateCancelledParams) (*Expansion, error) {
		return StoreRecipient(ctx, r, p.StoreID)
	},
	Text: func(l uitext.Locale, p OrderDelegateCancelledParams) (Content, error) {
		body := text.OrderCancelledByDelegateSellerNoRefundBody(l, text.OrderCancelledByDelegateSellerNoRefundBodyArgs{OrderNo: p.OrderNo, Reason: p.Reason})
		if p.RefundAmount > 0 {
			amount, err := formatAmount(p.Currency, p.RefundAmount)
			if err != nil {
				return Content{}, err
			}
			body = text.OrderCancelledByDelegateSellerBody(l, text.OrderCancelledByDelegateSellerBodyArgs{OrderNo: p.OrderNo, Amount: amount, Reason: p.Reason})
		}
		return Content{Title: text.OrderCancelledByDelegateSellerTitle(l), Body: body}, nil
	},
	DeepLink: func(p OrderDelegateCancelledParams) string { return sellerOrderLink(p.OrderNo) },
	Example:  OrderDelegateCancelledParams{StoreID: exampleStoreID, OrderID: exampleObject, OrderNo: exampleOrderNo, Reason: "Out of stock", Currency: "TWD", RefundAmount: 1660, OccurredAt: exampleAt},
})

var orderHandlingDueSoonSeller = Define(Definition[OrderHandlingDueSoonParams]{
	Name:              "order_handling_due_soon_seller",
	Audiences:         []model.Audience{model.AudienceStore},
	Category:          model.CategoryOrder,
	Presentation:      model.PresentationOrder,
	StateHint:         model.StateHintOrder,
	Channels:          inboxPush,
	IdempotencySource: "ordering.OrderHandlingDueSoon.OrderID",
	IdempotencyKey:    func(p OrderHandlingDueSoonParams) string { return p.OrderID.String() },
	OccurredAt:        func(p OrderHandlingDueSoonParams) time.Time { return p.OccurredAt },
	Expand: func(ctx context.Context, r Resolver, p OrderHandlingDueSoonParams) (*Expansion, error) {
		return StoreRecipient(ctx, r, p.StoreID)
	},
	Text: func(l uitext.Locale, p OrderHandlingDueSoonParams) (Content, error) {
		return Content{Title: text.OrderHandlingDueSoonSellerTitle(l), Body: text.OrderHandlingDueSoonSellerBody(l, text.OrderHandlingDueSoonSellerBodyArgs{OrderNo: p.OrderNo, Deadline: messageTime(l, p.HandlingDueAt)})}, nil
	},
	DeepLink: func(p OrderHandlingDueSoonParams) string { return sellerOrderLink(p.OrderNo) },
	Example: OrderHandlingDueSoonParams{
		StoreID: exampleStoreID, OrderID: exampleObject, OrderNo: exampleOrderNo, HandlingDueAt: exampleAt.Add(24 * time.Hour), OccurredAt: exampleAt,
	},
})

var transferSucceededSeller = Define(Definition[TransferSucceededParams]{
	Name:              "transfer_succeeded_seller",
	Audiences:         []model.Audience{model.AudienceStore},
	Category:          model.CategoryPayout,
	Presentation:      model.PresentationPayout,
	Channels:          inboxPushEmail,
	IdempotencySource: "payment.TransferSucceeded.TransferID",
	IdempotencyKey:    func(p TransferSucceededParams) string { return p.TransferID.String() },
	OccurredAt:        func(p TransferSucceededParams) time.Time { return p.OccurredAt },
	Aggregatable:      true,
	AggregationKey: func(p TransferSucceededParams) string {
		return "transfer:" + strconv.FormatInt(p.StoreID, 10) + ":" + twtime.Midnight(p.OccurredAt).Format("20060102")
	},
	Expand: func(ctx context.Context, r Resolver, p TransferSucceededParams) (*Expansion, error) {
		return StoreRecipient(ctx, r, p.StoreID)
	},
	Text: func(l uitext.Locale, p TransferSucceededParams) (Content, error) {
		return Content{Title: text.TransferSucceededSellerTitle(l), Body: text.TransferSucceededSellerBody(l, text.TransferSucceededSellerBodyArgs{Time: messageTime(l, p.OccurredAt)})}, nil
	},
	DeepLink: func(TransferSucceededParams) string { return sellerWalletPath },
	Example:  TransferSucceededParams{StoreID: exampleStoreID, TransferID: exampleObject, OccurredAt: exampleAt},
})
