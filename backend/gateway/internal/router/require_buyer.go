package router

import (
	"github.com/Will413028/hawkr/gateway/internal/middleware"
	"github.com/Will413028/hawkr/gateway/internal/response"
	"github.com/gin-gonic/gin"
)

func requireBuyer() gin.HandlerFunc {
	return func(c *gin.Context) {
		if middleware.SkipRoleCheck {
			c.Next()
			return
		}
		accountType, _ := c.Get("accountType")
		code, _ := accountType.(int)
		if !middleware.IsBuyer(code) {
			response.Forbidden(c, "buyer access required")
			c.Abort()
			return
		}
		c.Next()
	}
}
