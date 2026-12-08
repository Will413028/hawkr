//go:build integration

package postgres

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

func newProviderAuditEntry(issuerID int64, attemptSeq int32) domain.NewProviderAuditLogEntry {
	return domain.NewProviderAuditLogEntry{
		IssuerID:      issuerID,
		Provider:      "AMEGO",
		Endpoint:      "/json/ban_query",
		AttemptSeq:    attemptSeq,
		RequestMasked: json.RawMessage(`{"data":"[]","time":"1","sign":"****"}`),
		RawBodyHash:   "0000000000000000000000000000000000000000000000000000000000000000",
		Now:           time.Now().UTC(),
	}
}

func TestIntegration_ProviderAudit_AppendLandsARow(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	repo := NewAuditRepository(pool)
	issuer := seedIssuer(ctx, t, pool, nextIssuerRefID())
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(),
			`DELETE FROM invoice_provider_audit_logs WHERE issuer_id = $1`, issuer)
	})

	if err := repo.AppendProviderAuditLog(ctx, newProviderAuditEntry(issuer, 1)); err != nil {
		t.Fatalf("attempt_seq=1 應該落得了庫，實得: %v", err)
	}

	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM invoice_provider_audit_logs WHERE issuer_id = $1`, issuer).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 1 {
		t.Fatalf("應有 1 列稽核，實得 %d —— 這正是事故的形狀：呼叫沒報錯但表是空的", n)
	}
}

func TestIntegration_ProviderAudit_ZeroAttemptSeqIsRejectedByDB(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	repo := NewAuditRepository(pool)
	issuer := seedIssuer(ctx, t, pool, nextIssuerRefID())

	err := repo.AppendProviderAuditLog(ctx, newProviderAuditEntry(issuer, 0))
	if err == nil {
		t.Fatal("attempt_seq=0 必須被 chk_invpaudit_attempt 擋下；沒擋下代表約束被拿掉了")
	}

	var n int
	if qerr := pool.QueryRow(ctx,
		`SELECT count(*) FROM invoice_provider_audit_logs WHERE issuer_id = $1`, issuer).Scan(&n); qerr != nil {
		t.Fatalf("count: %v", qerr)
	}
	if n != 0 {
		t.Fatalf("被拒的那筆不該留下任何列，實得 %d", n)
	}
}
