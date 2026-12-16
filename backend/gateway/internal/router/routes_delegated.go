package router

import (
	"net/http"

	"github.com/Will413028/hawkr/gateway/internal/authz"
	"github.com/Will413028/hawkr/gateway/internal/handler"
	"github.com/Will413028/hawkr/gateway/internal/middleware"
	"github.com/gin-gonic/gin"
)

func registerDelegatedOperationRoutes(adminNoAuth *gin.RouterGroup, h *handler.Holder) {
	deps := newDelegationDeps(h)

	credentialHandle(adminNoAuth, http.MethodGet, "/delegated-operations/current", h.GetCurrentDelegatedOperation)
	credentialHandle(adminNoAuth, http.MethodDelete, "/delegated-operations/current", h.EndCurrentDelegatedOperation)
	credentialHandle(adminNoAuth, http.MethodGet, "/delegated-operations/current/summary", h.GetCurrentDelegatedSessionSummary)

	handoffHandle(adminNoAuth, http.MethodPost, "/delegated-operations/handoff/redeem", h.RedeemDelegationHandoff)

	sellers := "/sellers/:store_id"

	delegatedHandle(adminNoAuth, http.MethodGet, sellers+"/storefront", authz.AdminCapStorefrontRead, deps, h.DelegatedStorefrontUnavailable)
	delegatedHandle(adminNoAuth, http.MethodPatch, sellers+"/storefront", authz.AdminCapStorefrontWrite, deps, h.DelegatedStorefrontUnavailable)
	delegatedHandle(adminNoAuth, http.MethodPost, sellers+"/storefront/logo", authz.AdminCapStorefrontWrite, deps, h.DelegatedStorefrontUnavailable)
	delegatedHandle(adminNoAuth, http.MethodPost, sellers+"/storefront/cover", authz.AdminCapStorefrontWrite, deps, h.DelegatedStorefrontUnavailable)

	delegatedHandle(adminNoAuth, http.MethodGet, sellers+"/orders", authz.AdminCapOrdersRead, deps, h.ListDelegatedOrders)
	delegatedHandle(adminNoAuth, http.MethodGet, sellers+"/orders/:order_no", authz.AdminCapOrdersRead, deps, h.GetDelegatedOrder)
	delegatedHandle(adminNoAuth, http.MethodGet, sellers+"/orders/:order_no/recipient-contact", authz.AdminCapOrdersRead, deps, h.RevealDelegatedRecipientContact)
}

func handoffHandle(g *gin.RouterGroup, method, relPath string, h gin.HandlerFunc) {
	full := ginJoinPath(g.BasePath(), relPath)
	registerAdminNoAuth(method, full)
	middleware.RegisterDelegatedRoute(method, full)
	g.Handle(method, relPath, h)
}
