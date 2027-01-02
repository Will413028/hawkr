package stream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const Channel = "notification_signals"

const payloadVersion = 1

const (
	kindInbox     = "i"
	kindWorkspace = "w"
)

type payload struct {
	V        int           `json:"v"`
	Kind     string        `json:"k"`
	Account  ids.AccountID `json:"a,omitzero"`
	Audience string        `json:"u,omitempty"`
	Store    uuid.UUID     `json:"s,omitzero"`
	Hint     string        `json:"h,omitempty"`
	Item     string        `json:"i,omitempty"`
	Change   int           `json:"c,omitempty"`
}

var errPayload = errors.New("notification/stream：不合法的通知")

func (p payload) encode() string {
	b, err := json.Marshal(p)
	if err != nil {
		panic(fmt.Sprintf("notification/stream：編碼通知：%v", err))
	}
	return string(b)
}

func decode(s string) (payload, error) {
	var p payload
	if err := json.Unmarshal([]byte(s), &p); err != nil {
		return payload{}, fmt.Errorf("%w：%w", errPayload, err)
	}
	if p.V != payloadVersion {
		return payload{}, fmt.Errorf("%w：版本 %d", errPayload, p.V)
	}
	switch p.Kind {
	case kindInbox:
		if p.Account.IsZero() || SellerChange(p.Change) != 0 {
			return payload{}, fmt.Errorf("%w：收件匣通知缺欄位", errPayload)
		}
		switch model.Audience(p.Audience) {
		case model.AudienceBuyer:
			if p.Store != uuid.Nil() {
				return payload{}, fmt.Errorf("%w：BUYER 不帶店", errPayload)
			}
		case model.AudienceStore:
			if p.Store == uuid.Nil() {
				return payload{}, fmt.Errorf("%w：STORE 缺店", errPayload)
			}
		default:
			return payload{}, fmt.Errorf("%w：受眾 %q", errPayload, p.Audience)
		}
		if h := model.StateHint(p.Hint); h != model.StateHintNone && !isHint(h) {
			return payload{}, fmt.Errorf("%w：提示 %q", errPayload, p.Hint)
		}
		if p.Item != "" {
			if _, err := uuid.Parse(p.Item); err != nil {
				return payload{}, fmt.Errorf("%w：收件匣列 ID %q", errPayload, p.Item)
			}
		}
	case kindWorkspace:
		if p.Store == uuid.Nil() || !SellerChange(p.Change).valid() {
			return payload{}, fmt.Errorf("%w：賣家工作區通知缺欄位", errPayload)
		}
		if p.Item != "" {
			return payload{}, fmt.Errorf("%w：賣家工作區通知不帶收件匣列 ID", errPayload)
		}
	default:
		return payload{}, fmt.Errorf("%w：種類 %q", errPayload, p.Kind)
	}
	return p, nil
}

func isHint(h model.StateHint) bool {
	for _, k := range model.StateHints() {
		if k == h {
			return true
		}
	}
	return false
}

func NotifyInbox(ctx context.Context, d *db.DB, key Key, storeID uuid.UUID, hint model.StateHint, itemID uuid.UUID) error {
	p := payload{V: payloadVersion, Kind: kindInbox, Account: key.AccountID, Audience: string(key.Audience), Store: storeID, Hint: string(hint)}
	if itemID != uuid.Nil() {
		p.Item = itemID.String()
	}
	if _, err := decode(p.encode()); err != nil {
		return fmt.Errorf("notification/stream：收件匣通知不合法（帳號 %s、受眾 %q、店 %s）", key.AccountID, key.Audience, storeID)
	}
	return notify(ctx, d, p)
}

func NotifyWorkspace(ctx context.Context, d *db.DB, storeID uuid.UUID, change SellerChange) error {
	if storeID == uuid.Nil() || !change.valid() {
		return fmt.Errorf("notification/stream：賣家工作區事件不合法（店 %s、變更 %d）", storeID, int(change))
	}
	return notify(ctx, d, payload{V: payloadVersion, Kind: kindWorkspace, Store: storeID, Change: int(change)})
}

func notify(ctx context.Context, d *db.DB, p payload) error {
	if err := store.New(d.Conn(ctx)).NotifySignal(ctx, store.NotifySignalParams{Channel: Channel, Payload: p.encode()}); err != nil {
		return fmt.Errorf("notification/stream：發出通知：%w", err)
	}
	return nil
}
