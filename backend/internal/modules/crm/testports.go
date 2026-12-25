//go:build integration

package crm

import "github.com/Will413028/hawkr/backend/internal/modules/crm/internal/write"

type (
	Ports  = ports
	Buyers = write.Buyers
	Stores = write.Stores
)

func PortsOf(d Deps) Ports { return portsOf(d) }

func NewWithPorts(p Ports) *Module { return newModule(p) }
