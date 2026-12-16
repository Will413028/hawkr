package seller

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/payout"
)

func (m *Module) OnPayoutAccountChanged(ctx context.Context, e payment.PayoutAccountChanged) error {
	return m.payout.Apply(ctx, payout.Change{StoreID: e.StoreID, Provider: e.Provider, TransfersActive: e.TransfersActive, Fingerprints: e.BankFingerprints, At: e.OccurredAt})
}
