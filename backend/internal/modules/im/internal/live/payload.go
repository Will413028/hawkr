package live

import (
	"encoding/json"
	"errors"
	"fmt"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const Channel = "im_events"

const payloadVersion = 1

const MaxPayloadBytes = 8000

const (
	KindMessage   = "m"
	KindVisible   = "v"
	KindRead      = "r"
	KindReadBatch = "u"
)

const (
	SideBuyer = "B"
	SideStore = "S"
)

type Payload struct {
	V    int    `json:"v"`
	Kind string `json:"k"`
	Conv string `json:"c,omitempty"`

	Buyer ids.BuyerID `json:"b,omitzero"`
	Store uuid.UUID   `json:"s,omitzero"`

	Seq int64 `json:"q,omitempty"`

	Side string `json:"d,omitempty"`
}

var ErrPayload = errors.New("im live：不合法的通知")

func Message(conv uuid.UUID, buyer ids.BuyerID, store uuid.UUID, seq int64) Payload {
	return Payload{V: payloadVersion, Kind: KindMessage, Conv: conv.String(), Buyer: buyer, Store: store, Seq: seq}
}

func Visible(conv uuid.UUID, buyer ids.BuyerID, store uuid.UUID, seq int64) Payload {
	return Payload{V: payloadVersion, Kind: KindVisible, Conv: conv.String(), Buyer: buyer, Store: store, Seq: seq}
}

func Read(conv uuid.UUID, buyer ids.BuyerID, store uuid.UUID, seq int64, side string) Payload {
	return Payload{V: payloadVersion, Kind: KindRead, Conv: conv.String(), Buyer: buyer, Store: store, Seq: seq, Side: side}
}

func ReadBatch(buyer ids.BuyerID, store uuid.UUID) Payload {
	return Payload{V: payloadVersion, Kind: KindReadBatch, Buyer: buyer, Store: store}
}

func (p Payload) Encode() string {
	b, err := json.Marshal(p)
	if err != nil {
		panic(fmt.Sprintf("im live：編碼通知：%v", err))
	}
	return string(b)
}

func Decode(s string) (Payload, uuid.UUID, error) {
	var p Payload
	if err := json.Unmarshal([]byte(s), &p); err != nil {
		return Payload{}, uuid.UUID{}, fmt.Errorf("%w：%w", ErrPayload, err)
	}
	if p.V != payloadVersion {
		return Payload{}, uuid.UUID{}, fmt.Errorf("%w：版本 %d", ErrPayload, p.V)
	}
	switch p.Kind {
	case KindMessage, KindVisible:
		if p.Buyer.IsZero() || p.Store == uuid.Nil() || p.Seq <= 0 {
			return Payload{}, uuid.UUID{}, fmt.Errorf("%w：缺欄位", ErrPayload)
		}
	case KindRead:
		if p.Buyer.IsZero() || p.Store == uuid.Nil() || p.Seq <= 0 || (p.Side != SideBuyer && p.Side != SideStore) {
			return Payload{}, uuid.UUID{}, fmt.Errorf("%w：缺欄位", ErrPayload)
		}
	case KindReadBatch:
		if (!p.Buyer.IsZero()) == (p.Store != uuid.Nil()) {
			return Payload{}, uuid.UUID{}, fmt.Errorf("%w：批次已讀要剛好一方", ErrPayload)
		}
		return p, uuid.UUID{}, nil
	default:
		return Payload{}, uuid.UUID{}, fmt.Errorf("%w：種類 %q", ErrPayload, p.Kind)
	}
	conv, err := uuid.Parse(p.Conv)
	if err != nil {
		return Payload{}, uuid.UUID{}, fmt.Errorf("%w：對話 ID", ErrPayload)
	}
	return p, conv, nil
}
