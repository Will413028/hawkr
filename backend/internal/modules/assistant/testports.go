//go:build integration

package assistant

import "github.com/Will413028/hawkr/backend/internal/modules/assistant/internal/buyeragent"

type (
	Ports       = ports
	OrderReader = buyeragent.Orders
)

func PortsOf(d Deps) Ports { return portsOf(d) }

func NewWithPorts(p Ports) *Module { return newModule(p) }
