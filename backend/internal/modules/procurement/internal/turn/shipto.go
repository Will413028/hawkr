package turn

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/slots"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
)

type ShipTo struct {
	ReceiverName, ReceiverPhone string
	Postal                      postaladdr.Address
}

type AddressBook interface {
	ShipToOf(ctx context.Context, buyerID, addressID int64) (ShipTo, error)
}

func (d Direct) snapshotShipTo(ctx context.Context, q *store.Queries, c command, addressID int64) (slots.Destination, error) {
	if d.Addresses == nil {
		return slots.Destination{}, errors.New("turn：DELIVERY_ADDRESS 回答需要 Direct.Addresses")
	}
	a, err := d.Addresses.ShipToOf(ctx, c.buyer, addressID)
	if err != nil {
		return slots.Destination{}, err
	}
	if len(a.Postal.Lines) == 0 {
		return slots.Destination{}, fmt.Errorf("turn：地址 %d 沒有地址行", addressID)
	}
	dest := slots.Destination{RegionCode: a.Postal.RegionCode, AdministrativeArea: a.Postal.AdministrativeArea, Locality: a.Postal.Locality}
	var line2 *string
	if len(a.Postal.Lines) > 1 {
		line2 = &a.Postal.Lines[1]
	}
	dest.ShipToID, err = q.FindShipTo(ctx, store.FindShipToParams{
		RequestID: c.request, ReceiverName: a.ReceiverName, ReceiverPhone: a.ReceiverPhone,
		PostalCode: a.Postal.PostalCode, AddressLine1: a.Postal.Lines[0], AddressLine2: line2, BuyerID: &c.buyer,
	})
	if err == nil {
		return dest, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return slots.Destination{}, fmt.Errorf("turn：查收件資料：%w", err)
	}
	dest.ShipToID = uuid.NewV7()
	n, err := q.InsertShipTo(ctx, store.InsertShipToParams{
		ID: dest.ShipToID, ReceiverName: a.ReceiverName, ReceiverPhone: a.ReceiverPhone, PostalCode: a.Postal.PostalCode,
		AddressLine1: a.Postal.Lines[0], AddressLine2: line2, Now: d.Now(), RequestID: c.request, BuyerID: &c.buyer,
	})
	if err != nil {
		return slots.Destination{}, fmt.Errorf("turn：寫入收件資料：%w", err)
	}
	if n == 0 {
		return slots.Destination{}, fmt.Errorf("turn：需求 %s 不屬於這位買家", c.request)
	}
	return dest, nil
}
