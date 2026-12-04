//go:build integration

package review_test

import (
	"context"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

func TestReportEvidenceFreezeMissingTargetReturnsTypedNotFound(t *testing.T) {
	t.Parallel()
	f := setup(t)
	captureID := uuid.NewV7()
	err := f.db.InTx(context.Background(), func(ctx context.Context) error {
		_, err := f.module.FreezeEvidenceSnapshots(ctx, review.EvidenceFreezeInput{
			CaptureID: captureID, Holder: preservation.Holder{Kind: preservation.HolderReportCase, ID: captureID},
			AccountID: 1, CapturedAt: f.clock(), Refs: []review.EvidenceRef{{Kind: contentkind.Kind("REVIEW"), ID: uuid.NewV7()}},
		})
		return err
	})
	if apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("missing report target must return typed NotFound: %v", err)
	}
}
