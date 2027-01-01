//go:build integration

package review_test

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestReportEvidenceFreezeMissingTargetReturnsTypedNotFound(t *testing.T) {
	t.Parallel()
	f := setup(t)
	captureID := uuid.NewV7()
	err := f.db.InTx(context.Background(), func(ctx context.Context) error {
		_, err := f.module.FreezeEvidenceSnapshots(ctx, review.EvidenceFreezeInput{
			CaptureID: captureID, Holder: preservation.Holder{Kind: preservation.HolderReportCase, ID: captureID},
			AccountID: idfixture.Account(1), CapturedAt: f.clock(), Refs: []review.EvidenceRef{{Kind: contentkind.Kind("REVIEW"), ID: uuid.NewV7()}},
		})
		return err
	})
	if apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("missing report target must return typed NotFound: %v", err)
	}
	var typed *apperr.Error
	if !errors.As(err, &typed) || errsentence.Of(typed) != "找不到這則評價" {
		t.Fatalf("missing report target must carry the catalog sentence: %v", err)
	}
}

func TestEvidenceFreezeMissingReplyTargetReturnsCatalogNotFound(t *testing.T) {
	t.Parallel()
	f := setup(t)
	storeID := f.exposableStore(t)
	withoutReply := f.submit(t, f.newBuyer(t), storeID, 710, 5, "好")
	cases := map[string]uuid.UUID{"unknown review": uuid.NewV7(), "review without reply": withoutReply.ID}
	for name, id := range cases {
		t.Run(name, func(t *testing.T) {
			captureID := uuid.NewV7()
			err := f.db.InTx(context.Background(), func(ctx context.Context) error {
				_, err := f.module.FreezeEvidenceSnapshots(ctx, review.EvidenceFreezeInput{
					CaptureID: captureID, Holder: preservation.Holder{Kind: preservation.HolderMeasure, ID: captureID},
					AccountID: idfixture.Account(1), CapturedAt: f.clock(), Refs: []review.EvidenceRef{{Kind: contentkind.ReviewReply, ID: id}},
				})
				return err
			})
			var typed *apperr.Error
			if !errors.As(err, &typed) || typed.Kind() != apperr.KindNotFound || errsentence.Of(typed) != "找不到這則評價" {
				t.Fatalf("missing reply target must return catalog NotFound: %v", err)
			}
		})
	}
}

func TestEvidenceFreezeInvalidCaptureIsPlainError(t *testing.T) {
	t.Parallel()
	f := setup(t)
	captureID := uuid.NewV7()
	err := f.db.InTx(context.Background(), func(ctx context.Context) error {
		_, err := f.module.FreezeEvidenceSnapshots(ctx, review.EvidenceFreezeInput{
			CaptureID: captureID, Holder: preservation.Holder{Kind: "OTHER", ID: captureID},
			AccountID: idfixture.Account(1), CapturedAt: f.clock(), Refs: []review.EvidenceRef{{Kind: contentkind.Kind("REVIEW"), ID: uuid.NewV7()}},
		})
		return err
	})
	var typed *apperr.Error
	if err == nil || errors.As(err, &typed) {
		t.Fatalf("invalid capture must be a plain caller-contract error: %v", err)
	}
}
