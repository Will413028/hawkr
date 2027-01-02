package model

import (
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type PartyRef struct {
	buyerID ids.BuyerID
	storeID ids.StoreID
}

func BuyerRef(id ids.BuyerID) PartyRef { return PartyRef{buyerID: id} }

func StoreRef(id ids.StoreID) PartyRef { return PartyRef{storeID: id} }

func (r PartyRef) Buyer() (ids.BuyerID, bool) { return r.buyerID, !r.buyerID.IsZero() }

func (r PartyRef) Store() (ids.StoreID, bool) { return r.storeID, !r.storeID.IsZero() }

func (r PartyRef) IsZero() bool { return r == PartyRef{} }

func (r PartyRef) Kind() PartyKind {
	if _, ok := r.Buyer(); ok {
		return PartyBuyer
	}
	if _, ok := r.Store(); ok {
		return PartyStore
	}
	return ""
}

func (r PartyRef) ID() uuid.UUID {
	if id, ok := r.Buyer(); ok {
		return id.UUID()
	}
	return r.storeID.UUID()
}

func (r PartyRef) String() string { return string(r.Kind()) + "/" + r.ID().String() }
