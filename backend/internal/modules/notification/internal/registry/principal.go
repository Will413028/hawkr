package registry

import (
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Principal struct {
	side model.Audience
	id   uuid.UUID
}

func NewPrincipal(side model.Audience, id uuid.UUID) Principal { return Principal{side: side, id: id} }

func BuyerPrincipal(id ids.BuyerID) Principal {
	return Principal{side: model.AudienceBuyer, id: id.UUID()}
}

func StorePrincipal(id ids.StoreID) Principal {
	return Principal{side: model.AudienceStore, id: id.UUID()}
}

func (p Principal) Side() model.Audience { return p.side }

func (p Principal) ID() uuid.UUID { return p.id }

func (p Principal) Buyer() (ids.BuyerID, bool) {
	if p.side != model.AudienceBuyer {
		return ids.BuyerID{}, false
	}
	return ids.From[ids.BuyerID](p.id), true
}

func (p Principal) Store() (ids.StoreID, bool) {
	if p.side != model.AudienceStore {
		return ids.StoreID{}, false
	}
	return ids.From[ids.StoreID](p.id), true
}
