package model

import (
	"time"

	"uuid"
)

type RuntimeSnapshot struct {
	ConversationID uuid.UUID
	RequestID      uuid.UUID
	Status         string

	Title    string
	Messages []ConversationMessage

	Runs []RunSummary

	ActiveRunID      *uuid.UUID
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
	RunID      uuid.UUID
	RunType    string
	Status     string
	LastCursor string
	Terminal   bool
}

type OpenConfirmation struct {
	InterruptID uuid.UUID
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
	PublicationID    uuid.UUID
	Version          int32
	PublishTime      time.Time
	RecipientCount   int32
	QueuedCount      int32
	SellerFacingHash string
}
