package model

import (
	"time"

	"uuid"
)

type RequestSnapshot struct {
	RequestID        uuid.UUID
	RevisionID       uuid.UUID
	Status           string
	Slots            RequirementSlots
	MissingRequired  []SlotKey
	Runs             []RunSummary
	ActiveRunID      *uuid.UUID
	OpenConfirmation *OpenConfirmation
	PublishedRfq     *PublishedRfq
	PendingQuestion  *ClarifyQuestion
}

type DeliveryArea struct {
	RegionCode, AdministrativeArea, Locality string
}

type RequirementSlots struct {
	Item               *string
	Quantity           *int32
	Unit               *string
	Packaging          *string
	BudgetPerUnit      *int64
	BudgetCurrency     *string
	DeliveryArea       *DeliveryArea
	DeliveryDate       *time.Time
	ExactMatchRequired *bool
	ItemResolution     *ItemResolution
}

type ItemResolution struct {
	Kind         string
	Label        string
	DisplayValue string
}

type ConversationSummary struct {
	ID                 uuid.UUID
	Title              string
	LastMessagePreview string
	UpdateTime         time.Time
}

type ConversationPage struct {
	Conversations []ConversationSummary
	NextPageToken string
}

type ConversationMessages struct {
	ConversationID uuid.UUID
	RequestID      uuid.UUID
	Status         string
	Title          string
	Messages       []ConversationMessage
}

type CandidateSearch struct {
	RequestID      uuid.UUID
	RunID          uuid.UUID
	CandidateSetID uuid.UUID
	Status         string
	FailureReason  string
	Candidates     []Candidate
}
