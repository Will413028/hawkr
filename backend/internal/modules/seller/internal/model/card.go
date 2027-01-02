package model

import (
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type CardStatus string

const (
	CardOpen CardStatus = "OPEN"

	CardPaused CardStatus = "PAUSED"

	CardClosed CardStatus = "CLOSED"
)

func CardStatusValues() []CardStatus { return []CardStatus{CardOpen, CardPaused, CardClosed} }

func CardStatusOf(status Status, exposable bool) CardStatus {
	switch {
	case status == Closed:
		return CardClosed
	case exposable:
		return CardOpen
	}
	return CardPaused
}

type StoreCard struct {
	StoreID            ids.StoreID
	StoreCode          int64
	Name               *string
	RegionCode         *string
	AdministrativeArea *string
	Locality           *string
	LogoKey, CoverKey  *string
	Status             CardStatus
}
