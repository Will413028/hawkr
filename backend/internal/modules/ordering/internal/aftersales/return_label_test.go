package aftersales

import (
	"errors"
	"slices"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func violatedFields(err error) []string {
	var e *apperr.Error
	if !errors.As(err, &e) {
		return nil
	}
	var out []string
	for _, v := range e.FieldViolations() {
		out = append(out, v.Field)
	}
	return out
}

func TestReturnShippingPayerFollowsTheReason(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		reason model.ReturnReasonCode
		chosen model.ReturnShippingPayer
		want   model.ReturnShippingPayer
	}{
		"seller fault defaults to seller": {model.ReturnReasonDefective, "", model.ShippingPaidBySeller},
		"seller fault refuses the buyer":  {model.ReturnReasonWrongItem, model.ShippingPaidByBuyer, ""},
		"change of mind, buyer":           {model.ReturnReasonChangeOfMind, model.ShippingPaidByBuyer, model.ShippingPaidByBuyer},
		"change of mind, seller":          {model.ReturnReasonChangeOfMind, model.ShippingPaidBySeller, model.ShippingPaidBySeller},
		"other needs a choice":            {model.ReturnReasonOther, "", ""},
	} {
		got, err := returnShippingPayer(uitext.ZhTW, tc.reason, tc.chosen)
		if got != tc.want || (tc.want == "") != slices.Equal(violatedFields(err), []string{"shipping_payer"}) {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}

func TestReturnLabelIsRequiredExactlyWhenTheSellerPays(t *testing.T) {
	t.Parallel()
	label := &ReturnLabelInput{}
	for name, tc := range map[string]struct {
		payer model.ReturnShippingPayer
		label *ReturnLabelInput
		ok    bool
	}{
		"seller with label":   {model.ShippingPaidBySeller, label, true},
		"seller without":      {model.ShippingPaidBySeller, nil, false},
		"buyer without label": {model.ShippingPaidByBuyer, nil, true},
		"buyer with label":    {model.ShippingPaidByBuyer, label, false},
	} {
		err := checkReturnLabelPresence(uitext.ZhTW, tc.payer, tc.label)
		if (err == nil) != tc.ok || (!tc.ok && !slices.Equal(violatedFields(err), []string{"return_label"})) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestReturnShipmentComesFromTheLabelWhenThereIsOne(t *testing.T) {
	t.Parallel()
	code, tracking := "BLACK_CAT", "LABEL-1"
	labelled := store.LockReturnRequestRow{ReturnCarrierCode: &code, ReturnTrackingNo: &tracking}
	got, err := returnShipment(uitext.ZhTW, labelled, ShipReturnInput{})
	if err != nil || got.CarrierCode != &code || got.TrackingNo != &tracking {
		t.Fatalf("labelled = %+v, %v", got, err)
	}
	_, err = returnShipment(uitext.ZhTW, labelled, ShipReturnInput{Carrier: model.CarrierBlackCat, CarrierName: "x", TrackingNo: "mine"})
	if !slices.Equal(violatedFields(err), []string{"carrier", "carrier_name", "tracking_no"}) {
		t.Fatalf("labelled with input = %v", err)
	}
	if _, err := returnShipment(uitext.ZhTW, store.LockReturnRequestRow{}, ShipReturnInput{}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("unlabelled without input = %v", err)
	}
	got, err = returnShipment(uitext.ZhTW, store.LockReturnRequestRow{}, ShipReturnInput{Carrier: model.CarrierBlackCat, TrackingNo: "mine"})
	if err != nil || *got.TrackingNo != "mine" || *got.CarrierCode != string(model.CarrierBlackCat) {
		t.Fatalf("unlabelled = %+v, %v", got, err)
	}
}
