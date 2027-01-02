package registry

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/money"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type AfterSaleParams struct {
	BuyerID     ids.BuyerID            `json:"buyer_id,omitzero"`
	StoreID     ids.StoreID            `json:"store_id,omitzero"`
	AfterSaleID uuid.UUID              `json:"after_sale_id"`
	OrderID     ids.OrderID            `json:"order_id"`
	OrderNo     string                 `json:"order_no"`
	Kind        ordering.AfterSaleType `json:"kind,omitempty"`
	Currency    string                 `json:"currency,omitempty"`
	Amount      int64                  `json:"amount,omitempty"`
	Reason      string                 `json:"reason,omitempty"`
	DueAt       *time.Time             `json:"due_at,omitempty"`
	Auto        bool                   `json:"auto,omitempty"`
	ShippedBack bool                   `json:"shipped_back,omitempty"`
	HasLabel    bool                   `json:"has_return_label,omitempty"`
	OccurredAt  time.Time              `json:"occurred_at"`
}

var aftersaleTypes = []Entry{
	returnRequestedSeller, notReceivedReportedSeller, afterSaleWithdrawnSeller, returnShippedSeller,
	returnAutoApprovedSeller, returnAutoRefundedSeller, returnLapsedSeller, notReceivedAutoApprovedSeller,
	returnApprovedBuyer, returnRejectedBuyer, returnRefundedBuyer, returnLapsedBuyer, returnConfirmationDelayedBuyer,
	notReceivedApprovedBuyer, notReceivedRejectedBuyer, sellerRefundBuyer, orderRefundedByDelegateSeller,
}

const exampleAmount = 1200

func formatAmount(currency string, minor int64) (string, error) {
	out, err := money.Format(currency, minor)
	if err != nil {
		return "", badParams("通知的金額 %q %d 無法顯示", currency, minor)
	}
	return out, nil
}

func deadlineText(l uitext.Locale, p AfterSaleParams) (string, error) {
	if p.DueAt == nil {
		return "", badParams("售後通知沒有期限")
	}
	return messageTime(l, *p.DueAt), nil
}

type afterSaleDefinition struct {
	name     string
	event    string
	audience model.Audience
	channels []model.Channel
	title    func(uitext.Locale) uitext.Message
	body     func(uitext.Locale, AfterSaleParams) (uitext.Message, error)
	example  AfterSaleParams
}

func defineAfterSale(a afterSaleDefinition) Entry {
	example := a.example
	example.AfterSaleID, example.OrderID, example.OrderNo, example.OccurredAt = exampleObject, exampleOrderID, exampleOrderNo, exampleAt
	link := sellerOrderLink
	if a.audience == model.AudienceBuyer {
		example.BuyerID = exampleBuyerID
		link = func(no string) string { return buyerOrderLink([]string{no}) }
	} else {
		example.StoreID = exampleStoreID
	}
	return Define(Definition[AfterSaleParams]{
		Name:              a.name,
		Audiences:         []model.Audience{a.audience},
		Category:          model.CategoryAftersales,
		Presentation:      model.PresentationRefund,
		StateHint:         model.StateHintAfterSale,
		Channels:          a.channels,
		IdempotencySource: a.event,
		IdempotencyKey:    func(p AfterSaleParams) string { return p.AfterSaleID.String() },
		OccurredAt:        func(p AfterSaleParams) time.Time { return p.OccurredAt },
		Expand: func(ctx context.Context, r Resolver, p AfterSaleParams) (*Expansion, error) {
			if a.audience == model.AudienceBuyer {
				return BuyerRecipient(ctx, r, p.BuyerID)
			}
			return StoreRecipient(ctx, r, p.StoreID)
		},
		Text: func(l uitext.Locale, p AfterSaleParams) (Content, error) {
			body, err := a.body(l, p)
			if err != nil {
				return Content{}, err
			}
			return Content{Title: a.title(l), Body: body}, nil
		},
		DeepLink: func(p AfterSaleParams) string { return link(p.OrderNo) },
		Example:  example,
	})
}

var returnRequestedSeller = defineAfterSale(afterSaleDefinition{
	name: "return_requested_seller", event: "ordering.ReturnRequestOpened.AfterSaleID",
	audience: model.AudienceStore, channels: inboxPushEmail, title: text.ReturnRequestedSellerTitle,
	body: func(l uitext.Locale, p AfterSaleParams) (uitext.Message, error) {
		deadline, err := deadlineText(l, p)
		return text.ReturnRequestedSellerBody(l, text.ReturnRequestedSellerBodyArgs{OrderNo: p.OrderNo, Deadline: deadline}), err
	},
	example: AfterSaleParams{DueAt: &exampleDeadline},
})

