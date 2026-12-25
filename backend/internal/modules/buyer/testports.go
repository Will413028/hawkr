//go:build integration

package buyer

import "github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/model"

type (
	Ports = ports
	Media = model.Media
)

func PortsOf(d Deps) Ports { return portsOf(d) }

func NewWithPorts(p Ports) *Module { return newModule(p) }
