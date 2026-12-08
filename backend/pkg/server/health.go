package server

import (
	"sort"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

type HealthController struct {
	server            *health.Server
	serviceNames      []string
	legacyReadyOnBind bool
}

func (h *HealthController) ServiceNames() []string {
	return append([]string(nil), h.serviceNames...)
}

func NewHealthController(serviceNames ...string) *HealthController {
	return newHealthController(serviceNames, false)
}

func newLegacyHealthController(serviceNames []string) *HealthController {
	return newHealthController(serviceNames, true)
}

func newHealthController(serviceNames []string, legacyReadyOnBind bool) *HealthController {
	names := make([]string, 0, len(serviceNames))
	seen := make(map[string]struct{}, len(serviceNames))
	for _, name := range serviceNames {
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	sort.Strings(names)

	controller := &HealthController{
		server:            health.NewServer(),
		serviceNames:      names,
		legacyReadyOnBind: legacyReadyOnBind,
	}
	controller.MarkNotReady()
	return controller
}

func (h *HealthController) Register(registrar grpc.ServiceRegistrar) {
	healthpb.RegisterHealthServer(registrar, h.server)
}

func (h *HealthController) MarkBound() {
	h.server.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	if h.legacyReadyOnBind {
		h.MarkReady()
	}
}

func (h *HealthController) MarkReady() {
	for _, name := range h.serviceNames {
		h.server.SetServingStatus(name, healthpb.HealthCheckResponse_SERVING)
	}
}

func (h *HealthController) MarkNotReady() {
	setHealthStatus(h.server, h.serviceNames, healthpb.HealthCheckResponse_NOT_SERVING)
}
