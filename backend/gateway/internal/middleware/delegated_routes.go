package middleware

import (
	"sort"
	"sync"

	"github.com/gin-gonic/gin"
)

var (
	delegatedRouteMu       sync.Mutex
	delegatedRouteRegistry = map[string]struct{}{}
)

func RegisterDelegatedRoute(method, fullPath string) {
	delegatedRouteMu.Lock()
	delegatedRouteRegistry[method+" "+fullPath] = struct{}{}
	delegatedRouteMu.Unlock()
}

func RegisteredDelegatedRoutes() []string {
	delegatedRouteMu.Lock()
	out := make([]string, 0, len(delegatedRouteRegistry))
	for k := range delegatedRouteRegistry {
		out = append(out, k)
	}
	delegatedRouteMu.Unlock()
	sort.Strings(out)
	return out
}

func IsDelegatedRoute(c *gin.Context) bool {
	full := c.FullPath()
	if full == "" {
		return false
	}
	delegatedRouteMu.Lock()
	_, ok := delegatedRouteRegistry[c.Request.Method+" "+full]
	delegatedRouteMu.Unlock()
	return ok
}
