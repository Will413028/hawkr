package model

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const (
	MaxTextRunes = 4096

	MaxPreviewRunes = 100

	DefaultPageSize    = 20
	MaxPageSize        = 100
	MaxHideReasonRunes = 500
	MaxSourceRefRunes  = 200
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
	BuyerID int64
	Store   *seller.Store
}

func (p Party) ID() int64 {
	switch {
	case p.Kind == PartyBuyer:
		return p.BuyerID
	case p.Kind == PartyStore && p.Store != nil:
		return p.Store.StoreID
	}
	return 0
}

func (p Party) Authorize(l uitext.Locale) error {
	if !p.Kind.Valid() || p.ID() <= 0 {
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
	OpenOrderBetween(ctx context.Context, buyerID, storeID int64) (bool, error)
}

type Image struct {
	AssetID   uuid.UUID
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
	BuyerID       int64
	StoreID       int64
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
	CounterpartID  int64
	Type           MessageType
	Text           string
	StagedToken    string

	RequestID uuid.UUID
}

type ConversationParties struct {
	ConversationID uuid.UUID
	BuyerID        int64
	StoreID        int64
}

type RelayMessage struct {
	Message
	BuyerID          int64
	StoreID          int64
	ReceiverInactive bool
	Preview          Preview
}

type ReportedMessage struct {
	ConversationID uuid.UUID
	BuyerID        int64
	StoreID        int64
	Message        ReportedChatMessage
	Context        []ReportedChatMessage
}

type ReportedChatMessage struct {
	ID         uuid.UUID
	Seq        int64
	SenderKind PartyKind
	SenderID   int64
	Type       MessageType
	Text       string
	AssetID    string
	CreatedAt  time.Time
	Hidden     bool
	Erased     bool
}

type HideInput struct {
	EnforcementID  uuid.UUID
	AppealDeadline time.Time
	MessageID      uuid.UUID
	AdminID        int64
	Category       string
	Text           string
	SourceRef      string
}

type RestoreInput struct {
	EnforcementID uuid.UUID
	MessageID     uuid.UUID
	AdminID       int64
	Reason        string
	Cause         policy.RestoreCause

	SourceRef string
}

type HiddenContent struct {
	HideID    uuid.UUID
	ContentID uuid.UUID
	StoreID   int64
	Body      string
	Text      string
}

type Hide struct {
	ID         uuid.UUID
	MessageID  uuid.UUID
	Category   string
	Text       string
	SourceRef  string
	AdminID    int64
	HiddenAt   time.Time
	RestoredAt *time.Time
	Created    bool
}

type MessageSent struct {
	EventID        uuid.UUID
	OccurredAt     time.Time
	ConversationID uuid.UUID
	MessageID      uuid.UUID
	Seq            int64
	SenderKind     PartyKind
	BuyerID        int64
	StoreID        int64
}

type MessageHidden struct {
	EventID        uuid.UUID
	OccurredAt     time.Time
	SanctionID     uuid.UUID
	ConversationID uuid.UUID
	MessageID      uuid.UUID
	AuthorKind     PartyKind
	AuthorID       int64
	Category       policy.Category
	SourceRef      string
	EnforcementID  uuid.UUID
	AppealDeadline time.Time
}

type MessageRestored struct {
	EventID        uuid.UUID
	OccurredAt     time.Time
	SanctionID     uuid.UUID
	ConversationID uuid.UUID
	MessageID      uuid.UUID
	AuthorKind     PartyKind
	AuthorID       int64
	Category       policy.Category
	SourceRef      string
	EnforcementID  uuid.UUID
	Cause          policy.RestoreCause
}