var notReceivedReportedSeller = defineAfterSale(afterSaleDefinition{
	name: "not_received_reported_seller", event: "ordering.NotReceivedOpened.AfterSaleID",
	audience: model.AudienceStore, channels: inboxPushEmail, title: text.NotReceivedReportedSellerTitle,
	body: func(l uitext.Locale, p AfterSaleParams) (uitext.Message, error) {
		deadline, err := deadlineText(l, p)
		return text.NotReceivedReportedSellerBody(l, text.NotReceivedReportedSellerBodyArgs{OrderNo: p.OrderNo, Deadline: deadline}), err
	},
	example: AfterSaleParams{DueAt: &exampleDeadline},
})

var afterSaleWithdrawnSeller = defineAfterSale(afterSaleDefinition{
	name: "after_sale_withdrawn_seller", event: "ordering.AfterSaleWithdrawn.AfterSaleID",
	audience: model.AudienceStore, channels: inboxPush, title: text.AfterSaleWithdrawnSellerTitle,
	body: func(l uitext.Locale, p AfterSaleParams) (uitext.Message, error) {
		switch p.Kind {
		case ordering.AfterSaleReturn:
			return text.AfterSaleWithdrawnSellerBodyReturn(l, text.AfterSaleWithdrawnSellerBodyReturnArgs{OrderNo: p.OrderNo}), nil
		case ordering.AfterSaleNotReceived:
			if p.Auto {
				return text.AfterSaleWithdrawnSellerBodyReceiptConfirmed(l, text.AfterSaleWithdrawnSellerBodyReceiptConfirmedArgs{OrderNo: p.OrderNo}), nil
			}
			return text.AfterSaleWithdrawnSellerBodyNotReceived(l, text.AfterSaleWithdrawnSellerBodyNotReceivedArgs{OrderNo: p.OrderNo}), nil
		}
		return uitext.Message{}, badParams("不認得的售後類型 %q", p.Kind)
	},
	example: AfterSaleParams{Kind: ordering.AfterSaleReturn},
})

var returnShippedSeller = defineAfterSale(afterSaleDefinition{
	name: "return_shipped_seller", event: "ordering.ReturnShipped.AfterSaleID",
	audience: model.AudienceStore, channels: inboxPush, title: text.ReturnShippedSellerTitle,
	body: func(l uitext.Locale, p AfterSaleParams) (uitext.Message, error) {
		deadline, err := deadlineText(l, p)
		return text.ReturnShippedSellerBody(l, text.ReturnShippedSellerBodyArgs{OrderNo: p.OrderNo, Deadline: deadline}), err
	},
	example: AfterSaleParams{DueAt: &exampleDeadline},
})

var returnAutoApprovedSeller = defineAfterSale(afterSaleDefinition{
	name: "return_auto_approved_seller", event: "ordering.ReturnRequestApproved.AfterSaleID（期限自動同意）",
	audience: model.AudienceStore, channels: inboxPushEmail, title: text.ReturnAutoApprovedSellerTitle,
	body: func(l uitext.Locale, p AfterSaleParams) (uitext.Message, error) {
		deadline, err := deadlineText(l, p)
		return text.ReturnAutoApprovedSellerBody(l, text.ReturnAutoApprovedSellerBodyArgs{OrderNo: p.OrderNo, Deadline: deadline}), err
	},
	example: AfterSaleParams{DueAt: &exampleDeadline, Auto: true},
})

var returnAutoRefundedSeller = defineAfterSale(afterSaleDefinition{
	name: "return_auto_refunded_seller", event: "ordering.ReturnReceiptConfirmed.AfterSaleID（期限自動退款）",
	audience: model.AudienceStore, channels: inboxPushEmail, title: text.ReturnAutoRefundedSellerTitle,
	body: func(l uitext.Locale, p AfterSaleParams) (uitext.Message, error) {
		amount, err := formatAmount(p.Currency, p.Amount)
		if p.ShippedBack {
			return text.ReturnAutoRefundedSellerBodyUnconfirmed(l, text.ReturnAutoRefundedSellerBodyUnconfirmedArgs{OrderNo: p.OrderNo, Amount: amount}), err
		}
		return text.ReturnAutoRefundedSellerBodyWithoutReturn(l, text.ReturnAutoRefundedSellerBodyWithoutReturnArgs{OrderNo: p.OrderNo, Amount: amount}), err
	},
	example: AfterSaleParams{Currency: "TWD", Amount: exampleAmount, Auto: true, ShippedBack: true},
})

