package model

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const (
	MaxTextRunes = 4096

	MaxPreviewRunes = 100

	DefaultPageSize = 20
	MaxPageSize     = 100
)

const (
	WriteTxTimeout = 5 * time.Second

	ClockSkew = 2 * time.Second

	RecoveryMargin = WriteTxTimeout + ClockSkew
)

type PartyKind string

const (
	PartyBuyer PartyKind = "BUYER"
	PartyStore PartyKind = "STORE"
)

func (k PartyKind) Valid() bool { return k == PartyBuyer || k == PartyStore }

type MessageType string

const (
	TypeText  MessageType = "TEXT"
	TypeImage MessageType = "IMAGE"
)

type Party struct {
	Kind    PartyKind
	BuyerID ids.BuyerID
	Store   *seller.Store
}

func (p Party) ID() uuid.UUID {
	switch {
	case p.Kind == PartyBuyer:
		return p.BuyerID.UUID()
	case p.Kind == PartyStore && p.Store != nil:
		return p.Store.StoreID.UUID()
	}
	return uuid.Nil()
}

func (p Party) Authorize(l uitext.Locale) error {
	if !p.Kind.Valid() || p.ID() == uuid.Nil() {
		return errors.New("im：呼叫者身分不完整")
	}
	if p.Kind == PartyStore {
		return seller.Authorize(l, *p.Store, seller.CapChatRead)
	}
	return nil
}

type Reason string

const (
	ReasonSelfMessageNotAllowed Reason = "SELF_MESSAGE_NOT_ALLOWED"
	ReasonSellerSuspended       Reason = "SELLER_SUSPENDED"
	ReasonStoreClosed           Reason = "STORE_CLOSED"
	ReasonChatBlocked           Reason = "CHAT_BLOCKED"
	ReasonReceiverDeleted       Reason = "RECEIVER_DELETED"
	ReasonModerationRejected    Reason = "MODERATION_REJECTED"
)

type reasoned struct {
	err    *apperr.Error
	reason Reason
}

func (e *reasoned) Error() string { return e.err.Error() }
func (e *reasoned) Unwrap() error { return e.err }

func WithReason(err *apperr.Error, r Reason) error { return &reasoned{err: err, reason: r} }

func ReasonOf(err error) Reason {
	var r *reasoned
	if errors.As(err, &r) {
		return r.reason
	}
	return ""
}

type Orders interface {
	OpenOrderBetween(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID) (bool, error)
	PaidOrderBetween(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID) (bool, error)
}

type Image struct {
	AssetID   ids.AssetID
	ObjectKey string
}

type Message struct {
	ID             uuid.UUID
	ConversationID uuid.UUID
	Seq            int64
	SenderKind     PartyKind
	Type           MessageType
	Text           *string
	Image          *Image
	CreatedAt      time.Time
	Hidden         bool
	Erased         bool
}

type Preview struct {
	Type       MessageType
	Text       *string
	Hidden     bool
	Erased     bool
	SenderKind PartyKind
}

type Conversation struct {
	ID            uuid.UUID
	BuyerID       ids.BuyerID
	StoreID       ids.StoreID
	LastSeq       int64
	Unread        int64
	LastMessageAt time.Time
	Preview       Preview

	PeerReadSeq int64
}

type Cursor struct {
	At time.Time
	ID uuid.UUID
}

type ConversationPage struct {
	Items []Conversation
	Next  *Cursor
}

type MessagePage struct {
	Items   []Message
	HasMore bool

	PeerReadSeq int64
}

type PresenceState struct {
	ConversationID uuid.UUID
	Online         bool
}

const MaxPresenceConversations = 50

type SendInput struct {
	Sender         Party
	ConversationID uuid.UUID
	Counterpart    PartyRef
	Type           MessageType
	Text           string
	StagedToken    string

	RequestID uuid.UUID
}

type ConversationParties struct {
	ConversationID uuid.UUID
	BuyerID        ids.BuyerID
	StoreID        ids.StoreID
}

type RelayMessage struct {
	Message
	BuyerID          ids.BuyerID
	StoreID          ids.StoreID
	ReceiverInactive bool
	Preview          Preview
}

type ReportedMessage struct {
	ConversationID uuid.UUID
	BuyerID        ids.BuyerID
	StoreID        ids.StoreID
	Message        ReportedChatMessage
	Context        []ReportedChatMessage
}

type ReportedChatMessage struct {
	ID         uuid.UUID
	Seq        int64
	SenderKind PartyKind
	SenderID   uuid.UUID
	Type       MessageType
	Text       string
	AssetID    string
	CreatedAt  time.Time
	Hidden     bool
	Erased     bool
}

type ContentPreview struct {
	ContentID uuid.UUID
	StoreID   ids.StoreID
	Body      string
}

type MessageSent struct {
	EventID        uuid.UUID
	OccurredAt     time.Time
	ConversationID uuid.UUID
	MessageID      uuid.UUID
	Seq            int64
	SenderKind     PartyKind
	BuyerID        ids.BuyerID
	StoreID        ids.StoreID
}
