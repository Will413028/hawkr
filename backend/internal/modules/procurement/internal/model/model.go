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
	SlotKey SlotKey
	Reason  string
}

type Candidate struct {
	ID                uuid.UUID
	StoreID           int64
	Rank              int
	MatchedFacts      []MatchedFact
	UnverifiableFacts []UnverifiableFact
	FactsAsOf         time.Time
	Selected          bool
}
