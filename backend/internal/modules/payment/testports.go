//go:build integration

package payment

import (
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/account"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/charge"
)

type (
	Ports          = ports
	CollectionPort = account.Provider
	ChargePort     = charge.Provider
)

func PortsOf(d Deps) Ports { return portsOf(d) }

func NewWithPorts(p Ports) *Module { return newModule(p) }
