//go:build integration

package review

import (
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/write"
)

func NewForTest(p Ports) *Module { return newModule(p) }

type (
	Ports   = ports
	Media   = model.Media
	Orders  = model.Orders
	Catalog = model.Catalog
	Buyers  = write.Buyers
	Stores  = write.Stores
)

func PortsOf(d Deps) Ports { return portsOf(d) }
