package bizcarrier

import (
	"context"
	"strconv"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"go.uber.org/zap"
)

type ctxKey struct{}

type pending struct {
	method string
	code   int32
	msg    string
}

type holder struct {
	mu      sync.Mutex
	arms    []pending
	emitted bool
}

func (h *holder) dropCodeLocked(code int32) bool {
	kept := h.arms[:0]
	hit := false
	for _, p := range h.arms {
		if p.code == code {
			hit = true
			continue
		}
		kept = append(kept, p)
	}
	h.arms = kept
	return hit
}

var (
	bizcodeSwallowedTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gateway_bizcode_swallowed_total",
			Help: "Non-zero business codes that reached a zero-code emitter and were rewritten by bizcarrier",
		},
		[]string{"code", "path"},
	)

	bizcodeEscapedTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gateway_bizcode_escaped_total",
			Help: "Non-zero business codes whose response bypassed internal/response entirely (detection only)",
		},
		[]string{"code", "path"},
	)

	bizcodeAcceptedTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gateway_bizcode_accepted_total",
			Help: "Non-zero business codes explicitly accepted by a handler via bizcarrier.Accept",
		},
		[]string{"code", "path"},
	)
)

func Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := &holder{}
		c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), ctxKey{}, h))

		defer func() {
			h.mu.Lock()
			arms := append([]pending(nil), h.arms...)
			emitted := h.emitted
			h.mu.Unlock()

			if len(arms) > 0 && !emitted {
				p := arms[0]
				label := strconv.FormatInt(int64(p.code), 10)
				bizcodeEscapedTotal.WithLabelValues(label, c.FullPath()).Inc()
				zap.L().Error("bizcarrier: business code escaped without passing through internal/response",
					zap.Int32("biz_code", p.code),
					zap.String("biz_method", p.method),
					zap.String("pending_codes", joinCodes(arms)),
					zap.String("path", c.FullPath()),
					zap.String("method", c.Request.Method),
					zap.Int("http_status", c.Writer.Status()),
				)
			}
		}()

		c.Next()
	}
}

func joinCodes(arms []pending) string {
	parts := make([]string, 0, len(arms))
	for _, p := range arms {
		parts = append(parts, strconv.FormatInt(int64(p.code), 10)+"@"+p.method)
	}
	return strings.Join(parts, ",")
}

func fromCtx(ctx context.Context) *holder {
	if ctx == nil {
		return nil
	}
	h, _ := ctx.Value(ctxKey{}).(*holder)
	return h
}

func fromGin(c *gin.Context) *holder {
	if c == nil || c.Request == nil {
		return nil
	}
	return fromCtx(c.Request.Context())
}

func Arm(ctx context.Context, method string, code int32, msg string) bool {
	if code == 0 {
		return false
	}
	h := fromCtx(ctx)
	if h == nil {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := range h.arms {
		if h.arms[i].method == method {
			h.arms[i].code, h.arms[i].msg = code, msg
			return true
		}
	}
	h.arms = append(h.arms, pending{method: method, code: code, msg: msg})
	return true
}

func Disarm(ctx context.Context, method string) {
	h := fromCtx(ctx)
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	kept := h.arms[:0]
	for _, p := range h.arms {
		if p.method == method {
			continue
		}
		kept = append(kept, p)
	}
	h.arms = kept
}

func Emit(c *gin.Context, emittedCode int32) (int32, string, bool) {
	h := fromGin(c)
	if h == nil {
		return 0, "", false
	}

	h.mu.Lock()
	h.emitted = true
	if emittedCode != 0 {
		h.dropCodeLocked(emittedCode)
		h.mu.Unlock()
		return 0, "", false
	}
	if len(h.arms) == 0 {
		h.mu.Unlock()
		return 0, "", false
	}
	arms := append([]pending(nil), h.arms...)
	h.arms = nil
	h.mu.Unlock()

	p := arms[0]
	label := strconv.FormatInt(int64(p.code), 10)
	bizcodeSwallowedTotal.WithLabelValues(label, c.FullPath()).Inc()
	zap.L().Error("bizcarrier: handler emitted a zero-code envelope while a non-zero business code was pending; rewriting to response.Biz",
		zap.Int32("biz_code", p.code),
		zap.String("biz_message", p.msg),
		zap.String("biz_method", p.method),
		zap.String("pending_codes", joinCodes(arms)),
		zap.String("path", c.FullPath()),
		zap.String("method", c.Request.Method),
	)
	return p.code, p.msg, true
}

func EmitNonSuccess(c *gin.Context) {
	h := fromGin(c)
	if h == nil {
		return
	}
	h.mu.Lock()
	h.emitted = true
	h.mu.Unlock()
}

func Accept(c *gin.Context, code int32) bool {
	h := fromGin(c)
	if h == nil {
		return false
	}
	h.mu.Lock()
	hit := h.dropCodeLocked(code)
	h.mu.Unlock()

	if !hit {
		return false
	}
	label := strconv.FormatInt(int64(code), 10)
	bizcodeAcceptedTotal.WithLabelValues(label, c.FullPath()).Inc()
	zap.L().Info("bizcarrier: business code explicitly accepted by handler",
		zap.Int32("biz_code", code),
		zap.String("path", c.FullPath()),
	)
	return true
}

func EscapedCounterFor(code int32, path string) prometheus.Counter {
	return bizcodeEscapedTotal.WithLabelValues(strconv.FormatInt(int64(code), 10), path)
}

func Armed(c *gin.Context) (int32, bool) {
	h := fromGin(c)
	if h == nil {
		return 0, false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.arms) == 0 {
		return 0, false
	}
	return h.arms[0].code, true
}

func PendingCodes(c *gin.Context) []int32 {
	h := fromGin(c)
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]int32, 0, len(h.arms))
	for _, p := range h.arms {
		out = append(out, p.code)
	}
	return out
}
