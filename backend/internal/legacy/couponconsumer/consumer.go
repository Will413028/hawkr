package couponconsumer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
)

type Recorder interface {
	RecordOrderCompleted(ctx context.Context, storeID, buyerID int64) (recorded bool, err error)
}

type Consumer struct {
	Coupon Recorder
}

type permanentError struct{ error }

func invalid(format string, args ...any) error { return permanentError{fmt.Errorf(format, args...)} }

func isPermanent(err error) bool {
	var p permanentError
	return errors.As(err, &p)
}

type orderCompletedEvent struct {
	BuyerID string `json:"buyer_id"`
	StoreID string `json:"store_id"`
}

func positiveID(field, v string) (int64, error) {
	id, err := strconv.ParseInt(v, 10, 64)
	if err != nil || id <= 0 {
		return 0, invalid("couponconsumer：order.completed %s 不是正整數", field)
	}
	return id, nil
}

func (c Consumer) OrderCompleted(ctx context.Context, body []byte) error {
	var e orderCompletedEvent
	if err := json.Unmarshal(body, &e); err != nil {
		return permanentError{fmt.Errorf("couponconsumer：order.completed payload：%w", err)}
	}
	buyerID, err := positiveID("buyer_id", e.BuyerID)
	if err != nil {
		return err
	}
	storeID, err := positiveID("store_id", e.StoreID)
	if err != nil {
		return err
	}
	_, err = c.Coupon.RecordOrderCompleted(ctx, storeID, buyerID)
	return err
}
