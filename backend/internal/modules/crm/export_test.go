//go:build integration

package crm

import (
	"github.com/Will413028/hawkr/backend/internal/modules/crm/internal/write"
)

func NewForTest(p Ports) *Module { return newModule(p) }

type (
	Ports  = ports
	Buyers = write.Buyers
	Stores = write.Stores
)

func PortsOf(d Deps) Ports { return portsOf(d) }
