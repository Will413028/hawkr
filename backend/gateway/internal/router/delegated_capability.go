package router

import (
	"sort"
	"sync"

	"github.com/Will413028/hawkr/gateway/internal/middleware"
	"github.com/gin-gonic/gin"
)

var (
	adminNoAuthMu       sync.Mutex
	adminNoAuthRegistry = map[string]struct{}{}
)

func registerAdminNoAuth(method, path string) {
	adminNoAuthMu.Lock()
	adminNoAuthRegistry[method+" "+path] = struct{}{}
	adminNoAuthMu.Unlock()
}

func registeredAdminNoAuth() []string {
	adminNoAuthMu.Lock()
	out := make([]string, 0, len(adminNoAuthRegistry))
	for k := range adminNoAuthRegistry {
		out = append(out, k)
	}
	adminNoAuthMu.Unlock()
	sort.Strings(out)
	return out
}

func credentialHandle(g *gin.RouterGroup, method, relPath string, h gin.HandlerFunc) {
	full := ginJoinPath(g.BasePath(), relPath)
	registerAdminNoAuth(method, full)
	middleware.RegisterDelegatedRoute(method, full)
	g.Handle(method, relPath, h)
}
