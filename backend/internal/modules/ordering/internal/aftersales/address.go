package aftersales

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func storeReturnAddress(p seller.Profile) (model.ShippingRecipient, bool) {
	if p.Address == nil {
		return model.ShippingRecipient{}, false
	}
	out := model.ShippingRecipient{ReceiverName: p.StoreName, Destination: *p.Address}
	if line1, _ := out.AddressLines(); line1 == "" {
		return model.ShippingRecipient{}, false
	}
	if p.ContactName != nil && *p.ContactName != "" {
		out.ReceiverName = *p.ContactName
	}
	for _, phone := range []*string{p.ContactMobile, p.ContactPhone} {
		if phone != nil && *phone != "" {
			out.ReceiverPhone = *phone
			break
		}
	}
	return out, true
}

func (s *Service) ReleaseOrderEvidence(ctx context.Context, orderID ids.OrderID) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		rows, err := q.ListOrderAfterSaleAssets(ctx, orderID)
		if err != nil || len(rows) == 0 {
			return err
		}
		idList := make([]ids.AfterSaleEvidenceID, len(rows))
		assets := make([]ids.AssetID, len(rows))
		for i, r := range rows {
			idList[i], assets[i] = r.ID, r.AssetID
		}
		if err := s.d.Media.MarkDeleted(ctx, assets); err != nil {
			return err
		}
		return q.DeleteAfterSaleEvidence(ctx, ids.UUIDs(idList))
	})
}
