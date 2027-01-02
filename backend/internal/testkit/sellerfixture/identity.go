//go:build integration

package sellerfixture

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func HitAccounts(t testing.TB, d *db.DB, measureID uuid.UUID, exceptAccount ids.AccountID, at time.Time) []ids.AccountID {
	t.Helper()
	ctx := context.Background()
	rows, err := d.Conn(ctx).Query(ctx,
		"SELECT DISTINCT account_id FROM seller.measure_identity_hits($1::timestamptz) WHERE measure_id = $2 AND account_id <> $3 ORDER BY 1", at, measureID, exceptAccount)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []ids.AccountID
	for rows.Next() {
		var id ids.AccountID
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func IdentityBlocked(t testing.TB, m *seller.Module, accountID ids.AccountID, taxID string) bool {
	t.Helper()
	d := SaveDraft(t, m, CompanyDraft(accountID, taxID))
	_, err := m.SubmitKYC(context.Background(), seller.SubmitKYCInput{AcceptedAgreements: seller.CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: d.Version})
	if err != nil && apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("送出失敗的原因不是身分比對：%v", err)
	}
	return err != nil
}

func FingerprintRows(t testing.TB, d *db.DB, storeID ids.StoreID) int64 {
	t.Helper()
	var n int64
	if err := d.Conn(context.Background()).QueryRow(context.Background(), "SELECT count(*) FROM seller.account_identity_hashes WHERE source_store_id = $1 AND field = 'BANK_FINGERPRINT'", storeID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func CopyTaxHashes(t testing.TB, d *db.DB, fromStore, toStore ids.StoreID, now time.Time) {
	t.Helper()
	ctx := context.Background()
	tag, err := d.Conn(ctx).Exec(ctx, `INSERT INTO seller.account_identity_hashes (source_store_id, field, key_id, hash, account_id, created_at)
		SELECT $2, h.field, h.key_id, h.hash, s.account_id, $3 FROM seller.account_identity_hashes h, seller.stores s
		WHERE h.source_store_id = $1 AND h.field = 'TAX_ID' AND s.store_id = $2`, fromStore, toStore, now)
	if err != nil {
		t.Fatal(err)
	}
	if tag.RowsAffected() == 0 {
		t.Fatal("前提：來源店家要有統編 hash")
	}
}
