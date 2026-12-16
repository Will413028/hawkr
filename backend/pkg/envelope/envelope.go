package envelope

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

type Envelope struct {
	Data      interface{} `json:"data,omitempty"`
	Message   string      `json:"message"`
	MessageZh string      `json:"messageZh,omitempty"`
	TraceID   string      `json:"traceId,omitempty"`
	Code      int32       `json:"code"`
}

var bizMsgRE = regexp.MustCompile(`^\[(\d+)\]\s*(.*)$`)

func parseBizMessage(msg string) (int32, string) {
	m := bizMsgRE.FindStringSubmatch(msg)
	if m == nil {
		return 0, ""
	}
	n, err := strconv.ParseInt(m[1], 10, 32)
	if err != nil {
		return 0, ""
	}
	return int32(n), m[2]
}

func ParseBizMessage(msg string) (int32, string) { return parseBizMessage(msg) }

type PageData struct {
	Records  interface{} `json:"records"`
	Total    string      `json:"total"`
	Page     string      `json:"page"`
	PageSize string      `json:"pageSize"`
}

func OK(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, Envelope{Code: 0, Message: "success", Data: data})
}

func OKProto(c *gin.Context, msg proto.Message) { OK(c, ProtoToRaw(msg)) }

func Page(c *gin.Context, records interface{}, total, page, pageSize string) {
	c.JSON(http.StatusOK, Envelope{
		Code:    0,
		Message: "success",
		Data: PageData{
			Records:  records,
			Total:    total,
			Page:     page,
			PageSize: pageSize,
		},
	})
}

func Err(c *gin.Context, httpStatus int, code int32, message string) {
	c.JSON(httpStatus, Envelope{
		Code:    code,
		Message: message,
		TraceID: ExtractTraceID(c),
	})
}

func BadRequest(c *gin.Context, message string) {
	Err(c, http.StatusBadRequest, 400, message)
}

func Unauthorized(c *gin.Context) {
	Err(c, http.StatusUnauthorized, 401, "unauthorized")
}

func AbortUnauthorized(c *gin.Context, message string) {
	c.AbortWithStatusJSON(http.StatusUnauthorized, Envelope{
		Code:    401,
		Message: message,
		TraceID: ExtractTraceID(c),
	})
}

func Forbidden(c *gin.Context, message string) {
	Err(c, http.StatusForbidden, 403, message)
}

func NotFound(c *gin.Context, message string) {
	Err(c, http.StatusNotFound, 404, message)
}

func ServiceUnavailable(c *gin.Context, service string) {
	Err(c, http.StatusServiceUnavailable, 503, service+" service unavailable")
}

func GrpcResult(c *gin.Context, code int32, message string, data interface{}) {
	if code != 0 {
		c.JSON(http.StatusOK, Envelope{
			Code:    code,
			Message: message,
			TraceID: ExtractTraceID(c),
		})
		return
	}
	c.JSON(http.StatusOK, Envelope{Code: 0, Message: "success", Data: data})
}

func writeBizCodeEnvelopeIfPrefixed(c *gin.Context, httpStatus int, msg string) bool {
	bizCode, bizMsg := parseBizMessage(msg)
	if bizCode <= 0 {
		return false
	}
	c.JSON(httpStatus, Envelope{
		Code:      bizCode,
		Message:   bizMsg,
		MessageZh: bizMsg,
		TraceID:   ExtractTraceID(c),
	})
	return true
}

func GrpcErr(c *gin.Context, service string, err error) {
	st, ok := grpcstatus.FromError(err)
	if !ok {
		ServiceUnavailable(c, service)
		return
	}
	switch st.Code() {
	case codes.Unauthenticated:
		Unauthorized(c)
	case codes.PermissionDenied:
		Forbidden(c, st.Message())
	case codes.NotFound:
		if writeBizCodeEnvelopeIfPrefixed(c, http.StatusNotFound, st.Message()) {
			return
		}
		NotFound(c, st.Message())
	case codes.InvalidArgument:
		BadRequest(c, st.Message())
	case codes.AlreadyExists:
		Err(c, http.StatusConflict, 409, st.Message())
	case codes.FailedPrecondition:
		if writeBizCodeEnvelopeIfPrefixed(c, http.StatusConflict, st.Message()) {
			return
		}
		Err(c, http.StatusConflict, 409, st.Message())
	case codes.Aborted:
		Err(c, http.StatusConflict, 409, st.Message())
	case codes.ResourceExhausted:
		if writeBizCodeEnvelopeIfPrefixed(c, http.StatusTooManyRequests, st.Message()) {
			return
		}
		Err(c, http.StatusTooManyRequests, 429, st.Message())
	case codes.Internal:
		Err(c, http.StatusInternalServerError, 500, st.Message())
	case codes.Unavailable, codes.DeadlineExceeded:
		msg := st.Message()
		if msg == "" {
			msg = service + " service unavailable"
		}
		Err(c, http.StatusServiceUnavailable, 503, msg)
	case codes.Canceled:
		if c.Request.Context().Err() != nil {
			Err(c, 499, 499, service+" request canceled by client")
			return
		}
		ServiceUnavailable(c, service)
	default:
		ServiceUnavailable(c, service)
	}
}

func GrpcDomainErr(c *gin.Context, service string, err error) {
	GrpcErr(c, service, err)
}

var protoMarshaler = protojson.MarshalOptions{EmitUnpopulated: true}

func ProtoToRaw(msg proto.Message) json.RawMessage {
	b, err := protoMarshaler.Marshal(msg)
	if err != nil {
		return nil
	}
	return b
}

func ExtractTraceID(c *gin.Context) string {
	if tid, exists := c.Get("trace_id"); exists {
		if s, ok := tid.(string); ok && s != "" {
			return s
		}
	}
	if tid := c.GetHeader("x-trace-id"); tid != "" {
		return tid
	}
	if tid := c.GetHeader("x-request-id"); tid != "" {
		return tid
	}
	return ""
}
