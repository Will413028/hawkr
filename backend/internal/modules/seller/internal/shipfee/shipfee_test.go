package shipfee

import (
	"context"
	"errors"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func i64(v int64) *int64 { return &v }

func TestValidateReportsEveryInvalidField(t *testing.T) {
	ctx := context.Background()
	for _, ok := range []model.ShippingFeeRule{
		{FlatFee: 0, HandlingDays: 1},
		{FlatFee: 60, FreeShippingThreshold: i64(1), HandlingDays: 7},
		{FlatFee: 60, HandlingDays: 3},
	} {
		if err := Validate(ctx, ok); err != nil {
			t.Errorf("%+v：%v", ok, err)
		}
	}
	err := Validate(ctx, model.ShippingFeeRule{FlatFee: -1, FreeShippingThreshold: i64(0), HandlingDays: 8})
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindInvalidInput {
		t.Fatalf("err=%v", err)
	}
	fields := map[string]bool{}
	for _, v := range ae.FieldViolations() {
		fields[v.Field] = true
	}
	if len(fields) != 3 || !fields["FlatFee"] || !fields["FreeShippingThreshold"] || !fields["HandlingDays"] {
		t.Fatalf("violations=%v", ae.FieldViolations())
	}
	err = Validate(ctx, model.ShippingFeeRule{FlatFee: 0, FreeShippingThreshold: i64(500), HandlingDays: 3})
	ae = nil
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindInvalidInput || len(ae.FieldViolations()) != 1 || ae.FieldViolations()[0].Field != "FreeShippingThreshold" {
		t.Fatalf("threshold with zero fee violations=%v err=%v", ae, err)
	}
	err = Validate(ctx, model.ShippingFeeRule{FlatFee: 0, FreeShippingThreshold: i64(0), HandlingDays: 3})
	ae = nil
	if !errors.As(err, &ae) || len(ae.FieldViolations()) != 1 || ae.FieldViolations()[0].Field != "FreeShippingThreshold" {
		t.Fatalf("zero threshold with zero fee violations=%v err=%v", ae, err)
	}
	for _, days := range []int32{0, 8, -1} {
		if Validate(ctx, model.ShippingFeeRule{HandlingDays: days}) == nil {
			t.Errorf("處理天數 %d 要被拒絕", days)
		}
	}
}
