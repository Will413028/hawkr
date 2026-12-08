package catalogconsumer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/legacy/catalogserver"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
)

type Catalog interface {
	RestoreStock(ctx context.Context, key, deductKey string, items []catalog.StockItem) error
	RecordSales(ctx context.Context, orderNo string, items []catalog.SalesItem) error
}

type Consumer struct {
	Catalog Catalog
}

type permanentError struct{ error }

func invalid(format string, args ...any) error { return permanentError{fmt.Errorf(format, args...)} }

func isPermanent(err error) bool {
	var p permanentError
	return errors.As(err, &p)
}

type number string

func (n *number) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*n = number(s)
		return nil
	}
	*n = number(b)
	return nil
}

func (n number) positiveInt32() (int32, bool) {
	v, err := strconv.ParseInt(string(n), 10, 32)
	return int32(v), err == nil && v > 0
}

type cancelledEvent struct {
	OrderNo   string `json:"order_no"`
	StockTxID string `json:"stock_tx_id"`
	Items     []struct {
		SkuID    string `json:"sku_id"`
		Quantity number `json:"quantity"`
	} `json:"items"`
}

func (c Consumer) OrderCancelled(ctx context.Context, body []byte) error {
	var e cancelledEvent
	if err := json.Unmarshal(body, &e); err != nil {
		return permanentError{fmt.Errorf("catalogconsumer：order.cancelled payload：%w", err)}
	}
	if e.StockTxID == "" {
		return invalid("catalogconsumer：order.cancelled 缺 stock_tx_id（order_no %q）", e.OrderNo)
	}
	if len(e.Items) == 0 {
		return nil
	}
	items := make([]catalog.StockItem, 0, len(e.Items))
	for _, it := range e.Items {
		id, err := uuid.Parse(it.SkuID)
		if err != nil {
			return invalid("catalogconsumer：order.cancelled sku_id %q 不是 UUID", it.SkuID)
		}
		q, ok := it.Quantity.positiveInt32()
		if !ok {
			return invalid("catalogconsumer：order.cancelled quantity %q 不是正整數", string(it.Quantity))
		}
		items = append(items, catalog.StockItem{SkuID: id, Quantity: q})
	}
	err := c.Catalog.RestoreStock(ctx, catalogserver.RestoreKey(e.StockTxID), e.StockTxID, items)
	switch {
	case err == nil, errors.Is(err, catalog.ErrDeductionNotFound):
		return nil
	case errors.Is(err, catalog.ErrInvalidStockInput), errors.Is(err, catalog.ErrIdempotencyKeyReused), errors.Is(err, catalog.ErrRestoreExceedsDeduction):
		return permanentError{err}
	}
	return err
}

type salesEvent struct {
	OrderNo string `json:"order_no"`
	Items   []struct {
		ProductID string `json:"product_id"`
		Quantity  number `json:"quantity"`
	} `json:"items"`
}

func (c Consumer) OrderSalesAccumulated(ctx context.Context, body []byte) error {
	var e salesEvent
	if err := json.Unmarshal(body, &e); err != nil {
		return permanentError{fmt.Errorf("catalogconsumer：order.sales.accumulated payload：%w", err)}
	}
	if e.OrderNo == "" {
		return invalid("catalogconsumer：order.sales.accumulated 缺 order_no")
	}
	items := make([]catalog.SalesItem, 0, len(e.Items))
	for _, it := range e.Items {
		q, ok := it.Quantity.positiveInt32()
		if it.ProductID == "" || !ok {
			continue
		}
		id, err := uuid.Parse(it.ProductID)
		if err != nil {
			return invalid("catalogconsumer：order.sales.accumulated product_id %q 不是 UUID", it.ProductID)
		}
		items = append(items, catalog.SalesItem{ProductID: id, Quantity: q})
	}
	if len(items) == 0 {
		return nil
	}
	err := c.Catalog.RecordSales(ctx, e.OrderNo, items)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, catalog.ErrProductNotFound), errors.Is(err, catalog.ErrInvalidInput):
		return permanentError{err}
	}
	return err
}
