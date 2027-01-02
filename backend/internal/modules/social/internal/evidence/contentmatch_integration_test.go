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

	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/store"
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

type socialContentMatcher struct {
	calls []contentmatch.ViolatingImages
}

func (m *socialContentMatcher) RegisterViolating(_ context.Context, in contentmatch.ViolatingImages) (int, error) {
	m.calls = append(m.calls, in)
	return len(m.calls), nil
}

func TestPostImagesAreHandedOverWithTheirSnapshot(t *testing.T) {
	t.Parallel()
	database := pg.NewDB(t, testdb.Migrations(migrate.Module{Name: "social", Dir: os.DirFS("../../db/migrations")}))
	assetID := ids.New[ids.AssetID](uuid.NewV7)
	rootMeasureID, derivedMeasureID, postID, snapshotID := ids.New[ids.MeasureID](uuid.NewV7), ids.New[ids.MeasureID](uuid.NewV7), uuid.NewV7(), uuid.NewV7()
	at := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	quality := int16(80)
	hash := pdq.Hash{1}
	content, err := json.Marshal(Content{Body: "貼文", PostID: postID, Images: []Image{{OriginalAssetID: assetID, SecureAssetID: ids.New[ids.AssetID](uuid.NewV7), PDQHash: hash[:], PDQQuality: &quality}}})
	if err != nil {
		t.Fatal(err)
	}
	matcher := &socialContentMatcher{}
	service := &Service{
		db: database, contentmatch: matcher,
		linkedIDs: func(context.Context, db.DBTX, ids.AccountID) ([]ids.AccountID, error) { return nil, nil }, newID: uuid.NewV7,
	}
	digest := sha256.Sum256(content)
	in := contentaction.SampleRegistration{
		MeasureID: derivedMeasureID, DerivedFromMeasureID: &rootMeasureID, StoreID: idfixture.Store(703), AccountID: idfixture.Account(704), PrimaryCategory: policy.IPInfringement, OccurredAt: at,
		Content:  contentkind.ContentRef{Kind: contentkind.Post, ID: postID},
		Snapshot: contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerSocial, SnapshotID: snapshotID},
	}
	if err := database.InTx(t.Context(), func(ctx context.Context) error {
		if _, err := service.q(ctx).InsertEvidenceSnapshot(ctx, store.InsertEvidenceSnapshotParams{
			ID: snapshotID, CaptureID: uuid.NewV7(), ContentKind: string(contentkind.Post), ContentID: postID, StoreID: idfixture.Store(703),
			AuthorKind: "STORE", AuthorID: idfixture.Store(703).UUID(), CapturedAt: at, Content: content, ContentSha256: digest[:], CreatedAt: at,
		}); err != nil {
			return err
		}
		in.Choice = &contentaction.ImageChoice{AssetIDs: []ids.AssetID{assetID}}
		_, err := service.RegisterViolatingImages(ctx, in)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(matcher.calls) != 1 {
		t.Fatalf("calls = %d, want 1", len(matcher.calls))
	}
	call := matcher.calls[0]
	want := []contentmatch.ViolatingImage{{AssetID: assetID, Fingerprint: hash, Quality: quality, Detectable: true}}
	if call.SnapshotID != snapshotID || call.Title != "貼文" || call.MeasureID != derivedMeasureID || call.RootMeasureID() != rootMeasureID || !slices.Equal(call.Images, want) {
		t.Fatalf("call = %+v", call)
	}
}
