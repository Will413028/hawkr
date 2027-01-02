package model

import (
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"uuid"
)

type RuntimeSnapshot struct {
	ConversationID ids.ProcurementConversationID
	RequestID      ids.ProcurementRequestID
	Status         string

	Title    string
	Messages []ConversationMessage

	Runs []RunSummary

	ActiveRunID      *ids.AgentRunID
	OpenConfirmation *OpenConfirmation
	PublishedRfq     *PublishedRfq
}

const RuntimeSnapshotMaxRuns = 20

type ConversationMessage struct {
	ID               uuid.UUID
	Role             string
	Text             string
	RecordedThisTurn []RecordedField
	CreateTime       time.Time
}

type RecordedField struct {
	Key   SlotKey
	Label string
	Value string
}

type RunSummary struct {
	RunID      ids.AgentRunID
	RunType    string
	Status     string
	LastCursor string
	Terminal   bool
}

type OpenConfirmation struct {
	InterruptID ids.AgentInterruptID
	Kind        string
	Question    ClarifyQuestion
	Processing  bool
}

type ClarifyQuestion struct {
	SlotKey       SlotKey
	Prompt        string
	Options       []QuestionOption
	UnitOptions   []QuestionOption
	AllowFreeText bool
	CanSkip       bool
}

type QuestionOption struct {
	OptionID string
	Label    string
}

type PublishedRfq struct {
	PublicationID    ids.RfqPublicationID
	Version          int32
	PublishTime      time.Time
	RecipientCount   int32
	QueuedCount      int32
	SellerFacingHash string
}
