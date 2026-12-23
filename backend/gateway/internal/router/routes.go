package router

import (
	"github.com/Will413028/hawkr/gateway/internal/handler"
	"github.com/gin-gonic/gin"
)

func SetupRoutes(r *gin.Engine, h *handler.Holder) {
	registerInfraRoutes(r, h)

	v1 := r.Group(APIV1Path)
	registerHealthRoutes(v1, h)
	registerDevRoutes(v1.Group(PublicPath), h)

	registerDocsRoutes(r, h.Docs)
}
