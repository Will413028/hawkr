package router

import (
	"testing"
)

func TestDeadSellerPatchProxyRouteStaysRemoved(t *testing.T) {
	r := buildFullRouter(t)

	for _, ri := range r.Routes() {
		if ri.Method == "PATCH" && ri.Path == appPrefix+"/sellers/:id" {
			t.Fatalf("死路由復活了：%s %s —— 下游未實作且無前端消費者，"+
				"且裸 JWTAuth 代理會繞過 capability 宣告（#2813）", ri.Method, ri.Path)
		}
	}
}