var returnLapsedSeller = defineAfterSale(afterSaleDefinition{
	name: "return_lapsed_seller", event: "ordering.ReturnRequestLapsed.AfterSaleID",
	audience: model.AudienceStore, channels: inboxPushEmail, title: text.ReturnLapsedSellerTitle,
	body: func(l uitext.Locale, p AfterSaleParams) (uitext.Message, error) {
		return text.ReturnLapsedSellerBody(l, text.ReturnLapsedSellerBodyArgs{OrderNo: p.OrderNo}), nil
	},
	example: AfterSaleParams{Auto: true},
})

var notReceivedAutoApprovedSeller = defineAfterSale(afterSaleDefinition{
	name: "not_received_auto_approved_seller", event: "ordering.NotReceivedReportApproved.AfterSaleID（期限自動同意）",
	audience: model.AudienceStore, channels: inboxPushEmail, title: text.NotReceivedAutoApprovedSellerTitle,
	body: func(l uitext.Locale, p AfterSaleParams) (uitext.Message, error) {
		amount, err := formatAmount(p.Currency, p.Amount)
		return text.NotReceivedAutoApprovedSellerBody(l, text.NotReceivedAutoApprovedSellerBodyArgs{OrderNo: p.OrderNo, Amount: amount}), err
	},
	example: AfterSaleParams{Currency: "TWD", Amount: exampleAmount, Auto: true},
})

var returnApprovedBuyer = defineAfterSale(afterSaleDefinition{
	name: "return_approved_buyer", event: "ordering.ReturnRequestApproved.AfterSaleID",
	audience: model.AudienceBuyer, channels: inboxPushEmail, title: text.ReturnApprovedBuyerTitle,
	body: func(l uitext.Locale, p AfterSaleParams) (uitext.Message, error) {
		deadline, err := deadlineText(l, p)
		if p.Auto {
			return text.ReturnApprovedBuyerBodyAuto(l, text.ReturnApprovedBuyerBodyAutoArgs{OrderNo: p.OrderNo, Deadline: deadline}), err
		}
		if p.HasLabel {
			return text.ReturnApprovedBuyerBodyWithLabel(l, text.ReturnApprovedBuyerBodyWithLabelArgs{OrderNo: p.OrderNo, Deadline: deadline}), err
		}
		return text.ReturnApprovedBuyerBody(l, text.ReturnApprovedBuyerBodyArgs{OrderNo: p.OrderNo, Deadline: deadline}), err
	},
	example: AfterSaleParams{DueAt: &exampleDeadline},
})

var returnRejectedBuyer = defineAfterSale(afterSaleDefinition{
	name: "return_rejected_buyer", event: "ordering.ReturnRequestRejected.AfterSaleID",
	audience: model.AudienceBuyer, channels: inboxPushEmail, title: text.ReturnRejectedBuyerTitle,
	body: func(l uitext.Locale, p AfterSaleParams) (uitext.Message, error) {
		return text.ReturnRejectedBuyerBody(l, text.ReturnRejectedBuyerBodyArgs{OrderNo: p.OrderNo, Reason: p.Reason}), nil
	},
	example: AfterSaleParams{Reason: "Item was used"},
})

var returnRefundedBuyer = defineAfterSale(afterSaleDefinition{
	name: "return_refunded_buyer", event: "ordering.ReturnReceiptConfirmed.AfterSaleID",
	audience: model.AudienceBuyer, channels: inboxPushEmail, title: text.ReturnRefundedBuyerTitle,
	body: func(l uitext.Locale, p AfterSaleParams) (uitext.Message, error) {
		amount, err := formatAmount(p.Currency, p.Amount)
		switch {
		case p.Auto && p.ShippedBack:
			return text.ReturnRefundedBuyerBodyAutoReceived(l, text.ReturnRefundedBuyerBodyAutoReceivedArgs{OrderNo: p.OrderNo, Amount: amount}), err
		case p.Auto:
			return text.ReturnRefundedBuyerBodyAutoWithoutReturn(l, text.ReturnRefundedBuyerBodyAutoWithoutReturnArgs{OrderNo: p.OrderNo, Amount: amount}), err
		case !p.ShippedBack:
			return text.ReturnRefundedBuyerBodyWithoutReturn(l, text.ReturnRefundedBuyerBodyWithoutReturnArgs{OrderNo: p.OrderNo, Amount: amount}), err
		case p.Reason != "":
			return text.ReturnRefundedBuyerBodyDeducted(l, text.ReturnRefundedBuyerBodyDeductedArgs{OrderNo: p.OrderNo, Amount: amount, Reason: p.Reason}), err
		}
		return text.ReturnRefundedBuyerBodyReceived(l, text.ReturnRefundedBuyerBodyReceivedArgs{OrderNo: p.OrderNo, Amount: amount}), err
	},
	example: AfterSaleParams{Currency: "TWD", Amount: exampleAmount, ShippedBack: true},
})

