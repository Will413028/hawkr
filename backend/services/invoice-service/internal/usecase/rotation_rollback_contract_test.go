//go:build !integration

package usecase

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAbortRotationNeverTouchesLiveCredential(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "db", "queries", "invoice_provider_accounts.sql"))
	if err != nil {
		t.Fatalf("讀不到 db/queries/invoice_provider_accounts.sql：%v", err)
	}
	body := string(raw)

	abort := statementOf(t, body, "AbortProviderCredentialRotation")

	for _, col := range []string{
		"credential_ciphertext",
		"credential_key_version",
		"credential_fingerprint",
		"credential_last4",
	} {
		if strings.Contains(abort, col+" =") {
			t.Errorf("🔴 AbortProviderCredentialRotation 動了 %s —— "+
				"輪替驗證失敗會連現役憑證一起毀掉，該賣家從此開不出任何發票", col)
		}
	}

	for _, want := range []string{
		"pending_ciphertext = NULL",
		"pending_fingerprint = NULL",
		"pending_last4 = NULL",
		"status = 'ACTIVE'",
	} {
		if !strings.Contains(abort, want) {
			t.Errorf("AbortProviderCredentialRotation 缺少 %q —— "+
				"chk_ipa_rotation 是雙向等式，少做一半當場 23514", want)
		}
	}

	promote := statementOf(t, body, "UpdateProviderAccountCredential")
	if !strings.Contains(promote, "credential_ciphertext = sqlc.arg(credential_ciphertext)") {
		t.Error("UpdateProviderAccountCredential 沒有覆蓋 credential_ciphertext —— " +
			"輪替成功卻沒換 key，賣家以為換過了而外洩的那一把還在用")
	}
	for name, stmt := range map[string]string{
		"AbortProviderCredentialRotation": abort,
		"UpdateProviderAccountCredential": promote,
	} {
		if !strings.Contains(stmt, "status = 'ROTATION_PENDING'") {
			t.Errorf("%s 的 WHERE 缺少 status = 'ROTATION_PENDING' 的 allowed-from", name)
		}
	}
}
