package rfq

import (
	"context"
	"fmt"
	"time"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/rfqhash"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
)

type compiled struct {
	payload      model.SellerFacing
	sellerHash   string
	audienceHash string
	storeIDs     []int64
}

func compile(ctx context.Context, q *store.Queries, buyerID int64, a store.ProcurementRfqPublicationApproval) (compiled, error) {
	owner := buyerID
	rev, err := q.GetRevision(ctx, store.GetRevisionParams{ID: a.RequestRevisionID, RequestID: a.RequestID, BuyerID: &owner})
	if err != nil {
		return compiled{}, fmt.Errorf("rfq：讀取核准 %s 的需求版本：%w", a.ID, err)
	}
	if rev.Unit == nil {
		return compiled{}, fmt.Errorf("rfq：核准 %s 的需求版本沒有單位", a.ID)
	}
	recipients, err := q.ListApprovalRecipients(ctx, store.ListApprovalRecipientsParams{ApprovalID: a.ID, BuyerID: &owner})
	if err != nil {
		return compiled{}, fmt.Errorf("rfq：讀取核准 %s 的受眾：%w", a.ID, err)
	}
	c := compiled{storeIDs: make([]int64, 0, len(recipients))}
	for _, r := range recipients {
		c.storeIDs = append(c.storeIDs, r.StoreID)
	}
	return assemble(a, rev, c)
}

func assemble(a store.ProcurementRfqPublicationApproval, rev store.ProcurementRequestRevision, c compiled) (compiled, error) {
	var err error
	if c.payload, c.sellerHash, err = SellerFacingOf(a, rev); err != nil {
		return compiled{}, err
	}
	c.audienceHash, err = rfqhash.Audience(audienceInput(a, c.storeIDs))
	return c, err
}

func SellerFacingOf(a store.ProcurementRfqPublicationApproval, rev store.ProcurementRequestRevision) (model.SellerFacing, string, error) {
	if rev.Unit == nil {
		return model.SellerFacing{}, "", fmt.Errorf("rfq：核准 %s 的需求版本沒有單位", a.ID)
	}
	basisQty, basisUnit := Basis(*rev.Unit)
	payload := model.SellerFacing{
		Item: deref(rev.Item), ItemLabel: deref(rev.ItemResolutionLabel), Quantity: rev.Quantity, Unit: rev.Unit, Packaging: rev.Packaging,
		DeliveryArea: model.DeliveryArea{RegionCode: deref(rev.RegionCode), AdministrativeArea: deref(rev.AdministrativeArea), Locality: deref(rev.Locality)}, DeliveryDate: rev.DeliveryDate, ResponseDate: a.ResponseDeadline, BuyerNote: a.BuyerNote,
		BasisQuantity: basisQty, BasisUnit: basisUnit, Currency: a.Currency, LowerBoundAmount: a.RangeLowerAmount, UpperBoundAmount: a.RangeUpperAmount,
	}
	hash, err := rfqhash.SellerFacing(sellerInput(a.SchemaVersion, payload))
	return payload, hash, err
}

func RequestChanged(a store.ProcurementRfqPublicationApproval, published store.ProcurementRequestRevision, current *store.ProcurementRequestRevision) (bool, error) {
	if current == nil || current.Unit == nil || !sameShipTo(published.ShipToID, current.ShipToID) {
		return true, nil
	}
	_, before, err := SellerFacingOf(a, published)
	if err != nil {
		return false, err
	}
	_, after, err := SellerFacingOf(a, *current)
	if err != nil {
		return false, err
	}
	return before != after, nil
}

func sameShipTo(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func SellerFacingHash(ctx context.Context, q *store.Queries, buyerID int64, requestID, approvalID uuid.UUID) (string, error) {
	owner := buyerID
	a, err := q.GetApproval(ctx, store.GetApprovalParams{ID: approvalID, RequestID: requestID, BuyerID: &owner})
	if err != nil {
		return "", fmt.Errorf("rfq：讀取發布 %s 的核准：%w", approvalID, err)
	}
	c, err := compile(ctx, q, buyerID, a)
	return c.sellerHash, err
}

func audienceInput(a store.ProcurementRfqPublicationApproval, storeIDs []int64) rfqhash.AudienceInput {
	return rfqhash.AudienceInput{SchemaVersion: a.SchemaVersion, StoreIDs: storeIDs}
}

func sellerInput(schemaVersion string, p model.SellerFacing) rfqhash.SellerFacingInput {
	return rfqhash.SellerFacingInput{
		SchemaVersion: schemaVersion, Item: p.Item, ItemLabel: p.ItemLabel, Quantity: p.Quantity, Unit: p.Unit, Packaging: p.Packaging,
		DeliveryArea: rfqhash.DeliveryArea(p.DeliveryArea), DeliveryDate: rfqhash.Date(p.DeliveryDate), ResponseDeadline: rfqhash.Date(&p.ResponseDate), BuyerNote: p.BuyerNote,
		Range: rfqhash.SellerRange{BasisQuantity: p.BasisQuantity, BasisUnit: p.BasisUnit, Currency: p.Currency, LowerBoundAmount: p.LowerBoundAmount, UpperBoundAmount: p.UpperBoundAmount},
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}
