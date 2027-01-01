package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Authenticator interface {
	Authenticate(ctx context.Context, token string) (identity.Authenticated, error)
}

func withSession(auth Authenticator, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, source := rpc.Credential(r)
		if token == "" {
			next.ServeHTTP(w, r)
			return
		}
		a, err := auth.Authenticate(r.Context(), token)
		if err != nil {
			switch apperr.KindOf(err) {
			case apperr.KindUnauthenticated:
				next.ServeHTTP(w, r)
			case apperr.KindPermissionDenied:
				writePermissionDenied(w, r, err)
			case apperr.KindInternal, apperr.KindInvalidInput, apperr.KindNotFound,
				apperr.KindVersionConflict, apperr.KindAlreadyExists, apperr.KindFailedPrecondition,
				apperr.KindUnavailable, apperr.KindResourceExhausted:
				rpc.RecordFrom(r.Context()).Fail(err)
				writeUnavailable(w, r)
			default:
				rpc.RecordFrom(r.Context()).Fail(err)
				writeUnavailable(w, r)
			}
			return
		}
		rpc.RecordFrom(r.Context()).SetPrincipal(a.Principal)
		ctx := rpc.WithPrincipal(r.Context(), a.Principal)
		if a.Session != nil {
			ctx = rpc.WithSession(ctx, rpc.Session{ID: a.Session.ID, Client: a.Session.Client, Source: source})
		}
		if a.SuspendedAt != nil {
			switch suspendedAccess(r) {
			case accessGuest:
				next.ServeHTTP(w, r)
				return
			case accessDenied:
				writePermissionDenied(w, r, apperr.DeveloperOnly(apperr.KindPermissionDenied, "the account is suspended and cannot perform this action").WithReason(apperr.ReasonAccountSuspended))
				return
			case accessAllowed:
				ctx = rpc.WithSuspension(ctx, *a.SuspendedAt)
			}
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type suspendedAccessKind int

const (
	accessAllowed suspendedAccessKind = iota + 1
	accessGuest
	accessDenied
)

func suspendedAccess(r *http.Request) suspendedAccessKind {
	audience, connectPath := rpc.AudienceOf(r.URL.Path)
	if !connectPath {
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && !asksForUpgrade(r) {
			return accessAllowed
		}
		return accessDenied
	}
	switch audience {
	case rpc.AudiencePublic:
		return accessGuest
	case rpc.AudienceApp:
		if effectOf(r.URL.Path) == EffectWrite {
			return accessDenied
		}
	case rpc.AudienceAdmin:
	}
	return accessAllowed
}

func asksForUpgrade(r *http.Request) bool {
	if r.Header.Get("Upgrade") != "" {
		return true
	}
	for _, v := range r.Header.Values("Connection") {
		for _, token := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(token), "upgrade") {
				return true
			}
		}
	}
	return false
}

func writeUnavailable(w http.ResponseWriter, r *http.Request) {
	if _, ok := rpc.AudienceOf(r.URL.Path); ok {
		ce := rpc.NegotiatedCommonError(w, r, connect.CodeUnavailable)
		rpc.RecordFrom(r.Context()).Reject(ce, nil)
		_ = connect.NewErrorWriter().Write(w, r, ce)
		return
	}
	text := rpc.NegotiatedCommonText(w, r, connect.CodeUnavailable).String()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusServiceUnavailable)
	body, _ := json.Marshal(map[string]any{"code": http.StatusServiceUnavailable, "message": text})
	_, _ = w.Write(body)
}

func writePermissionDenied(w http.ResponseWriter, r *http.Request, err error) {
	var ae *apperr.Error
	hasText := false
	if errors.As(err, &ae) {
		_, sentence := ae.UserSentence()
		hasText = sentence || ae.Reason != (apperr.Reason{})
	}
	var generic uitext.Message
	ce := rpc.Negotiated(w, r, func(ctx context.Context) *connect.Error {
		generic = rpc.CommonText(ctx, connect.CodePermissionDenied)
		if hasText {
			return rpc.ConnectError(ctx, ae)
		}
		return rpc.CommonError(ctx, connect.CodePermissionDenied)
	})
	if _, ok := rpc.AudienceOf(r.URL.Path); ok {
		rpc.RecordFrom(r.Context()).Reject(ce, err)
		_ = connect.NewErrorWriter().Write(w, r, ce)
		return
	}
	rpc.RecordFrom(r.Context()).Fail(err)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusForbidden)
	envelope := map[string]any{"code": http.StatusForbidden, "message": userMessage(ce, generic)}
	if ae != nil && ae.Reason != (apperr.Reason{}) {
		envelope["reason"] = ae.Reason.String()
	}
	body, _ := json.Marshal(envelope)
	_, _ = w.Write(body)
}

func userMessage(ce *connect.Error, generic uitext.Message) string {
	for _, d := range ce.Details() {
		v, err := d.Value()
		if err != nil {
			continue
		}
		if lm, ok := v.(*errdetails.LocalizedMessage); ok && lm.GetMessage() != "" {
			return lm.GetMessage()
		}
	}
	return generic.String()
}
