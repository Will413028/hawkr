package middleware

import "github.com/gin-gonic/gin"

var DelegationReservedHeaders = []string{
	"X-Delegation-Session-Id",
	"X-Delegation-Capability",
	"X-Delegation-Audit-Id",
	"X-Acting-Store-Id",
	"X-Admin-Actor-Id",
}

func StripDelegationReservedHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		for _, h := range DelegationReservedHeaders {
			c.Request.Header.Del(h)
		}
		c.Next()
	}
}
