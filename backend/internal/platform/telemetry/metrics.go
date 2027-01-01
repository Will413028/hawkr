package telemetry

import (
	"go.opentelemetry.io/otel/semconv/v1.45.0/processconv"
	"go.opentelemetry.io/otel/semconv/v1.45.0/rpcconv"
)

type Metric struct {
	Name      string
	Unit      string
	Histogram bool
	Counter   bool
}

const jobCountUnit = "{job}"

var (
	ProcessUptime         = Metric{Name: processconv.UptimeObservable{}.Name(), Unit: processconv.UptimeObservable{}.Unit()}
	RPCServerCallDuration = Metric{Name: rpcconv.ServerCallDuration{}.Name(), Unit: rpcconv.ServerCallDuration{}.Unit(), Histogram: true}
	RPCUnaryRequests      = Metric{Name: "hawkr.rpc.unary.requests", Unit: "{request}", Counter: true}
	JobsDiscarded         = Metric{Name: "hawkr.jobs.discarded", Unit: jobCountUnit}
	JobsRetryable         = Metric{Name: "hawkr.jobs.retryable", Unit: jobCountUnit}
	JobsOldestAge         = Metric{Name: "hawkr.jobs.oldest_available.age", Unit: "s"}
)

func Metrics() []Metric {
	return []Metric{ProcessUptime, RPCServerCallDuration, RPCUnaryRequests, JobsDiscarded, JobsRetryable, JobsOldestAge}
}

const (
	AttrRPCStreaming = "hawkr.rpc.streaming"
	AttrRPCOutcome   = "outcome"
	AttrClient       = "client"
	OutcomeOK        = "ok"
	OutcomeError     = "error"
	AttrJobKind      = "kind"
	AttrJobQueue     = "queue"
)
