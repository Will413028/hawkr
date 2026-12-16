package live

import (
	"errors"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
)

type EventKind int

const (
	EventReady EventKind = iota + 1

	EventMessage

	EventUnread

	EventPeerRead

	EventResync
)

type Event struct {
	Kind EventKind

	Unread int64

	Message model.Message
	Updated bool

	ConversationID uuid.UUID

	PeerReadSeq int64

	All bool
}

type EndReason string

const (
	EndShutdown EndReason = "SHUTDOWN"

	EndLostEligibility EndReason = "LOST_ELIGIBILITY"
)

type Ended struct{ Reason EndReason }

func (e *Ended) Error() string { return "im：串流結束：" + string(e.Reason) }

var ErrClosed = errors.New("im：訂閱已關閉")
