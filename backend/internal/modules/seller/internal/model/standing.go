package model

import (
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type StoreStanding struct {
	StoreID             ids.StoreID
	AccountID           ids.AccountID
	StoreCode           int64
	Name                string
	Closed              bool
	RetiredAt, PurgedAt *time.Time
}

func (s StoreStanding) Retired() bool { return s.RetiredAt != nil }

type Restriction struct {
	AccountID         ids.AccountID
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
	StoreID       ids.StoreID
	RestrictionID uuid.UUID
	StartsAt      time.Time
}