var returnLapsedBuyer = defineAfterSale(afterSaleDefinition{
	name: "return_lapsed_buyer", event: "ordering.ReturnRequestLapsed.AfterSaleID",
	audience: model.AudienceBuyer, channels: inboxPushEmail, title: text.ReturnLapsedBuyerTitle,
	body: func(l uitext.Locale, p AfterSaleParams) (uitext.Message, error) {
		return text.ReturnLapsedBuyerBody(l, text.ReturnLapsedBuyerBodyArgs{OrderNo: p.OrderNo}), nil
	},
	example: AfterSaleParams{Auto: true},
})

var returnConfirmationDelayedBuyer = defineAfterSale(afterSaleDefinition{
	name: "return_confirmation_delayed_buyer", event: "ordering.ReturnConfirmationDelayed.AfterSaleID",
	audience: model.AudienceBuyer, channels: inboxPush, title: text.ReturnConfirmationDelayedBuyerTitle,
	body: func(l uitext.Locale, p AfterSaleParams) (uitext.Message, error) {
		deadline, err := deadlineText(l, p)
		return text.ReturnConfirmationDelayedBuyerBody(l, text.ReturnConfirmationDelayedBuyerBodyArgs{OrderNo: p.OrderNo, Deadline: deadline}), err
	},
	example: AfterSaleParams{DueAt: &exampleDeadline},
})

var notReceivedApprovedBuyer = defineAfterSale(afterSaleDefinition{
	name: "not_received_approved_buyer", event: "ordering.NotReceivedReportApproved.AfterSaleID",
	audience: model.AudienceBuyer, channels: inboxPushEmail, title: text.NotReceivedApprovedBuyerTitle,
	body: func(l uitext.Locale, p AfterSaleParams) (uitext.Message, error) {
		amount, err := formatAmount(p.Currency, p.Amount)
		if p.Auto {
			return text.NotReceivedApprovedBuyerBodyAuto(l, text.NotReceivedApprovedBuyerBodyAutoArgs{OrderNo: p.OrderNo, Amount: amount}), err
		}
		return text.NotReceivedApprovedBuyerBody(l, text.NotReceivedApprovedBuyerBodyArgs{OrderNo: p.OrderNo, Amount: amount}), err
	},
	example: AfterSaleParams{Currency: "TWD", Amount: exampleAmount},
})

var notReceivedRejectedBuyer = defineAfterSale(afterSaleDefinition{
	name: "not_received_rejected_buyer", event: "ordering.NotReceivedReportRejected.AfterSaleID",
	audience: model.AudienceBuyer, channels: inboxPushEmail, title: text.NotReceivedRejectedBuyerTitle,
	body: func(l uitext.Locale, p AfterSaleParams) (uitext.Message, error) {
		return text.NotReceivedRejectedBuyerBody(l, text.NotReceivedRejectedBuyerBodyArgs{OrderNo: p.OrderNo, Reason: p.Reason}), nil
	},
	example: AfterSaleParams{Reason: "Signed for at the door"},
})

var sellerRefundBuyer = defineAfterSale(afterSaleDefinition{
	name: "seller_refund_buyer", event: "ordering.SellerRefundIssued.AfterSaleID（退款 id）",
	audience: model.AudienceBuyer, channels: inboxPushEmail, title: text.SellerRefundBuyerTitle,
	body: func(l uitext.Locale, p AfterSaleParams) (uitext.Message, error) {
		amount, err := formatAmount(p.Currency, p.Amount)
		return text.SellerRefundBuyerBody(l, text.SellerRefundBuyerBodyArgs{OrderNo: p.OrderNo, Amount: amount, Reason: p.Reason}), err
	},
	example: AfterSaleParams{Currency: "TWD", Amount: exampleAmount, Reason: "Damaged box"},
})

var orderRefundedByDelegateSeller = defineAfterSale(afterSaleDefinition{
	name: "order_refunded_by_delegate_seller", event: "ordering.SellerRefundIssued.AfterSaleID（退款 id）",
	audience: model.AudienceStore, channels: inboxPushEmail, title: text.OrderRefundedByDelegateSellerTitle,
	body: func(l uitext.Locale, p AfterSaleParams) (uitext.Message, error) {
		amount, err := formatAmount(p.Currency, p.Amount)
		return text.OrderRefundedByDelegateSellerBody(l, text.OrderRefundedByDelegateSellerBodyArgs{OrderNo: p.OrderNo, Amount: amount, Reason: p.Reason}), err
	},
	example: AfterSaleParams{Currency: "TWD", Amount: exampleAmount, Reason: "Damaged box"},
})
