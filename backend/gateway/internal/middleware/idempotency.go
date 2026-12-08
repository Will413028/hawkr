package middleware

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"regexp"
	"strconv"

	"github.com/Will413028/hawkr/gateway/internal/response"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	"github.com/gin-gonic/gin"
)

const IdempotencyKeyHeader = "Idempotency-Key"

const IdempotencyReplayHeader = "Idempotency-Replay"

var IdempotencyKeyPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{8,128}$`)

func RequireIdempotencyKey() gin.HandlerFunc {
	return requireIdempotencyKey(defaultIdempotencyStore)
}

func requireIdempotencyKey(store *IdempotencyStore) gin.HandlerFunc {
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodPost, http.MethodPut, http.MethodDelete:
		default:
			c.Next()
			return
		}
		key := c.GetHeader(IdempotencyKeyHeader)
		if !IdempotencyKeyPattern.MatchString(key) {
			response.BadRequest(c, "Idempotency-Key 格式不符 ^[A-Za-z0-9._:-]{8,128}$")
			c.Abort()
			return
		}

		accountID, ok := accountIDFromContext(c)
		if !ok {
			c.Next()
			return
		}

		body, ok := readAndRestoreBody(c)
		if !ok {
			c.Next()
			return
		}

		scope := idempotencyScope(accountID, c.Request.Method, c.FullPath(), key)
		fingerprint := idempotencyFingerprint(c.Request.URL.Path, c.Request.URL.RawQuery, body)

		switch outcome, rec := store.Begin(scope, fingerprint); outcome {
		case idemReplay:
			replayIdempotentResponse(c, rec)
			return
		case idemMismatch:
			response.AbortBizStatus(c, bizcode.InvoiceIdempotencyPayloadMismatch,
				bizcode.Message(bizcode.InvoiceIdempotencyPayloadMismatch))
			return
		case idemInFlight:
			response.AbortBizStatus(c, bizcode.InvoiceOperationInProgress,
				bizcode.Message(bizcode.InvoiceOperationInProgress))
			return
		}

		capture := &idempotencyCapture{ResponseWriter: c.Writer}
		c.Writer = capture
		defer func() {
			status := capture.Status()
			if capture.Written() && status >= http.StatusOK &&
				status < http.StatusMultipleChoices && !capture.truncated {
				store.Commit(scope, status, capture.Header().Get("Content-Type"), capture.body.Bytes())
				return
			}
			store.Release(scope)
		}()
		c.Next()
	}
}

func readAndRestoreBody(c *gin.Context) ([]byte, bool) {
	if c.Request.Body == nil {
		return nil, true
	}
	body, err := io.ReadAll(c.Request.Body)
	c.Request.Body = io.NopCloser(bytes.NewReader(body))
	if err != nil {
		return nil, false
	}
	return body, true
}

func idempotencyScope(accountID int64, method, routeTemplate, key string) string {
	return strconv.FormatInt(accountID, 10) + "|" + method + "|" + routeTemplate + "|" + key
}

func idempotencyFingerprint(path, rawQuery string, body []byte) string {
	h := sha256.New()
	h.Write([]byte(path))
	h.Write([]byte{0})
	h.Write([]byte(rawQuery))
	h.Write([]byte{0})
	h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}

func replayIdempotentResponse(c *gin.Context, rec *idempotencyRecord) {
	c.Abort()
	if rec.contentType != "" {
		c.Header("Content-Type", rec.contentType)
	}
	c.Header(IdempotencyReplayHeader, "true")
	c.Status(rec.status)
	_, _ = c.Writer.Write(rec.body)
}

type idempotencyCapture struct {
	gin.ResponseWriter
	body      bytes.Buffer
	truncated bool
}

func (w *idempotencyCapture) Write(b []byte) (int, error) {
	if !w.truncated {
		if w.body.Len()+len(b) > idempotencyMaxBodyBytes {
			w.truncated = true
			w.body.Reset()
		} else {
			w.body.Write(b)
		}
	}
	return w.ResponseWriter.Write(b)
}

func (w *idempotencyCapture) WriteString(s string) (int, error) {
	return w.Write([]byte(s))
}

func (w *idempotencyCapture) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
