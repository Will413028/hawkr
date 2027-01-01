package telemetry

import (
	"go.opentelemetry.io/otel/semconv/v1.45.0/processconv"
	"go.opentelemetry.io/otel/semconv/v1.45.0/rpcconv"
)

type Metric struct {
	Name      string
	Unit      string
	Histogram bool
}

const jobCountUnit = "{job}"

var (
	ProcessUptime         = Metric{Name: processconv.UptimeObservable{}.Name(), Unit: processconv.UptimeObservable{}.Unit()}
	RPCServerCallDuration = Metric{Name: rpcconv.ServerCallDuration{}.Name(), Unit: rpcconv.ServerCallDuration{}.Unit(), Histogram: true}
	JobsDiscarded         = Metric{Name: "hawkr.jobs.discarded", Unit: jobCountUnit}
	JobsRetryable         = Metric{Name: "hawkr.jobs.retryable", Unit: jobCountUnit}
	JobsOldestAge         = Metric{Name: "hawkr.jobs.oldest_available.age", Unit: "s"}
)

func Metrics() []Metric {
	return []Metric{ProcessUptime, RPCServerCallDuration, JobsDiscarded, JobsRetryable, JobsOldestAge}
}

const (
	AttrRPCStreaming = "hawkr.rpc.streaming"
	AttrJobKind      = "kind"
	AttrJobQueue     = "queue"
)
