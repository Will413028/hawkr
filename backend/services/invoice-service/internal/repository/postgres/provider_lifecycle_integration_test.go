//go:build integration

package postgres

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

type providerRow struct {
	Status     string
	Version    int64
	VerifiedAt *time.Time
	CutoverAt  *time.Time
	Pending    *string
}

func readProviderRow(ctx context.Context, t *testing.T, pool *pgxpool.Pool, id int64) providerRow {
	t.Helper()
	var r providerRow
	err := pool.QueryRow(ctx,
		`SELECT status, version, verified_at, automation_cutover_at, pending_ciphertext
		   FROM invoice_provider_accounts WHERE id = $1`, id).
		Scan(&r.Status, &r.Version, &r.VerifiedAt, &r.CutoverAt, &r.Pending)
	if err != nil {
		t.Fatalf("讀 provider account: %v", err)
	}
	return r
}

func seedProviderAccount(ctx context.Context, t *testing.T, pool *pgxpool.Pool, repo *ProviderAccountRepository,
	issuerID int64, taxID, appKey, status string, verified bool) int64 {
	t.Helper()
	id := issuerID + 1
	if err := repo.Create(ctx, newAccount(id, issuerID, taxID, appKey)); err != nil {
		t.Fatalf("seed provider account: %v", err)
	}
	var verifiedAt any
	if verified {
		verifiedAt = time.Now().UTC()
	}
	if _, err := pool.Exec(ctx,
		`UPDATE invoice_provider_accounts SET status = $2, verified_at = $3 WHERE id = $1`,
		id, status, verifiedAt); err != nil {
		t.Fatalf("seed status=%s: %v", status, err)
	}
	return id
}

func uniqueAppKey() string { return fmt.Sprintf("AK%d", time.Now().UnixNano()) }

func TestIntegration_SetAutomationCutover_OnlyFromActive(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	repo := NewProviderAccountRepository(pool, testKeyRing(t))

	cutover := time.Now().UTC().Add(2 * time.Hour)

	for _, tc := range []struct {
		status   string
		verified bool
		wantOK   bool
	}{
		{"ACTIVE", true, true},
		{"DEGRADED", true, false},
		{"CREDENTIAL_VERIFYING", false, false},
		{"SUSPENDED", true, false},
		{"REVOKED", true, false},
	} {
		t.Run(tc.status, func(t *testing.T) {
			issuer := seedIssuer(ctx, t, pool, nextIssuerRefID())
			id := seedProviderAccount(ctx, t, pool, repo, issuer, "12345678", uniqueAppKey(), tc.status, tc.verified)
			before := readProviderRow(ctx, t, pool, id)

			ok, err := repo.SetAutomationCutover(ctx, id, before.Version, cutover, time.Now().UTC())
			if err != nil {
				t.Fatalf("SetAutomationCutover 不該回錯（守衛不成立是 rows=0 不是例外）：%v", err)
			}
			if ok != tc.wantOK {
				t.Fatalf("status=%s: ok = %v, want %v", tc.status, ok, tc.wantOK)
			}
			after := readProviderRow(ctx, t, pool, id)
			if tc.wantOK {
				if after.CutoverAt == nil {
					t.Fatalf("切點未寫入")
				}
				if after.Status != before.Status {
					t.Fatalf("端點 26 不得改動 status：%s → %s", before.Status, after.Status)
				}
			} else if after.CutoverAt != nil {
				t.Fatalf("守衛不成立時不得寫入切點")
			}
		})
	}
}

