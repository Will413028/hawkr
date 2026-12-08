package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"

	"github.com/Will413028/hawkr/gateway/internal/response"
	pkgconfig "github.com/Will413028/hawkr/go-pkg/config"
	pkglogger "github.com/Will413028/hawkr/go-pkg/logger"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type UpstreamFailureStatus int

const (
	FailClientFacing UpstreamFailureStatus = http.StatusFailedDependency
)

const upstreamFailureMessage = "服務暫時無法使用，請稍後再試"

func writeUpstreamFailureEnvelope(w http.ResponseWriter, r *http.Request, status UpstreamFailureStatus, err error) {
	traceID := proxyTraceID(w, r)

	ctx := context.Background()
	method, path := "", ""
	if r != nil {
		ctx = r.Context()
		method, path = r.Method, r.URL.Path
	}
	pkglogger.Error(ctx, "[Proxy] upstream unreachable",
		zap.Int("status", int(status)),
		zap.String("method", method),
		zap.String("path", path),
		zap.String("traceId", traceID),
		zap.Error(err))

	code := int32(status)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(int(status))
	body, mErr := json.Marshal(response.Envelope{
		Code:    code,
		Message: upstreamFailureMessage,
		TraceID: traceID,
	})
	if mErr != nil {
		body = []byte(`{"code":` + strconv.Itoa(int(status)) + `,"message":"` + upstreamFailureMessage + `"}`)
	}
	_, _ = w.Write(body)
}

func proxyTraceID(w http.ResponseWriter, r *http.Request) string {
	if tid := w.Header().Get("x-trace-id"); tid != "" {
		return tid
	}
	if r == nil {
		return ""
	}
	if tid := r.Header.Get("x-trace-id"); tid != "" {
		return tid
	}
	return r.Header.Get("x-request-id")
}

type ServiceConfig struct {
	Name   string
	Host   string
	Port   string
	Prefix string
}

var services = map[string]ServiceConfig{
	"product": {
		Name:   "product-service",
		Host:   getEnvOrDefault("PRODUCT_SERVICE_HOST", "127.0.0.1"),
		Port:   getEnvOrDefault("PRODUCT_SERVICE_PORT", "9912"),
		Prefix: "",
	},
	"order": {
		Name:   "order-service",
		Host:   getEnvOrDefault("ORDER_SERVICE_HOST", "127.0.0.1"),
		Port:   getEnvOrDefault("ORDER_SERVICE_PORT", "9914"),
		Prefix: "",
	},
	"aftersales": {
		Name:   "aftersales-service",
		Host:   getEnvOrDefault("AFTERSALES_SERVICE_HOST", "127.0.0.1"),
		Port:   getEnvOrDefault("AFTERSALES_SERVICE_PORT", "9922"),
		Prefix: "",
	},
	"invoice": {
		Name:   "invoice-service",
		Host:   getEnvOrDefault("INVOICE_SERVICE_HOST", "127.0.0.1"),
		Port:   getEnvOrDefault("INVOICE_SERVICE_FILE_PORT", "10042"),
		Prefix: "",
	},
}

func getEnvOrDefault(key, defaultVal string) string {
	return pkgconfig.GetEnvOrDefault(key, defaultVal)
}

func mustParseTarget(serviceName string, config ServiceConfig) *url.URL {
	raw := "http://" + config.Host + ":" + config.Port
	targetURL, err := url.Parse(raw)
	if err != nil {
		panic(fmt.Sprintf(
			"proxy: service %q 的上游位址無法解析: %q (host=%q port=%q): %v",
			serviceName, raw, config.Host, config.Port, err))
	}
	if targetURL == nil {
		panic(fmt.Sprintf(
			"proxy: service %q 的上游位址解析後為 nil: %q (host=%q port=%q)",
			serviceName, raw, config.Host, config.Port))
	}
	return targetURL
}

func CreateProxy(serviceName string, onUpstreamFailure UpstreamFailureStatus) gin.HandlerFunc {
	config, ok := services[serviceName]
	if !ok {
		return func(c *gin.Context) {
			response.NotFound(c, "service not found")
		}
	}

	targetURL := mustParseTarget(serviceName, config)

	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(targetURL)
			r.SetXForwarded()

			path := r.Out.URL.Path
			if strings.HasPrefix(path, "/api/v1/") {
				path = strings.TrimPrefix(path, "/api/v1")
			} else if strings.HasPrefix(path, "/api/") {
				path = strings.TrimPrefix(path, "/api")
			}
			r.Out.URL.Path = path

			r.Out.Host = targetURL.Host
		},
	}

	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		writeUpstreamFailureEnvelope(w, r, onUpstreamFailure, err)
	}

	return func(c *gin.Context) {
		if accountId, exists := c.Get("accountId"); exists {
			c.Request.Header.Set("x-account-id", fmt.Sprintf("%v", accountId))
		}
		if accountType, exists := c.Get("accountType"); exists {
			c.Request.Header.Set("x-account-type", fmt.Sprintf("%v", accountType))
			pkglogger.Info(c.Request.Context(), "[Proxy] injecting account type",
				zap.String("method", c.Request.Method), zap.String("path", c.Request.URL.Path), zap.Any("accountType", accountType))
		}
		proxy.ServeHTTP(c.Writer, c.Request)
	}
}

func GetServiceConfig(name string) (ServiceConfig, bool) {
	config, ok := services[name]
	return config, ok
}

type PathOverride struct {
	Handler    gin.HandlerFunc
	PathPrefix string
}
