package model

import (
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Actor struct {
	Kind ActorKind
	ID   uuid.UUID
}

func ActorFrom(kind string, id uuid.UUID) Actor { return Actor{Kind: ActorKind(kind), ID: id} }

func BuyerActor(id ids.BuyerID) Actor { return Actor{Kind: ActorBuyer, ID: id.UUID()} }

func StoreActor(id ids.StoreID) Actor { return Actor{Kind: ActorStore, ID: id.UUID()} }

func (a Actor) Store() (ids.StoreID, bool) {
	if a.Kind != ActorStore {
		return ids.StoreID{}, false
	}
	return ids.From[ids.StoreID](a.ID), true
}

func (a Actor) Buyer() (ids.BuyerID, bool) {
	if a.Kind != ActorBuyer {
		return ids.BuyerID{}, false
	}
	return ids.From[ids.BuyerID](a.ID), true
}
