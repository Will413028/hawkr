package response

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/Will413028/hawkr/gateway/internal/bizcarrier"
	"github.com/Will413028/hawkr/go-pkg/envelope"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

type Envelope = envelope.Envelope

type PageData = envelope.PageData

func writeBizEnvelope(c *gin.Context, code int32, message string, data interface{}) {
	c.JSON(http.StatusOK, Envelope{
		Code:    code,
		Message: message,
		Data:    data,
		TraceID: envelope.ExtractTraceID(c),
	})
}

func guard(c *gin.Context, emittedCode int32, data interface{}) bool {
	code, msg, rewrite := bizcarrier.Emit(c, emittedCode)
	if !rewrite {
		return false
	}
	writeBizEnvelope(c, code, msg, data)
	return true
}

func guardNonSuccess(c *gin.Context) {
	bizcarrier.EmitNonSuccess(c)
}

func OK(c *gin.Context, data interface{}) {
	if guard(c, 0, data) {
		return
	}
	envelope.OK(c, data)
}

func OKProto(c *gin.Context, msg proto.Message) {
	if guard(c, 0, ProtoToRaw(msg)) {
		return
	}
	envelope.OKProto(c, msg)
}

func Page(c *gin.Context, records interface{}, total, page, pageSize string) {
	if guard(c, 0, PageData{
		Records:  records,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}) {
		return
	}
	envelope.Page(c, records, total, page, pageSize)
}

func Err(c *gin.Context, httpStatus int, code int32, message string) {
	if guard(c, code, nil) {
		return
	}
	envelope.Err(c, httpStatus, code, message)
}

func BadRequest(c *gin.Context, message string) {
	if guard(c, 400, nil) {
		return
	}
	envelope.BadRequest(c, message)
}

type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func BadRequestFields(c *gin.Context, message string, fields []FieldError) {
	if guard(c, http.StatusBadRequest, nil) {
		return
	}
	c.JSON(http.StatusBadRequest, Envelope{
		Code:    http.StatusBadRequest,
		Message: message,
		Data:    gin.H{"fieldErrors": fields},
		TraceID: envelope.ExtractTraceID(c),
	})
}

func Unauthorized(c *gin.Context) {
	if guard(c, 401, nil) {
		return
	}
	envelope.Unauthorized(c)
}

func AbortUnauthorized(c *gin.Context, message string) {
	c.Abort()
	if guard(c, 401, nil) {
		return
	}
	envelope.AbortUnauthorized(c, message)
}

func AbortForbidden(c *gin.Context, message string) {
	c.Abort()
	if guard(c, 403, nil) {
		return
	}
	envelope.Forbidden(c, message)
}

func Forbidden(c *gin.Context, message string) {
	if guard(c, 403, nil) {
		return
	}
	envelope.Forbidden(c, message)
}

func NotFound(c *gin.Context, message string) {
	if guard(c, 404, nil) {
		return
	}
	envelope.NotFound(c, message)
}

func ServiceUnavailable(c *gin.Context, service string) {
	if guard(c, 503, nil) {
		return
	}
	envelope.ServiceUnavailable(c, service)
}

func BizDeny(c *gin.Context, code int32, message string) {
	if guard(c, code, nil) {
		return
	}
	c.JSON(http.StatusConflict, Envelope{
		Code:      code,
		Message:   message,
		MessageZh: message,
		TraceID:   envelope.ExtractTraceID(c),
	})
}

func Biz(c *gin.Context, code int32, message string, data interface{}) {
	if guard(c, code, data) {
		return
	}
	writeBizEnvelope(c, code, message, data)
}

const ConnCapRetryAfter = 10 * time.Second

func SetRateLimitHeaders(c *gin.Context, limit, remaining int, retryAfter time.Duration) {
	seconds := int(retryAfter.Seconds())
	if seconds < 1 {
		seconds = 1
	}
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

func TooManyRequests(c *gin.Context, message string) {
	SetRateLimitHeaders(c, 0, 0, ConnCapRetryAfter)
	Err(c, http.StatusTooManyRequests, 429, message)
}

const CacheControlPrivateNoStore = "private, no-store"

func GrpcResult(c *gin.Context, code int32, message string, data interface{}) {
	if guard(c, code, data) {
		return
	}
	envelope.GrpcResult(c, code, message, data)
}

func GrpcErr(c *gin.Context, service string, err error) {
	guardNonSuccess(c)
	if st, ok := grpcstatus.FromError(err); ok {
		switch st.Code() {
		case codes.PermissionDenied:
			if writeBizCodeEnvelopeMapped(c, http.StatusForbidden, st.Message()) {
				return
			}
		case codes.InvalidArgument:
			if writeBizCodeEnvelopeMapped(c, http.StatusBadRequest, st.Message()) {
				return
			}
		case codes.FailedPrecondition:
			if writeBizCodeEnvelopeMapped(c, http.StatusConflict, st.Message()) {
				return
			}
		case codes.NotFound:
			if writeBizCodeEnvelopeMapped(c, http.StatusNotFound, st.Message()) {
				return
			}
		case codes.ResourceExhausted:
			if writeBizCodeEnvelopeMapped(c, http.StatusTooManyRequests, st.Message()) {
				return
			}
		}
	}
	envelope.GrpcErr(c, service, err)
}

func GrpcDomainErr(c *gin.Context, service string, err error) {

	GrpcErr(c, service, err)
}

func ProtoToRaw(msg proto.Message) json.RawMessage { return envelope.ProtoToRaw(msg) }
