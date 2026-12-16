package handler

import (
	"github.com/Will413028/hawkr/gateway/internal/response"
	"github.com/gin-gonic/gin"
)

func (h *Holder) DelegatedStorefrontUnavailable(c *gin.Context) {
	response.ServiceUnavailable(c, "storefront")
}
