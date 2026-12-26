package model

import (
	"time"
	"uuid"
)

type StoreStanding struct {
	StoreID, AccountID, StoreCode int64
	Name                          string
	Closed                        bool
	RetiredAt, PurgedAt           *time.Time
}

func (s StoreStanding) Retired() bool { return s.RetiredAt != nil }

type Restriction struct {
	AccountID         int64
	Kind              RestrictionKind
	SourceKind        RestrictionSource
	SourceID          string
	AffectsIdentity   bool
	StartsAt          time.Time
	EndsAt            *time.Time
	LiftedAt          *time.Time
	Basis             *string
	TerminationGround *string
	RiskGround        *string
}

type TerminationClosedStore struct {
	StoreID       int64
	RestrictionID uuid.UUID
	StartsAt      time.Time
}
