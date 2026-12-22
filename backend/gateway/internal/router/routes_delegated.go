package router

import (
	"net/http"

	"github.com/Will413028/hawkr/gateway/internal/handler"
	"github.com/Will413028/hawkr/gateway/internal/middleware"
	"github.com/gin-gonic/gin"
)

func registerDelegatedOperationRoutes(adminNoAuth *gin.RouterGroup, h *handler.Holder) {
	credentialHandle(adminNoAuth, http.MethodGet, "/delegated-operations/current", h.GetCurrentDelegatedOperation)
	credentialHandle(adminNoAuth, http.MethodDelete, "/delegated-operations/current", h.EndCurrentDelegatedOperation)
	credentialHandle(adminNoAuth, http.MethodGet, "/delegated-operations/current/summary", h.GetCurrentDelegatedSessionSummary)

	handoffHandle(adminNoAuth, http.MethodPost, "/delegated-operations/handoff/redeem", h.RedeemDelegationHandoff)
}

func handoffHandle(g *gin.RouterGroup, method, relPath string, h gin.HandlerFunc) {
	full := ginJoinPath(g.BasePath(), relPath)
	registerAdminNoAuth(method, full)
	middleware.RegisterDelegatedRoute(method, full)
	g.Handle(method, relPath, h)
}
