package middleware

import (
	"strconv"

	"github.com/Will413028/hawkr/gateway/internal/buyerid"
	"github.com/Will413028/hawkr/gateway/internal/response"
	"github.com/Will413028/hawkr/gateway/internal/storeid"
	pkgidentity "github.com/Will413028/hawkr/go-pkg/identity"
	"github.com/gin-gonic/gin"
)

const (
	BuyerIDHeader = "x-buyer-id"
	StoreIDHeader = "x-store-id"
)

func InjectBuyerIDHeader(r *buyerid.Resolver) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Header.Del(BuyerIDHeader)
		accountID, ok := accountIDFromContext(c)
		if !ok {
			response.AbortUnauthorized(c, "unauthorized")
			return
		}
		if r == nil {
			response.BadRequest(c, "buyer identity unavailable")
			c.Abort()
			return
		}
		buyerID, err := r.CurrentBuyerID(c.Request.Context(), pkgidentity.AccountID(accountID))
		if err != nil {
			response.BadRequest(c, "buyer identity unavailable")
			c.Abort()
			return
		}
		c.Request.Header.Set(BuyerIDHeader, strconv.FormatInt(int64(buyerID), 10))
		c.Next()
	}
}

func InjectStoreIDHeader(r *storeid.Resolver) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Header.Del(StoreIDHeader)
		accountID, ok := accountIDFromContext(c)
		if !ok {
			response.AbortUnauthorized(c, "unauthorized")
			return
		}
		if r == nil {
			response.Forbidden(c, "seller access required")
			c.Abort()
			return
		}
		storeID, err := r.CurrentStoreID(c.Request.Context(), pkgidentity.AccountID(accountID))
		if err != nil {
			response.Forbidden(c, "seller access required")
			c.Abort()
			return
		}
		c.Request.Header.Set(StoreIDHeader, strconv.FormatInt(int64(storeID), 10))
		c.Next()
	}
}

func accountIDFromContext(c *gin.Context) (int64, bool) {
	v, exists := c.Get("accountId")
	if !exists {
		return 0, false
	}
	switch id := v.(type) {
	case int64:
		return id, id != 0
	case int:
		return int64(id), id != 0
	case float64:
		return int64(id), id != 0
	case string:
		n, err := strconv.ParseInt(id, 10, 64)
		return n, err == nil && n != 0
	default:
		return 0, false
	}
}
