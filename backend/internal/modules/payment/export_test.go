package payment

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/charge"
)

func (m *Module) CheckEarnings(ctx context.Context) (int, error) { return m.charges.CheckEarnings(ctx) }

func NewForTest(p ports) *Module { return newModule(p) }

type (
	Ports      = ports
	ChargePort = charge.Provider
)

func PortsOf(d Deps) Ports { return portsOf(d) }
