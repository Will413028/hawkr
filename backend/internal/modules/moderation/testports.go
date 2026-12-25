//go:build integration

package moderation

type Ports = ports

func PortsOf(d Deps) Ports { return portsOf(d) }

func NewWithPorts(p Ports) *Module { return newModule(p) }
