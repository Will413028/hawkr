package usecase

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

func TestAdminComplaintEmitsNoEventsUntilProjectionCoversNotifications(t *testing.T) {
	const path = "admin_complaint.go"

	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("讀不到 %s：%v —— 檔案被改名或搬走時本測試必須 FAIL 而不是靜默跳過", path, err)
	}
	f, err := parser.ParseFile(token.NewFileSet(), path, src, parser.ParseComments)
	if err != nil {
		t.Fatalf("解析 %s：%v", path, err)
	}

	forbidden := map[string]string{
		"outbox":         "欄位或變數名為 outbox",
		"Outbox":         "型別或方法名含 Outbox",
		"NewOutboxEvent": "直接建構 outbox 事件",
		"Insert":         "outbox 寫入的慣用入口",
	}

	var hits []string
	ast.Inspect(f, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.Ident:
			if why, bad := forbidden[v.Name]; bad {
				pos := token.NewFileSet().Position(v.Pos())
				hits = append(hits, v.Name+"（"+why+"）"+pos.String())
			}
		case *ast.SelectorExpr:
			if why, bad := forbidden[v.Sel.Name]; bad {
				hits = append(hits, v.Sel.Name+"（"+why+"）")
			}
		}
		return true
	})

	if len(hits) > 0 {
		t.Fatalf(`🔴 admin_complaint.go 出現了事件發布的跡象：%s

ADM 裁決一旦發出買家向事件，「違規」二字會繞過 toBuyerComplaintInfo 的投影，
經由 invoice.complaint.*.buyer 模板的 data_fields（明文宣告 action 與 status）
直達買家的站內信／推播 —— 而 complaint_buyer_view_test.go 的閘門只掃 RPC，看不到它。

要做的不是刪掉本測試，是先讓通知 payload 走同一份投影（見本測試的檔頭註解）。`,
			strings.Join(hits, "、"))
	}
}
