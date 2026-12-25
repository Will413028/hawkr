//go:build integration

package offboarding

import "github.com/Will413028/hawkr/backend/internal/modules/offboarding/internal/request"

type (
	Ports    = ports
	Orders   = orders
	Ordering = request.Ordering
)

func PortsOf(d Deps) Ports { return portsOf(d) }

func NewWithPorts(p Ports) *Module { return newModule(p) }
