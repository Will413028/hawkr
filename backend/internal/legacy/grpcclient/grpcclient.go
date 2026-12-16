package grpcclient

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"strconv"
	"time"

	"connectrpc.com/connect"
)

const CallerName = "hawkr-monolith"

func HTTPClient() *http.Client {
	tr := &http.Transport{}
	tr.Protocols = new(http.Protocols)
	tr.Protocols.SetUnencryptedHTTP2(true)
	return &http.Client{Transport: tr}
}

func Signer(secret string, now func() time.Time) connect.UnaryInterceptorFunc {
	if now == nil {
		now = time.Now
	}
	return func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			h := req.Header()
			h.Set("x-internal-service", CallerName)
			if secret != "" {
				ts := strconv.FormatInt(now().Unix(), 10)
				nonce := newNonce()
				h.Set("x-internal-ts", ts)
				h.Set("x-internal-nonce", nonce)
				h.Set("x-internal-sig", Sign(secret, CallerName, ts, nonce, h.Get("x-account-id")))
			}
			return next(ctx, req)
		}
	}
}

func Sign(secret, service, ts, nonce, accountID string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(service + "\n" + ts + "\n" + nonce + "\n" + accountID))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func newNonce() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
