//go:build integration

package evidence

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type socialContentMatcher struct {
	registrations []contentmatch.Registration
	kept          []pdq.Hash
	alignment     contentmatch.SampleAlignment
}

func (m *socialContentMatcher) Register(_ context.Context, registration contentmatch.Registration) error {
	m.registrations = append(m.registrations, registration)
	return nil
}

func (m *socialContentMatcher) AlignContentSamples(_ context.Context, _ uuid.UUID, _ contentkind.Kind, _ uuid.UUID, keep []pdq.Hash, _ []contentkind.Kind) (contentmatch.SampleAlignment, error) {
	m.kept = keep
	return m.alignment, nil
}

func TestOnlyTheChosenPostImageIsRegisteredWithItsSnapshot(t *testing.T) {
	t.Parallel()
	database := pg.NewDB(t, testdb.Migrations(migrate.Module{Name: "social", Dir: os.DirFS("../../db/migrations")}))
	assetID := uuid.NewV7()
	rootMeasureID, derivedMeasureID, postID, snapshotID := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	at := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	quality := int16(80)
	hash := pdq.Hash{1}
	content, err := json.Marshal(Content{Body: "貼文", PostID: postID, Images: []Image{{OriginalAssetID: assetID, SecureAssetID: uuid.NewV7(), PDQHash: hash[:], PDQQuality: &quality}}})
	if err != nil {
		t.Fatal(err)
	}
	matcher := &socialContentMatcher{}
	service := &Service{
		db: database, contentmatch: matcher,
		linkedIDs: func(context.Context, db.DBTX, int64) ([]int64, error) { return nil, nil }, newID: uuid.NewV7,
	}
	digest := sha256.Sum256(content)
	in := contentaction.SampleRegistration{
		MeasureID: derivedMeasureID, DerivedFromMeasureID: &rootMeasureID, StoreID: 703, AccountID: 704, PrimaryCategory: policy.IPInfringement, OccurredAt: at,
		Content:  contentkind.ContentRef{Kind: contentkind.Post, ID: postID},
		Snapshot: contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerSocial, SnapshotID: snapshotID},
	}
	if err := database.InTx(t.Context(), func(ctx context.Context) error {
		if _, err := service.q(ctx).InsertEvidenceSnapshot(ctx, store.InsertEvidenceSnapshotParams{
			ID: snapshotID, CaptureID: uuid.NewV7(), ContentKind: string(contentkind.Post), ContentID: postID, StoreID: 703,
			AuthorKind: "STORE", AuthorID: 703, CapturedAt: at, Content: content, ContentSha256: digest[:], CreatedAt: at,
		}); err != nil {
			return err
		}
		in.Choice = &contentaction.ImageChoice{}
		if registered, err := service.RegisterViolatingImages(ctx, in); err != nil || registered != 0 {
			t.Errorf("no violating image: registered=%d err=%v", registered, err)
		}
		in.Choice = &contentaction.ImageChoice{AssetIDs: []uuid.UUID{uuid.NewV7()}}
		if _, err := service.RegisterViolatingImages(ctx, in); !errors.Is(err, contentaction.ErrImageNotInContent) {
			t.Errorf("an image of other content: %v", err)
		}
		in.Choice = &contentaction.ImageChoice{AssetIDs: []uuid.UUID{assetID}}
		_, err := service.RegisterViolatingImages(ctx, in)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(matcher.registrations) != 1 {
		t.Fatalf("registrations = %d, want 1", len(matcher.registrations))
	}
	registration := matcher.registrations[0]
	if registration.AssetID != assetID || registration.SnapshotID != snapshotID || registration.MeasureID != derivedMeasureID || registration.RootMeasureID != rootMeasureID || registration.ContentKind != contentkind.Post || len(registration.ApplicableKinds) != 2 || registration.ApplicableKinds[0] != contentkind.Product || registration.ApplicableKinds[1] != contentkind.Post {
		t.Fatalf("registration = %+v", registration)
	}
}
