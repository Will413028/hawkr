//go:build integration

package evidence

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"os"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type catalogContentMatcher struct {
	calls []contentmatch.ViolatingImages
}

func (m *catalogContentMatcher) RegisterViolating(_ context.Context, in contentmatch.ViolatingImages) (int, error) {
	m.calls = append(m.calls, in)
	return len(m.calls), nil
}

func TestSnapshotImagesAreHandedOverWithTheirSnapshot(t *testing.T) {
	t.Parallel()
	database := pg.NewDB(t, testdb.Migrations(migrate.Module{Name: "catalog", Dir: os.DirFS("../../db/migrations")}))
	chosen, skipped, blurry := ids.New[ids.AssetID](uuid.NewV7), ids.New[ids.AssetID](uuid.NewV7), ids.New[ids.AssetID](uuid.NewV7)
	rootMeasureID, derivedMeasureID, productID, snapshotID := ids.New[ids.MeasureID](uuid.NewV7), ids.New[ids.MeasureID](uuid.NewV7), uuid.NewV7(), uuid.NewV7()
	at := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	sharp, poor := int16(80), int16(49)
	hash := func(first byte) []byte { h := pdq.Hash{first}; return h[:] }
	content, err := json.Marshal(SnapshotContent{Title: "商品", Gallery: []SnapshotImage{
		{OriginalAssetID: chosen, SecureAssetID: ids.New[ids.AssetID](uuid.NewV7), PDQHash: hash(1), PDQQuality: &sharp},
		{OriginalAssetID: skipped, SecureAssetID: ids.New[ids.AssetID](uuid.NewV7), PDQHash: hash(2), PDQQuality: &sharp},
		{OriginalAssetID: blurry, SecureAssetID: ids.New[ids.AssetID](uuid.NewV7), PDQHash: hash(3), PDQQuality: &poor},
	}})
	if err != nil {
		t.Fatal(err)
	}
	matcher := &catalogContentMatcher{}
	service := &Service{
		db: database, contentmatch: matcher,
		linkedIDs: func(context.Context, db.DBTX, ids.AccountID) ([]ids.AccountID, error) {
			return []ids.AccountID{idfixture.Account(703)}, nil
		}, newID: uuid.NewV7,
	}
	digest := sha256.Sum256(content)
	var registered int
	if err := database.InTx(t.Context(), func(ctx context.Context) error {
		if _, err := database.Conn(ctx).Exec(ctx, `WITH category AS (
			INSERT INTO catalog.categories (id, name, position) VALUES (uuidv7(), '{"zh-TW": "選圖測試"}', 0) RETURNING id
		)
		INSERT INTO catalog.products (id, store_id, category_id, title, status, min_price, max_price, currency, created_at, updated_at)
		SELECT $1, '00000000-0000-7000-800c-0000000002bd', id, '商品', 'DRAFT', 100, 100, 'TWD', $2, $2 FROM category`, productID, at); err != nil {
			return err
		}
		if _, err := service.q(ctx).InsertEvidenceSnapshot(ctx, store.InsertEvidenceSnapshotParams{
			ID: snapshotID, CaptureID: uuid.NewV7(), ProductID: productID, StoreID: idfixture.Store(701),
			CapturedAt: at, ContentVersion: 1, Content: content, ContentSha256: digest[:], CreatedAt: at,
		}); err != nil {
			return err
		}
		in := contentaction.SampleRegistration{
			MeasureID: derivedMeasureID, DerivedFromMeasureID: &rootMeasureID, StoreID: idfixture.Store(701), AccountID: idfixture.Account(702),
			PrimaryCategory: policy.IPInfringement, OccurredAt: at,
			Content:  contentkind.ContentRef{Kind: contentkind.Product, ID: productID},
			Snapshot: contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerCatalog, SnapshotID: snapshotID},
			Choice:   &contentaction.ImageChoice{AssetIDs: []ids.AssetID{chosen, blurry}},
		}
		registered, err = service.RegisterViolatingImages(ctx, in)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if registered != 1 || len(matcher.calls) != 1 {
		t.Fatalf("registered = %d, calls = %d, want one hand over", registered, len(matcher.calls))
	}
	call := matcher.calls[0]
	want := []contentmatch.ViolatingImage{
		{AssetID: chosen, Fingerprint: pdq.Hash{1}, Quality: sharp, Detectable: true},
		{AssetID: skipped, Fingerprint: pdq.Hash{2}, Quality: sharp, Detectable: true},
		{AssetID: blurry},
	}
	if call.SnapshotID != snapshotID || call.Title != "商品" || call.MeasureID != derivedMeasureID || call.RootMeasureID() != rootMeasureID || !slices.Equal(call.LinkedAccountIDs, []ids.AccountID{idfixture.Account(703)}) || !slices.Equal(call.Images, want) {
		t.Fatalf("call = %+v", call)
	}
}
