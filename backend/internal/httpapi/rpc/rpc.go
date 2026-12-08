package rpc

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"connectrpc.com/connect"
	"go.opentelemetry.io/otel/trace"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

type Audience int

const (
	AudiencePublic Audience = iota + 1

	AudienceApp

	AudienceAdmin

	AudienceDelegated
)

func (a Audience) String() string {
	switch a {
	case AudiencePublic:
		return "public"
	case AudienceApp:
		return "app"
	case AudienceAdmin:
		return "admin"
	case AudienceDelegated:
		return "delegated"
	}
	return "unknown"
}

func AudienceOf(procedure string) (Audience, bool) {
	svc, _, _ := strings.Cut(strings.TrimPrefix(procedure, "/"), "/")
	admin := strings.HasPrefix(svc, "hawkr.admin.")
	switch {
	case strings.HasSuffix(svc, "AdminService"):
		return AudienceAdmin, admin
	case admin:
		return 0, false
	case strings.HasSuffix(svc, "AppService"):
		return AudienceApp, true
	case strings.HasSuffix(svc, "DelegatedService"):
		return AudienceDelegated, true
	case strings.HasSuffix(svc, "PublicService"):
		return AudiencePublic, true
	}
	return 0, false
}

type principalKey struct{}

func WithPrincipal(ctx context.Context, p identity.Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

func PrincipalFrom(ctx context.Context) (identity.Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(identity.Principal)
	return p, ok
}

type suspensionKey struct{}

func WithSuspension(ctx context.Context, at time.Time) context.Context {
	return context.WithValue(ctx, suspensionKey{}, at)
}

func SuspensionFrom(ctx context.Context) (at time.Time, ok bool) {
	at, ok = ctx.Value(suspensionKey{}).(time.Time)
	return at, ok
}

func authorize(ctx context.Context, procedure string) error {
	audience, ok := AudienceOf(procedure)
	if !ok {
		return Error(connect.CodePermissionDenied, "%s", "這個方法不對外開放")
	}
	if audience == AudiencePublic || audience == AudienceDelegated {
		return nil
	}
	p, ok := PrincipalFrom(ctx)
	if !ok {
		return userError(connect.CodeUnauthenticated, CommonText(ctx, connect.CodeUnauthenticated))
	}
	switch audience {
	case AudienceAdmin:
		if p.Kind != identity.PrincipalAdmin {
			return userError(connect.CodePermissionDenied, CommonText(ctx, connect.CodePermissionDenied))
		}
	case AudienceApp:
		if p.Kind != identity.PrincipalAccount {
			return userError(connect.CodePermissionDenied, CommonText(ctx, connect.CodePermissionDenied))
		}
	case AudiencePublic, AudienceDelegated:
	}
	return nil
}

func TraceID(ctx context.Context) string {
	if sc := trace.SpanContextFromContext(ctx); sc.HasTraceID() {
		return sc.TraceID().String()
	}
	return ""
}

func BuyerInvariant(accountID int64, err error) error {
	if apperr.KindOf(err) == apperr.KindNotFound {
		return fmt.Errorf("存活的帳號 %d 沒有現任買家（不變量被破壞）", accountID)
	}
	return err
}

type BuyerLookup interface {
	CurrentBuyerID(ctx context.Context, accountID int64) (int64, error)
}

var ErrNoPrincipal = errors.New("httpapi/rpc：ctx 裡沒有呼叫者")

func RequireAccount(ctx context.Context) (identity.Principal, error) {
	p, ok := PrincipalFrom(ctx)
	if !ok {
		return identity.Principal{}, ErrNoPrincipal
	}
	if p.Kind != identity.PrincipalAccount {
		return identity.Principal{}, Error(connect.CodePermissionDenied, "%s", "需要顧客帳號")
	}
	return p, nil
}

func RequireAdmin(ctx context.Context) (int64, error) {
	p, ok := PrincipalFrom(ctx)
	if !ok {
		return 0, ErrNoPrincipal
	}
	if p.Kind != identity.PrincipalAdmin {
		return 0, Error(connect.CodePermissionDenied, "%s", "需要管理員")
	}
	return p.ID, nil
}

func AccountBuyerID(ctx context.Context, buyers BuyerLookup) (int64, error) {
	p, err := RequireAccount(ctx)
	if err != nil {
		return 0, err
	}
	id, err := buyers.CurrentBuyerID(ctx, p.ID)
	if err != nil {
		return 0, BuyerInvariant(p.ID, err)
	}
	return id, nil
}
