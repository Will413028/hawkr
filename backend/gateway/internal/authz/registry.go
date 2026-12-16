package authz

import (
	"sort"
	"sync"
)

var (
	registryMu sync.Mutex
	registry   = map[string]Capability{}
)

func routeKey(method, path string) string { return method + " " + path }

func Register(method, path string, cap Capability) {
	if !IsKnown(cap) {
		panic("authz.Register: unknown capability " + string(cap) + " for " + routeKey(method, path))
	}
	registryMu.Lock()
	registry[routeKey(method, path)] = cap
	registryMu.Unlock()
}

func LookupRoute(method, path string) (Capability, bool) {
	registryMu.Lock()
	cap, ok := registry[routeKey(method, path)]
	registryMu.Unlock()
	return cap, ok
}

var (
	adminRegistryMu sync.Mutex
	adminRegistry   = map[string]AdminCapability{}
)

func RegisterAdmin(method, path string, cap AdminCapability) {
	if !IsKnownAdmin(cap) {
		panic("authz.RegisterAdmin: unknown admin capability " + string(cap) + " for " + routeKey(method, path))
	}
	adminRegistryMu.Lock()
	adminRegistry[routeKey(method, path)] = cap
	adminRegistryMu.Unlock()
}

func LookupAdminRoute(method, path string) (AdminCapability, bool) {
	adminRegistryMu.Lock()
	cap, ok := adminRegistry[routeKey(method, path)]
	adminRegistryMu.Unlock()
	return cap, ok
}

type RegisteredAdminRoute struct {
	Method string
	Path   string
	Cap    AdminCapability
}

func RegisteredAdmin() []RegisteredAdminRoute {
	adminRegistryMu.Lock()
	out := make([]RegisteredAdminRoute, 0, len(adminRegistry))
	for k, cap := range adminRegistry {
		for i := 0; i < len(k); i++ {
			if k[i] == ' ' {
				out = append(out, RegisteredAdminRoute{Method: k[:i], Path: k[i+1:], Cap: cap})
				break
			}
		}
	}
	adminRegistryMu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		return out[i].Method < out[j].Method
	})
	return out
}

type RegisteredRoute struct {
	Method string
	Path   string
	Cap    Capability
}

func Registered() []RegisteredRoute {
	registryMu.Lock()
	out := make([]RegisteredRoute, 0, len(registry))
	for k, cap := range registry {
		for i := 0; i < len(k); i++ {
			if k[i] == ' ' {
				out = append(out, RegisteredRoute{Method: k[:i], Path: k[i+1:], Cap: cap})
				break
			}
		}
	}
	registryMu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		return out[i].Method < out[j].Method
	})
	return out
}
