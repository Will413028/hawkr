package response

import (
	"strconv"
	"time"

	"github.com/Will413028/hawkr/go-pkg/envelope"
	"github.com/gin-gonic/gin"
)

func OK(c *gin.Context, data interface{}) {
	envelope.OK(c, data)
}

func Err(c *gin.Context, httpStatus int, code int32, message string) {
	envelope.Err(c, httpStatus, code, message)
}

const retryAfterFloor = time.Second

func SetRateLimitHeaders(c *gin.Context, limit, remaining int, retryAfter time.Duration) {
	seconds := int(max(retryAfter, retryAfterFloor).Seconds())
	c.Header("Retry-After", strconv.Itoa(seconds))
	if limit > 0 {
		c.Header("X-RateLimit-Limit", strconv.Itoa(limit))
	}
	if remaining < 0 {
		remaining = 0
	}
	c.Header("X-RateLimit-Remaining", strconv.Itoa(remaining))
	c.Header("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(retryAfter).Unix(), 10))
}
