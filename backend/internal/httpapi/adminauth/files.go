package adminauth

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"connectrpc.com/connect"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const filesPrefix = "/api/files/admin/"

func IsAdminFileRoute(pattern string) bool {
	path := pattern
	if _, rest, ok := strings.Cut(pattern, " "); ok {
		path = strings.TrimSpace(rest)
	}
	return strings.HasPrefix(path, filesPrefix)
}

func GuardFile(pattern string, perm adminperm.Permission, next http.Handler, log *slog.Logger) (http.Handler, error) {
	if !IsAdminFileRoute(pattern) {
		if perm != "" {
			return nil, fmt.Errorf("httpapi/adminauth：%s 不是後台的檔案路由，不能宣告權限 %s", pattern, perm)
		}
		return next, nil
	}
	if perm == "" || !adminperm.InCatalog(perm) {
		return nil, fmt.Errorf("httpapi/adminauth：%s 沒有宣告目錄裡的權限（%q）", pattern, perm)
	}
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := rpc.PrincipalFrom(r.Context())
		switch {
		case !ok:
			deny(w, http.StatusUnauthorized, "unauthenticated")
		case p.Kind != identity.PrincipalAdmin:
			deny(w, http.StatusForbidden, "forbidden")
		case !p.AdminAllows(perm):
			log.WarnContext(r.Context(), "adminauth：拒絕", "admin_id", strconv.FormatInt(p.ID, 10), "route", pattern, "need", string(perm))
			deny(w, http.StatusForbidden, "forbidden")
		default:
			next.ServeHTTP(w, r)
		}
	}), nil
}

func deny(w http.ResponseWriter, status int, text string) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.Error(w, text, status)
}

func GuardLegacy(next http.Handler, log *slog.Logger) http.Handler {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p, ok := rpc.PrincipalFrom(r.Context()); ok && p.Kind == identity.PrincipalAdmin && !p.AdminAllows(adminperm.LegacyGatewayForward) {
			log.WarnContext(r.Context(), "adminauth：拒絕", "admin_id", strconv.FormatInt(p.ID, 10), "path", r.URL.Path, "need", string(adminperm.LegacyGatewayForward))
			ctx := uitext.WithLocale(r.Context(), uitext.ZhTW)
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			body, _ := json.Marshal(struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			}{http.StatusForbidden, rpc.CommonText(ctx, connect.CodePermissionDenied).String()})
			_, _ = w.Write(body)
			return
		}
		next.ServeHTTP(w, r)
	})
}
