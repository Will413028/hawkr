//go:build !integration

package usecase

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	"github.com/Will413028/hawkr/invoice-service/internal/client/amego"
)

func TestFailDocumentPersistsReasonForSeller(t *testing.T) {
	cases := []struct {
		name string
		err  *amego.APIError
		want string
	}{
		{
			"字軌不足（J32）—— 處置與其他失敗相反，最需要被看到",
			&amego.APIError{Code: "3040111", Class: amego.ClassPermanent,
				SellerActionRequired: true, Msg: "字軌不足"},
			codemeta.InvoiceManualReasonSellerTrackInsufficient.Value,
		},
		{
			"provider 永久拒絕（J11）",
			&amego.APIError{Code: "3040123", Class: amego.ClassPermanent, Msg: "統編錯誤"},
			codemeta.InvoiceManualReasonProviderRejectedPermanent.Value,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := submitHarness(t, nil)
			h.provider.err = tc.err
			if err := h.uc.Submit(context.Background(), 900002); err != nil {
				t.Fatalf("Submit: %v", err)
			}

			if len(h.docs.issueFailedReasons) != 1 {
				t.Fatalf("MarkIssueFailed 被呼叫 %d 次，want 1", len(h.docs.issueFailedReasons))
			}
			if got := h.docs.issueFailedReasons[0]; got != tc.want {
				t.Errorf("落到 document 的理由 = %q, want %q\n"+
					"空字串 ⇒ InvoiceJobInfo.manual_reason_code 恆為空 ⇒ 賣家中心只剩狀態 badge，"+
					"而通知逐字叫他去那裡「查看原因」", got, tc.want)
			}

			if len(h.outbox.inserted) != 1 {
				t.Fatalf("outbox 列數 = %d, want 1", len(h.outbox.inserted))
			}
			if body := string(h.outbox.inserted[0].Payload); !strings.Contains(body, tc.want) {
				t.Errorf("P2 payload 沒帶理由碼 %q（讀了載入時的 doc 快照？）：%s", tc.want, body)
			}
		})
	}
}

func TestMarkIssuedClearsStaleFailureReason(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "db", "queries", "invoice_documents.sql"))
	if err != nil {
		t.Fatalf("讀不到 db/queries/invoice_documents.sql：%v", err)
	}
	body := string(raw)

	stmt := statementOf(t, body, "MarkInvoiceDocumentIssued")
	if !strings.Contains(stmt, "manual_reason_code = NULL") {
		t.Error("MarkInvoiceDocumentIssued 沒有清 manual_reason_code —— " +
			"重試後成功的發票會掛著上一次的失敗理由，畫面上會出現「已開立 ＋ 原因：賣家字軌不足」")
	}
	failStmt := statementOf(t, body, "MarkInvoiceDocumentIssueFailed")
	if !strings.Contains(failStmt, "manual_reason_code = sqlc.arg(manual_reason_code)") {
		t.Error("MarkInvoiceDocumentIssueFailed 沒有寫 manual_reason_code")
	}
}

func statementOf(t *testing.T, body, name string) string {
	t.Helper()
	marker := "-- name: " + name + " "
	i := strings.Index(body, marker)
	if i < 0 {
		t.Fatalf("db/queries 裡找不到 %q —— 它被改名或刪掉了", name)
	}
	rest := body[i+len(marker):]
	if j := strings.Index(rest, "-- name: "); j >= 0 {
		rest = rest[:j]
	}
	return rest
}
