package read

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
)

func maskForStore(o *model.Order) {
	if o.RecipientHiddenAt == nil || o.PersonalDataClearedAt != nil {
		return
	}
	a := o.Recipient.Address
	o.Recipient = model.Recipient{Address: postaladdr.Address{RegionCode: a.RegionCode, AdministrativeArea: a.AdministrativeArea, Locality: a.Locality}}
	o.BuyerNote = ""
	o.PersonalDataClearedAt = o.RecipientHiddenAt
}

func (s *Service) StoreEvidenceHidden(ctx context.Context, evidenceID ids.AfterSaleEvidenceID) (bool, error) {
	orderID, err := s.EvidenceOrder(ctx, evidenceID)
	if err != nil {
		return false, err
	}
	rows, err := s.q(ctx).ListOrdersByIDs(ctx, []uuid.UUID{orderID.UUID()})
	if err != nil || len(rows) == 0 {
		return false, err
	}
	o := rows[0].OrderingOrder
	return o.RecipientHiddenAt != nil && o.PersonalDataClearedAt == nil, nil
}
