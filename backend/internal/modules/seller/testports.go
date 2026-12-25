//go:build integration

package seller

import (
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/kyc"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
)

type (
	Ports        = ports
	Media        = model.Media
	RegistryPort = kyc.Registry
)

func PortsOf(d Deps) Ports { return portsOf(d) }

func NewWithPorts(p Ports) *Module { return newModule(p) }
