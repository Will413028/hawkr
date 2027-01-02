package model

import (
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type RequestSnapshot struct {
	RequestID        ids.ProcurementRequestID
	RevisionID       ids.RequestRevisionID
	Status           string
	Slots            RequirementSlots
	MissingRequired  []SlotKey
	Runs             []RunSummary
	ActiveRunID      *ids.AgentRunID
	OpenConfirmation *OpenConfirmation
	PublishedRfq     *PublishedRfq
	PendingQuestion  *ClarifyQuestion
}

type DeliveryArea struct {
	RegionCode, AdministrativeArea, Locality string
}

type RequirementSlots struct {
	Item            *string
	Quantity        *int32
	Unit            *string
	Spec            *string
	ReferenceImages []ReferenceImage
	BudgetPerUnit   *int64
	BudgetCurrency  *string
	DeliveryArea    *DeliveryArea
	DeliveryDate    *time.Time
	ItemResolution  *ItemResolution
}

type ItemResolution struct {
	Kind         string
	Label        string
	DisplayValue string
}

type ConversationSummary struct {
	ID                 ids.ProcurementConversationID
	Title              string
	LastMessagePreview string
	UpdateTime         time.Time
}

type ConversationPage struct {
	Conversations []ConversationSummary
	NextPageToken string
}

type ConversationMessages struct {
	ConversationID ids.ProcurementConversationID
	RequestID      ids.ProcurementRequestID
	Status         string
	Title          string
	Messages       []ConversationMessage
}

type CandidateSearch struct {
	RequestID      ids.ProcurementRequestID
	RunID          ids.AgentRunID
	CandidateSetID ids.CandidateSetID
	Status         string
	FailureReason  string
	Candidates     []Candidate
}
