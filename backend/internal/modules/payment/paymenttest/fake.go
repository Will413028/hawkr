package paymenttest

import (
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/account"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/charge"
)

type (
	Fake       = account.Fake
	ChargeFake = charge.Fake
)

func NewFake() *Fake { return account.NewFake() }

func NewChargeFake() *ChargeFake { return charge.NewFake() }

func Provider(f *Fake) *payment.Provider { return account.SupplierOf(f) }

func ChargeProvider(f *ChargeFake) *payment.ChargeProvider { return charge.SupplierOf(f) }

type stripeNamedCharge struct{ *charge.Fake }

func (stripeNamedCharge) Name() string { return charge.StripeName }

func StripeNamedChargeProvider(f *ChargeFake) *payment.ChargeProvider {
	return charge.SupplierOf(stripeNamedCharge{Fake: f})
}
