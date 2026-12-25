//go:build integration

package notification

import "github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"

type Ports = ports

func PortsOf(d Deps) Ports { return portsOf(d) }

func NewWithPorts(p Ports) *Module { return newModule(p, registry.Registry{}) }
