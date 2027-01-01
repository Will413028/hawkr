package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
)

const (
	originAuthHeader  = "X-HK-Origin-Auth"
	originAuthDomain  = "hkorigin1:"
	originAuthVersion = 1
	originAuthSkew    = 60 * time.Second
)

type OriginAuth struct {
	Main []byte
	Prev []byte
	CI   []byte
}

type ClientIP struct {
	Header string
}

func (c ClientIP) of(r *http.Request) string {
	if c.Header != "" {
		if v := strings.TrimSpace(r.Header.Get(c.Header)); v != "" {
			return v
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func withSubject(keys OriginAuth, clientIP ClientIP, now func() time.Time, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		connectionIP, visitorIP, subject := resolveVisitor(keys, clientIP, r, now())
		if p, ok := rpc.PrincipalFrom(r.Context()); ok {
			subject = "a:" + strconv.FormatInt(p.AccountID, 10)
			if p.Kind == identity.PrincipalAdmin {
				subject = "m:" + p.AdminID.String()
			}
		}
		ctx := rpc.WithConnectionIP(rpc.WithSubject(r.Context(), subject), connectionIP)
		next.ServeHTTP(w, r.WithContext(rpc.WithClientIP(ctx, visitorIP)))
	})
}

func resolveVisitor(keys OriginAuth, clientIP ClientIP, r *http.Request, now time.Time) (connectionIP, visitorIP, subject string) {
	connectionIP = clientIP.of(r)
	visitorIP = connectionIP
	subject = visitorSubject(connectionIP)
	if raw := r.Header.Get(originAuthHeader); raw != "" {
		if s, signedIP, ok := verifyOriginAuth(keys, r, raw, now); ok {
			subject = s
			if signedIP != "" {
				visitorIP = signedIP
			}
		}
	}
	return connectionIP, visitorIP, subject
}

func visitorSubject(ip string) string {
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return "v:invalid"
	}
	if v4 := parsed.To4(); v4 != nil {
		return "v:" + v4.String()
	}
	return "v:" + (&net.IPNet{IP: parsed.Mask(ipv6Prefix), Mask: ipv6Prefix}).String()
}

var ipv6Prefix = net.CIDRMask(64, 128)

type originAuthPayload struct {
	V  int    `json:"v"`
	P  string `json:"p"`
	IP string `json:"ip,omitempty"`
	TS int64  `json:"ts"`
	M  string `json:"m"`
	U  string `json:"u"`
}

func verifyOriginAuth(keys OriginAuth, r *http.Request, raw string, now time.Time) (subject, signedIP string, ok bool) {
	body, sig, found := strings.Cut(raw, ".")
	if !found || body == "" || sig == "" {
		return "", "", false
	}
	b, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return "", "", false
	}
	var p originAuthPayload
	if err := json.Unmarshal(b, &p); err != nil || p.V != originAuthVersion {
		return "", "", false
	}
	var candidates [][]byte
	switch p.P {
	case "visitor", "ssr":
		candidates = nonEmpty(keys.Main, keys.Prev)
	case "ci":
		candidates = nonEmpty(keys.CI)
	default:
		return "", "", false
	}
	mac, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !anyMACMatches(candidates, body, mac) {
		return "", "", false
	}
	if p.M != r.Method || p.U != r.URL.Path {
		return "", "", false
	}
	if d := now.Sub(time.Unix(p.TS, 0)); d > originAuthSkew || d < -originAuthSkew {
		return "", "", false
	}
	switch p.P {
	case "ssr":
		return "s:ssr", "", true
	case "ci":
		return "s:ci", "", true
	}
	if net.ParseIP(p.IP) == nil {
		return "", "", false
	}
	return visitorSubject(p.IP), p.IP, true
}

func nonEmpty(keys ...[]byte) [][]byte {
	var out [][]byte
	for _, k := range keys {
		if len(k) > 0 {
			out = append(out, k)
		}
	}
	return out
}

func anyMACMatches(keys [][]byte, body string, got []byte) bool {
	ok := false
	for _, k := range keys {
		m := hmac.New(sha256.New, k)
		m.Write([]byte(originAuthDomain))
		m.Write([]byte(body))
		if hmac.Equal(got, m.Sum(nil)) {
			ok = true
		}
	}
	return ok
}

func (OriginAuth) LogValue() slog.Value { return slog.StringValue("***") }
