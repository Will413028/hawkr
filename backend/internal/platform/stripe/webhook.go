package stripe

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/stripe/stripe-go/v87/webhook"
)

const SignatureTolerance = webhook.DefaultTolerance

var ErrSignature = errors.New("stripe：簽章驗證失敗")

var ErrMalformed = errors.New("stripe：事件格式不合")

var ErrNotHandled = errors.New("stripe：不處理的事件型別")

type AccountEvent struct {
	ID        string
	AccountID string
}

const accountObjectType = "v2.core.account"

func (c *Client) ParseEvent(header http.Header, body []byte) (AccountEvent, error) {
	if err := webhook.ValidatePayload(body, header.Get("Stripe-Signature"), c.whsecret); err != nil {
		return AccountEvent{}, fmt.Errorf("%w：%w", ErrSignature, err)
	}
	var ev struct {
		ID            string `json:"id"`
		Type          string `json:"type"`
		RelatedObject struct {
			ID   string `json:"id"`
			Type string `json:"type"`
		} `json:"related_object"`
	}
	if err := json.Unmarshal(body, &ev); err != nil {
		return AccountEvent{}, fmt.Errorf("%w：%w", ErrMalformed, err)
	}
	if ev.ID == "" || ev.Type == "" {
		return AccountEvent{}, fmt.Errorf("%w：缺少 id 或 type", ErrMalformed)
	}
	if !accountEventType(ev.Type) || ev.RelatedObject.Type != accountObjectType {
		return AccountEvent{}, fmt.Errorf("%w：%s", ErrNotHandled, ev.Type)
	}
	if ev.RelatedObject.ID == "" {
		return AccountEvent{}, fmt.Errorf("%w：缺少 related_object.id", ErrMalformed)
	}
	return AccountEvent{ID: ev.ID, AccountID: ev.RelatedObject.ID}, nil
}

func accountEventType(t string) bool {
	rest, ok := strings.CutPrefix(t, accountObjectType)
	return ok && (strings.HasPrefix(rest, ".") || strings.HasPrefix(rest, "["))
}
