package rpc

import (
	"context"
	"net/http"
	"strings"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const SessionCookie = "__Host-hk_session"

type CredentialSource int

const (
	CredentialNone CredentialSource = iota

	CredentialBearer

	CredentialCookie
)

func Credential(r *http.Request) (string, CredentialSource) {
	return CredentialFromHeader(r.Header)
}

func CredentialFromHeader(h http.Header) (string, CredentialSource) {
	if scheme, v, ok := strings.Cut(h.Get("Authorization"), " "); ok && strings.EqualFold(scheme, "Bearer") {
		if token := strings.TrimSpace(v); token != "" {
			return token, CredentialBearer
		}
		return "", CredentialNone
	}
	var token string
	for _, ck := range (&http.Request{Header: h}).Cookies() {
		if ck.Name != SessionCookie {
			continue
		}
		if token != "" {
			return "", CredentialNone
		}
		token = ck.Value
	}
	if token == "" {
		return "", CredentialNone
	}
	return token, CredentialCookie
}

type Session struct {
	ID     ids.SessionID
	Client identity.ClientKind
	Source CredentialSource
}

type sessionKey struct{}

func WithSession(ctx context.Context, s Session) context.Context {
	return context.WithValue(ctx, sessionKey{}, s)
}

func SessionFrom(ctx context.Context) (Session, bool) {
	s, ok := ctx.Value(sessionKey{}).(Session)
	return s, ok
}

type subjectKey struct{}

func WithSubject(ctx context.Context, subject string) context.Context {
	return context.WithValue(ctx, subjectKey{}, subject)
}

func SubjectFrom(ctx context.Context) string {
	s, _ := ctx.Value(subjectKey{}).(string)
	return s
}

type connectionIPKey struct{}

func WithConnectionIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, connectionIPKey{}, ip)
}

func ConnectionIPFrom(ctx context.Context) string {
	s, _ := ctx.Value(connectionIPKey{}).(string)
	return s
}

type clientIPKey struct{}

func WithClientIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, clientIPKey{}, ip)
}

func ClientIPFrom(ctx context.Context) string {
	s, _ := ctx.Value(clientIPKey{}).(string)
	return s
}
