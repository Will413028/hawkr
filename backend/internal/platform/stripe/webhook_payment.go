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
)

type PaymentEvent struct {
	ID         string
	Type       string
	ObjectType PaymentObjectType
	ObjectID   string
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
				ID     string `json:"id"`
				Object string `json:"object"`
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
	if kind != PaymentObjectPaymentIntent && kind != PaymentObjectRefund {
		return PaymentEvent{}, fmt.Errorf("%w：%s", ErrNotHandled, ev.Type)
	}
	if ev.Data.Object.ID == "" {
		return PaymentEvent{}, fmt.Errorf("%w：缺少 data.object.id", ErrMalformed)
	}
	return PaymentEvent{ID: ev.ID, Type: ev.Type, ObjectType: kind, ObjectID: ev.Data.Object.ID}, nil
}
