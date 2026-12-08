package model

import (
	"errors"
	"time"
)

type Topic int

const (
	TopicOrders Topic = iota + 1

	TopicTracking

	TopicReturnPolicy

	TopicChat
)

func (t Topic) Valid() bool { return t >= TopicOrders && t <= TopicChat }

type Tool int

const (
	ToolGetMyOrders Tool = iota + 1

	ToolGetBuyerOrderDetail

	ToolTrackMyPackage

	ToolCount
)

func (t Tool) Valid() bool { return t >= ToolGetMyOrders && t < ToolCount }

type EventKind int

const (
	EventText EventKind = iota + 1

	EventToolResult

	EventFinished

	EventError
)

func (k EventKind) Terminal() bool { return k == EventFinished || k == EventError }

type FailureKind int

const (
	FailureNoOutput FailureKind = iota + 1

	FailureInterrupted
)

type Event struct {
	Cursor string
	Kind   EventKind

	Text string

	Tool          Tool
	ToolSucceeded bool

	SessionID string

	Failure FailureKind
	Message string
}

var (
	ErrInvalidTopic = errors.New("assistant：主題不合法")

	ErrMessageRequired = errors.New("assistant：訊息必填")

	ErrSessionNotFound = errors.New("assistant：找不到對話")

	ErrSessionCreate = errors.New("assistant：建立對話失敗")

	ErrTurnInProgress = errors.New("assistant：這個對話已有一輪進行中")

	ErrTurnNotFound = errors.New("assistant：找不到這一輪")

	ErrCursorAhead = errors.New("assistant：cursor 超前")

	ErrIdempotencyMismatch = errors.New("assistant：同一個 client_request_id 的內容不同")

	ErrTooManyTurns = errors.New("assistant：同時進行中的輪次已到上限")

	ErrRateLimited = errors.New("assistant：送出次數已到每分鐘上限")

	ErrShuttingDown = errors.New("assistant：服務關閉中，不受理新的一輪")

	ErrOuterTx = errors.New("assistant：送出不能開在 transaction 內")
)

type LimitError struct {
	Err        error
	RetryAfter time.Duration
}

func (e *LimitError) Error() string { return e.Err.Error() }
func (e *LimitError) Unwrap() error { return e.Err }

type Role int

const (
	RoleUser Role = iota + 1

	RoleAssistant
)

type Message struct {
	Role Role
	Text string
	Time time.Time
}

type History struct {
	SessionID string
	Messages  []Message
}
