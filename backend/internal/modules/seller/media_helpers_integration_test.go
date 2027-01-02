//go:build integration

package seller_test

import (
	"context"
	"fmt"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
)

func (f *fixture) newMedia(t *testing.T) *sellerfixture.MediaProbe {
	t.Helper()
	return sellerfixture.NewMediaProbe(t, f.db, func() time.Time { return f.now })
}

func (f *fixture) stagePublic(t *testing.T, uploader media.Uploader) (string, uuid.UUID) {
	t.Helper()
	return f.media.StagePublic(t, f.db, uploader)
}

func (f *fixture) logoToken(t *testing.T, accountID ids.AccountID) string {
	t.Helper()
	token, _ := f.stagePublic(t, media.Uploader{AccountID: accountID})
	return token
}

func (f *fixture) stageSecure(t *testing.T, uploader media.Uploader, data []byte) (string, uuid.UUID) {
	t.Helper()
	return f.media.StageSecure(t, f.db, uploader, data)
}

func (f *fixture) assetState(t *testing.T, assetID uuid.UUID) string {
	t.Helper()
	st, err := media.AssetStateOf(context.Background(), f.db, assetID)
	must(t, err)
	return string(st)
}

func (f *fixture) wantAsset(t *testing.T, assetID uuid.UUID, want string) {
	t.Helper()
	if got := f.assetState(t, assetID); got != want {
		t.Fatalf("資產 %s state=%s，預期 %s", assetID, got, want)
	}
}

func (f *fixture) objectKey(t *testing.T, assetID uuid.UUID) string {
	t.Helper()
	var key string
	must(t, f.db.Conn(context.Background()).QueryRow(context.Background(), "SELECT object_key FROM media.assets WHERE id=$1", assetID).Scan(&key))
	return key
}

type storeAssetIDs struct{ logo, cover *uuid.UUID }

func (f *fixture) storeAssets(t *testing.T, storeID ids.StoreID) storeAssetIDs {
	t.Helper()
	var out storeAssetIDs
	must(t, f.db.Conn(context.Background()).QueryRow(context.Background(),
		"SELECT logo_asset_id, cover_asset_id FROM seller.stores WHERE store_id=$1", storeID).Scan(&out.logo, &out.cover))
	return out
}

func (f *fixture) readSecureCalls() int { return f.media.Reads() }

func (f *fixture) stageDocs(t *testing.T, accountID ids.AccountID, n int) ([]string, []uuid.UUID) {
	t.Helper()
	tokens, assets := make([]string, n), make([]uuid.UUID, n)
	for i := range n {
		tokens[i], assets[i] = f.stageSecure(t, media.Uploader{AccountID: accountID}, docBytes(i))
	}
	return tokens, assets
}

func docBytes(i int) []byte {
	return []byte(fmt.Sprintf("%%PDF-1.4 document %d", i))
}

func (f *fixture) documentAssets(t *testing.T, applicationID string) []uuid.UUID {
	t.Helper()
	rows, err := f.db.Conn(context.Background()).Query(context.Background(), "SELECT asset_id FROM seller.kyc_documents WHERE application_id = $1::uuid ORDER BY position", applicationID)
	must(t, err)
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		must(t, rows.Scan(&id))
		out = append(out, id)
	}
	must(t, rows.Err())
	return out
}

func evidencePDF(name string) []byte { return sellerfixture.EvidencePDF(name) }

func (f *fixture) markAssetDeleted(t *testing.T, ctx context.Context, id uuid.UUID) {
	t.Helper()
	must(t, f.db.InTx(ctx, func(ctx context.Context) error { return f.media.MarkDeleted(ctx, []uuid.UUID{id}) }))
}
