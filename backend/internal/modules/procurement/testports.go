//go:build integration

package procurement

import (
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/candidate"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/run"
)

type (
	Ports           = ports
	JobQueue        = run.JobQueue
	ProductSearcher = candidate.Searcher
)

func PortsOf(d Deps) Ports { return portsOf(d) }

func WorkerPortsOf(d WorkerDeps) Ports { return workerPortsOf(d) }

func SubscriberPortsOf(d SubscriberDeps) Ports { return subscriberPortsOf(d) }

func NewWithPorts(p Ports) *Module { return newModule(p) }
