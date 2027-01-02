package model

import (
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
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
	ID                ids.CandidateID
	StoreID           ids.StoreID
	Rank              int
	MatchedFacts      []MatchedFact
	UnverifiableFacts []UnverifiableFact
	FactsAsOf         time.Time
	Selected          bool
}
