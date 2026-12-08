package buyeragent

import (
	"context"
	"errors"
	"time"
)

var ErrOrderNotFound = errors.New("buyeragent：找不到訂單")

type Orders interface {
	MyOrders(ctx context.Context, buyerID int64, statusFilter string, page, pageSize int) ([]Order, error)

	OrderDetail(ctx context.Context, buyerID int64, orderNo string) (OrderDetail, error)
}

type Order struct {
	OrderNo    string
	Status     string
	SellerName string
	Amount     int64
	CreateTime time.Time
	ItemCount  int64
}

type OrderDetail struct {
	OrderNo        string
	Status         string
	SellerName     string
	ShippingMethod string
	RecipientName  string
	PaymentMethod  string
	Amount         int64
	CreateTime     time.Time
	ShippingFee    int64
}
