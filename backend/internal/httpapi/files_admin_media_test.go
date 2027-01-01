package httpapi

import (
	"log/slog"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/httpapi/adminauth"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
)

func TestEveryFileRouteHasAValidAdminGuardDeclaration(t *testing.T) {
	routes := fileRoutes(Deps{Logger: slog.New(slog.DiscardHandler), Media: &media.Module{}})
	if len(routes) == 0 {
		t.Fatal("檔案路由表是空的")
	}
	for _, r := range routes {
		if _, err := adminauth.GuardFile(r.pattern, r.permission, r.handler, slog.New(slog.DiscardHandler)); err != nil {
			t.Errorf("路由 %s 的宣告不合法：%v", r.pattern, err)
		}
	}
}
