package charge

import (
	"errors"
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
)

var ErrAnomaly = fmt.Errorf("%w：provider 的快照與付款列不一致", ErrPermanent)

var errUnknownState = errors.New("charge: provider 回了不認得的 PaymentIntent 狀態")

func Next(cur model.PaymentStatus, snap Snapshot) (next model.PaymentStatus, keep bool, err error) {
	if !snap.State.Valid() {
		return cur, false, errUnknownState
	}
	switch cur {
	case model.PaymentSucceeded:
		return cur, snap.State != StateSucceeded, nil
	case model.PaymentCreateFailed, model.PaymentAnomaly:
		return cur, true, nil
	case model.PaymentCreating, model.PaymentAwaitingPayment, model.PaymentProcessing, model.PaymentCanceled:
	}
	switch snap.State {
	case StateAwaitingPayment:
		return model.PaymentAwaitingPayment, false, nil
	case StateProcessing:
		return model.PaymentProcessing, false, nil
	case StateSucceeded:
		return model.PaymentSucceeded, false, nil
	case StateCanceled:
		return model.PaymentCanceled, false, nil
	case StateUnknown:
	}
	return cur, false, errUnknownState
}
