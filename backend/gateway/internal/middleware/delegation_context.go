package middleware

import (
	"strconv"

	grpcclient "github.com/Will413028/hawkr/gateway/internal/grpc"
	accountpb "github.com/Will413028/hawkr/go-pkg/proto/account"
	"github.com/gin-gonic/gin"
)

const ctxDelegationSession = "delegationSession"

func SetDelegationSession(c *gin.Context, s *accountpb.OperationSessionSummary) {
	c.Set(ctxDelegationSession, s)

	adminID, err := strconv.ParseInt(s.GetActor().GetAdminId(), 10, 64)
	if err != nil || adminID <= 0 || c.Request == nil {
		return
	}
	ctx := grpcclient.WithAuthContext(c.Request.Context(), adminID, strconv.Itoa(AccountTypeAdmin))
	c.Request = c.Request.WithContext(ctx)
}

func DelegationSession(c *gin.Context) (*accountpb.OperationSessionSummary, bool) {
	v, exists := c.Get(ctxDelegationSession)
	if !exists {
		return nil, false
	}
	s, ok := v.(*accountpb.OperationSessionSummary)
	if !ok || s == nil {
		return nil, false
	}
	return s, true
}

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
