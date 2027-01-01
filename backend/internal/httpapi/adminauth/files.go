package adminauth

import (
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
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
	required.Deps("adminauth.GuardFile", map[string]bool{"Logger": log == nil})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := rpc.PrincipalFrom(r.Context())
		switch {
		case !ok:
			deny(w, http.StatusUnauthorized, "unauthenticated")
		case p.Kind != identity.PrincipalAdmin:
			deny(w, http.StatusForbidden, "forbidden")
		case !p.AdminAllows(perm):
			log.InfoContext(r.Context(), "adminauth.denied", "admin_id", strconv.FormatInt(p.ID, 10), "route", pattern, "need", string(perm))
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