func TestIntegration_LandVerification_NilVerifiedAtBreaksCutoverCheck(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	repo := NewProviderAccountRepository(pool, testKeyRing(t))

	issuer := seedIssuer(ctx, t, pool, 9401)
	id := seedProviderAccount(ctx, t, pool, repo, issuer, "12345678", uniqueAppKey(), "ACTIVE", true)

	row := readProviderRow(ctx, t, pool, id)
	ok, err := repo.SetAutomationCutover(ctx, id, row.Version, time.Now().UTC().Add(time.Hour), time.Now().UTC())
	if err != nil || !ok {
		t.Fatalf("設定切點失敗：ok=%v err=%v", ok, err)
	}
	row = readProviderRow(ctx, t, pool, id)
	if _, err := pool.Exec(ctx,
		`UPDATE invoice_provider_accounts SET status='CREDENTIAL_VERIFYING' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}

	_, err = repo.LandVerification(ctx, domain.LandProviderVerification{
		ID: id, NextStatus: "INVALID_CREDENTIAL", VerifiedAt: nil,
		NextCheckAt:     time.Now().UTC().Add(15 * time.Minute),
		ExpectedVersion: row.Version, Now: time.Now().UTC(),
	})
	if err == nil {
		t.Fatal("清空 verified_at 而該列已有切點，DB 應以 23514 擋下（chk_ipa_cutover_requires_verified 失效）")
	}

	row = readProviderRow(ctx, t, pool, id)
	ok, err = repo.LandVerification(ctx, domain.LandProviderVerification{
		ID: id, NextStatus: "INVALID_CREDENTIAL", VerifiedAt: row.VerifiedAt,
		NextCheckAt:     time.Now().UTC().Add(15 * time.Minute),
		ExpectedVersion: row.Version, Now: time.Now().UTC(),
	})
	if err != nil || !ok {
		t.Fatalf("沿用原 verified_at 應成功：ok=%v err=%v", ok, err)
	}
	after := readProviderRow(ctx, t, pool, id)
	if after.Status != "INVALID_CREDENTIAL" || after.CutoverAt == nil {
		t.Fatalf("落地後狀態或切點不符：%+v", after)
	}
}

func TestIntegration_StartVerification_AllowedFrom(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	repo := NewProviderAccountRepository(pool, testKeyRing(t))

	for _, tc := range []struct {
		status   string
		verified bool
		wantOK   bool
	}{
		{"CREDENTIAL_SUBMITTED", false, true},
		{"CREDENTIAL_VERIFYING", false, true},
		{"INVALID_CREDENTIAL", false, true},
		{"PROVIDER_REJECTED", false, true},
		{"PROVIDER_UNAVAILABLE", false, true},
		{"SUSPENDED", true, true},
		{"ACTIVE", true, false},
		{"DEGRADED", true, false},
		{"REVOKED", true, false},
	} {
		t.Run(tc.status, func(t *testing.T) {
			issuer := seedIssuer(ctx, t, pool, nextIssuerRefID())
			id := seedProviderAccount(ctx, t, pool, repo, issuer, "12345678", uniqueAppKey(), tc.status, tc.verified)
			row := readProviderRow(ctx, t, pool, id)

			ok, err := repo.StartVerification(ctx, id, row.Version, time.Now().UTC())
			if err != nil {
				t.Fatalf("StartVerification 不該回錯：%v", err)
			}
			if ok != tc.wantOK {
				t.Fatalf("status=%s: ok = %v, want %v", tc.status, ok, tc.wantOK)
			}
		})
	}
}

func TestIntegration_SuspendAndRevoke_AllowedFrom(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	repo := NewProviderAccountRepository(pool, testKeyRing(t))

	for _, tc := range []struct {
		status      string
		wantSuspend bool
		wantRevoke  bool
	}{
		{"ACTIVE", true, true},
		{"DEGRADED", true, true},
		{"SUSPENDED", false, true},
		{"REVOKED", false, false},
		{"CREDENTIAL_VERIFYING", false, false},
	} {
		t.Run(tc.status, func(t *testing.T) {
			issuer := seedIssuer(ctx, t, pool, nextIssuerRefID())
			id := seedProviderAccount(ctx, t, pool, repo, issuer, "12345678", uniqueAppKey(), tc.status, true)

			row := readProviderRow(ctx, t, pool, id)
			gotSuspend, err := repo.Suspend(ctx, id, row.Version, "測試停用", time.Now().UTC())
			if err != nil {
				t.Fatalf("Suspend 不該回錯：%v", err)
			}
			if gotSuspend != tc.wantSuspend {
				t.Fatalf("status=%s: Suspend ok = %v, want %v", tc.status, gotSuspend, tc.wantSuspend)
			}

			if _, err := pool.Exec(ctx,
				`UPDATE invoice_provider_accounts SET status = $2 WHERE id = $1`, id, tc.status); err != nil {
				t.Fatal(err)
			}
			row = readProviderRow(ctx, t, pool, id)
			gotRevoke, err := repo.Revoke(ctx, id, row.Version, "測試撤銷", time.Now().UTC())
			if err != nil {
				t.Fatalf("Revoke 不該回錯：%v", err)
			}
			if gotRevoke != tc.wantRevoke {
				t.Fatalf("status=%s: Revoke ok = %v, want %v", tc.status, gotRevoke, tc.wantRevoke)
			}
		})
	}
}

func TestIntegration_Revoke_KeepsCutoverAndReleasesFingerprint(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	repo := NewProviderAccountRepository(pool, testKeyRing(t))

	const taxID = "12345678"
	appKey := uniqueAppKey()

	oldIssuer := seedIssuer(ctx, t, pool, 9501)
	id := seedProviderAccount(ctx, t, pool, repo, oldIssuer, taxID, appKey, "ACTIVE", true)

	row := readProviderRow(ctx, t, pool, id)
	cutover := time.Now().UTC().Add(time.Hour)
	if ok, err := repo.SetAutomationCutover(ctx, id, row.Version, cutover, time.Now().UTC()); err != nil || !ok {
		t.Fatalf("設定切點失敗：ok=%v err=%v", ok, err)
	}

	newIssuer := seedIssuer(ctx, t, pool, 9502)
	if err := repo.Create(ctx, newAccount(newIssuer+1, newIssuer, taxID, appKey)); err == nil {
		t.Fatal("撤銷之前，第二個 issuer 不該綁得到同一組憑證")
	}

	row = readProviderRow(ctx, t, pool, id)
	if ok, err := repo.Revoke(ctx, id, row.Version, "賣家離場", time.Now().UTC()); err != nil || !ok {
		t.Fatalf("Revoke 失敗：ok=%v err=%v", ok, err)
	}

	after := readProviderRow(ctx, t, pool, id)
	if after.Status != "REVOKED" {
		t.Fatalf("狀態應為 REVOKED，實得 %q", after.Status)
	}
	if after.CutoverAt == nil {
		t.Fatal("撤銷不得清空 automation_cutover_at（歷史訂單的模式判定要用它）")
	}
	if err := repo.Create(ctx, newAccount(newIssuer+1, newIssuer, taxID, appKey)); err != nil {
		t.Fatalf("撤銷之後同一組憑證應可被新 issuer 綁定（uq_ipa_fingerprint 的述詞不含 REVOKED）：%v", err)
	}
}

func TestIntegration_RotationLifecycle(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	repo := NewProviderAccountRepository(pool, testKeyRing(t))

	t.Run("P13 驗證失敗保留原 key", func(t *testing.T) {
		issuer := seedIssuer(ctx, t, pool, 9601)
		oldKey := uniqueAppKey()
		id := seedProviderAccount(ctx, t, pool, repo, issuer, "12345678", oldKey, "ACTIVE", true)

		row := readProviderRow(ctx, t, pool, id)
		if err := repo.StartCredentialRotation(ctx, domain.StartCredentialRotation{
			ID: id, ProviderTaxID: "12345678", AppKey: uniqueAppKey(), ExpectedVersion: row.Version,
		}); err != nil {
			t.Fatalf("StartCredentialRotation: %v", err)
		}
		mid := readProviderRow(ctx, t, pool, id)
		if mid.Status != "ROTATION_PENDING" || mid.Pending == nil {
			t.Fatalf("輪替中應同時有 ROTATION_PENDING 與 pending_ciphertext：%+v", mid)
		}

		ok, err := repo.AbortCredentialRotation(ctx, id, mid.Version, "憑證驗證失敗", time.Now().UTC())
		if err != nil || !ok {
			t.Fatalf("AbortCredentialRotation：ok=%v err=%v", ok, err)
		}
		after := readProviderRow(ctx, t, pool, id)
		if after.Status != "ACTIVE" || after.Pending != nil {
			t.Fatalf("P13 之後應回 ACTIVE 且 pending 三欄全清：%+v", after)
		}
		if err := repo.WithDecryptedCredential(ctx, id, func(_, appKey string) error {
			if appKey != oldKey {
				t.Fatalf("P13 之後現行憑證被覆蓋了：got %q want %q", appKey, oldKey)
			}
			return nil
		}); err != nil {
			t.Fatalf("WithDecryptedCredential: %v", err)
		}
	})

	t.Run("P12 扶正", func(t *testing.T) {
		issuer := seedIssuer(ctx, t, pool, 9602)
		id := seedProviderAccount(ctx, t, pool, repo, issuer, "12345678", uniqueAppKey(), "ACTIVE", true)
		newKey := uniqueAppKey()

		row := readProviderRow(ctx, t, pool, id)
		if err := repo.StartCredentialRotation(ctx, domain.StartCredentialRotation{
			ID: id, ProviderTaxID: "12345678", AppKey: newKey, ExpectedVersion: row.Version,
		}); err != nil {
			t.Fatalf("StartCredentialRotation: %v", err)
		}
		mid := readProviderRow(ctx, t, pool, id)
		if err := repo.PromoteCredential(ctx, domain.PromoteCredential{
			ID: id, ProviderTaxID: "12345678", AppKey: newKey,
			NextStatus: "ACTIVE", ExpectedVersion: mid.Version,
		}); err != nil {
			t.Fatalf("PromoteCredential: %v", err)
		}
		after := readProviderRow(ctx, t, pool, id)
		if after.Status != "ACTIVE" || after.Pending != nil {
			t.Fatalf("P12 之後應為 ACTIVE 且 pending 三欄全清：%+v", after)
		}
		if err := repo.WithDecryptedCredential(ctx, id, func(_, appKey string) error {
			if appKey != newKey {
				t.Fatalf("扶正之後現行憑證應為新 key：got %q want %q", appKey, newKey)
			}
			return nil
		}); err != nil {
			t.Fatalf("WithDecryptedCredential: %v", err)
		}
	})

	t.Run("P11 只能從 ACTIVE", func(t *testing.T) {
		issuer := seedIssuer(ctx, t, pool, 9603)
		id := seedProviderAccount(ctx, t, pool, repo, issuer, "12345678", uniqueAppKey(), "INVALID_CREDENTIAL", true)
		row := readProviderRow(ctx, t, pool, id)
		err := repo.StartCredentialRotation(ctx, domain.StartCredentialRotation{
			ID: id, ProviderTaxID: "12345678", AppKey: uniqueAppKey(), ExpectedVersion: row.Version,
		})
		if err == nil {
			t.Fatal("非 ACTIVE 的列不該進得了 ROTATION_PENDING")
		}
		after := readProviderRow(ctx, t, pool, id)
		if after.Status != "INVALID_CREDENTIAL" || after.Pending != nil {
			t.Fatalf("守衛不成立時不得寫入任何欄位：%+v", after)
		}
	})
}
