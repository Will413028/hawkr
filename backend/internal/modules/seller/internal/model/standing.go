package model

import (
	"time"
	"uuid"
)

type StoreStanding struct {
	StoreID             uuid.UUID
	AccountID           uuid.UUID
	StoreCode           int64
	Name                string
	Closed              bool
	RetiredAt, PurgedAt *time.Time
}

func (s StoreStanding) Retired() bool { return s.RetiredAt != nil }

type Restriction struct {
	AccountID         uuid.UUID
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
	StoreID       uuid.UUID
	RestrictionID uuid.UUID
	StartsAt      time.Time
}
