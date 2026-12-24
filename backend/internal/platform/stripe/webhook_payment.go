package stripe

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/stripe/stripe-go/v87/webhook"
)

type PaymentObjectType string

const (
	PaymentObjectPaymentIntent PaymentObjectType = "payment_intent"
	PaymentObjectRefund        PaymentObjectType = "refund"
	PaymentObjectCharge        PaymentObjectType = "charge"
	PaymentObjectDispute       PaymentObjectType = "dispute"
)

type PaymentEvent struct {
	ID         string
	Type       string
	ObjectType PaymentObjectType
	ObjectID   string
	ChargeID   string
}

func (c *Client) ParsePaymentEvent(header http.Header, body []byte) (PaymentEvent, error) {
	if err := webhook.ValidatePayload(body, header.Get("Stripe-Signature"), c.whsecret); err != nil {
		return PaymentEvent{}, fmt.Errorf("%w：%w", ErrSignature, err)
	}
	var ev struct {
		ID   string `json:"id"`
		Type string `json:"type"`
		Data struct {
			Object struct {
				ID            string `json:"id"`
				Object        string `json:"object"`
				PaymentIntent string `json:"payment_intent"`
			} `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &ev); err != nil {
		return PaymentEvent{}, fmt.Errorf("%w：%w", ErrMalformed, err)
	}
	if ev.ID == "" || ev.Type == "" {
		return PaymentEvent{}, fmt.Errorf("%w：缺少 id 或 type", ErrMalformed)
	}
	kind := PaymentObjectType(ev.Data.Object.Object)
	if kind != PaymentObjectPaymentIntent && kind != PaymentObjectRefund && kind != PaymentObjectCharge && kind != PaymentObjectDispute {
		return PaymentEvent{}, fmt.Errorf("%w：%s", ErrNotHandled, ev.Type)
	}
	if ev.Data.Object.ID == "" {
		return PaymentEvent{}, fmt.Errorf("%w：缺少 data.object.id", ErrMalformed)
	}
	if kind == PaymentObjectCharge {
		if ev.Data.Object.PaymentIntent == "" {
			return PaymentEvent{}, fmt.Errorf("%w：charge 事件缺少 data.object.payment_intent", ErrMalformed)
		}
		return PaymentEvent{ID: ev.ID, Type: ev.Type, ObjectType: kind, ObjectID: ev.Data.Object.PaymentIntent, ChargeID: ev.Data.Object.ID}, nil
	}
	return PaymentEvent{ID: ev.ID, Type: ev.Type, ObjectType: kind, ObjectID: ev.Data.Object.ID}, nil
}
