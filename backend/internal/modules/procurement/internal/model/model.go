package model

import (
	"time"

	"uuid"
)

type SlotKey string

type MatchedFact struct {
	SlotKey SlotKey
	Label   string
}

type UnverifiableFact struct {
	SlotKey     SlotKey
	Description string
}

type Candidate struct {
	ID                uuid.UUID
	StoreID           uuid.UUID
	Rank              int
	MatchedFacts      []MatchedFact
	UnverifiableFacts []UnverifiableFact
	FactsAsOf         time.Time
	Selected          bool
}
