//go:build integration

package orderfixture

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Order struct {
	StoreID     ids.StoreID
	BuyerID     ids.BuyerID
	Payable     int64
	Status      string
	CompletedAt time.Time
}

func Insert(ctx context.Context, d *db.DB, o Order) (ids.OrderID, error) {
	if o.Status == "" {
		o.Status = "COMPLETED"
	}
	var paidAt, completedAt, cancelledAt *time.Time
	switch o.Status {
	case "PAID", "SHIPPED":
		paidAt = &o.CompletedAt
	case "COMPLETED":
		paidAt, completedAt = &o.CompletedAt, &o.CompletedAt
	case "CANCELLED":
		cancelledAt = &o.CompletedAt
	}
	id := ids.New[ids.OrderID](uuid.NewV7)
	_, err := d.Conn(ctx).Exec(ctx, `INSERT INTO ordering.orders (
		id, source_kind, quote_acceptance_id, order_no, buyer_id, store_id, status, currency,
		items_subtotal, shipping_fee, discount_amount, payable_amount,
		receiver_name, receiver_phone, region_code, postal_code, administrative_area, locality, address_line1,
		handling_days, placed_at, payment_due_at, paid_at, completed_at, cancelled_at
	) VALUES ($1, 'QUOTE', $2, $3, $4, $5, $6, 'TWD', $7, 0, 0, $7, '王小明', '0912345678', 'TW', '100', '63000', '63000010', '忠孝東路一段 1 號', 2, $8, $8, $9, $10, $11)`,
		id, uuid.NewV7(), "O"+id.String(), o.BuyerID, o.StoreID, o.Status, o.Payable, o.CompletedAt, paidAt, completedAt, cancelledAt)
	return id, err
}

func rejectReason(status string) *string {
	if status != "REJECTED" {
		return nil
	}
	reason := "已提供簽收證明"
	return &reason
}

func Return(ctx context.Context, d *db.DB, orderID ids.OrderID, status string, refund *int64, at time.Time) error {
	_, err := d.Conn(ctx).Exec(ctx, `INSERT INTO ordering.return_requests (id, order_id, request_id, status, reason_code, requested_at, respond_due_at, refund_amount, reject_reason)
		VALUES ($1, $2, $7, $3, 'DEFECTIVE', $4, $4, $5, $6)`, uuid.NewV7(), orderID, status, at, refund, rejectReason(status), uuid.NewV4())
	return err
}

func NotReceived(ctx context.Context, d *db.DB, orderID ids.OrderID, status string, at time.Time) error {
	_, err := d.Conn(ctx).Exec(ctx, `INSERT INTO ordering.not_received_reports (id, order_id, request_id, status, reported_at, respond_due_at, reject_reason, refund_amount)
		SELECT $1, o.id, $6, $3::text, $4, $4, $5, CASE WHEN $3::text = 'APPROVED' THEN o.payable_amount END
		FROM ordering.orders o WHERE o.id = $2`, uuid.NewV7(), orderID, status, at, rejectReason(status), uuid.NewV4())
	return err
}

func Item(ctx context.Context, d *db.DB, orderID ids.OrderID, itemID ids.OrderItemID, productID ids.ProductID, skuName string, price int64) error {
	_, err := d.Conn(ctx).Exec(ctx, `INSERT INTO ordering.order_items (id, order_id, sku_id, product_id, product_title, sku_name, unit_price, quantity, line_total)
		VALUES ($1, $2, $3, $4, $5, $5, $6, 1, $6)`, itemID, orderID, uuid.NewV7(), productID, skuName, price)
	return err
}
