package measure

import (
	"context"
	"errors"
	"slices"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

func sampledKind(kind contentkind.Kind) bool {
	return kind == contentkind.Product || kind == contentkind.Post
}

func imageError(err error, content string) error {
	switch {
	case errors.Is(err, contentaction.ErrContentChanged):
		return apperr.ForUser(apperr.KindVersionConflict, text.MeasureTakedownContentChanged()).On(content + ".SeenIdentity")
	case errors.Is(err, contentaction.ErrImageChoiceRequired):
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureTakedownImageChoiceRequired()).On(content + ".Images")
	case errors.Is(err, contentaction.ErrImageChoiceNotAllowed):
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureTakedownImageChoiceNotAllowed()).On(content + ".Images")
	case errors.Is(err, contentaction.ErrImageNotInContent):
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureTakedownImageNotInContent()).On(content + ".Images")
	case errors.Is(err, contentaction.ErrImageRepeated):
		return apperr.ForUser(apperr.KindInvalidInput, text.MeasureTakedownImageRepeated()).On(content + ".Images")
	default:
		return err
	}
}

func contentField(i int) string { return apperr.IndexedField(takedownField+".Contents", i) }

func changedContentError(err error, contents []sanction.TakedownContent) error {
	var changed *contentaction.ContentChangedError
	if !errors.As(err, &changed) {
		return err
	}
	i := slices.IndexFunc(contents, func(c sanction.TakedownContent) bool { return c.ContentRef == changed.Content })
	if i < 0 {
		return err
	}
	return imageError(err, contentField(i))
}

func seenIdentities(takedown *sanction.ContentTakedown) map[contentkind.ContentRef]string {
	if takedown == nil {
		return nil
	}
	seen := map[contentkind.ContentRef]string{}
	for _, c := range takedown.Contents {
		if c.SeenIdentity != "" {
			seen[c.ContentRef] = c.SeenIdentity
		}
	}
	return seen
}

func (s *Service) registerImages(ctx context.Context, contents []sanction.TakedownContent, created sanction.MeasureCreated) (int, error) {
	registered := 0
	for i, c := range contents {
		if !sampledKind(c.Kind) {
			continue
		}
		snapshot, ok := created.EvidenceSnapshots[c.ContentRef]
		if !ok {
			if c.Images != nil {
				return 0, imageError(contentaction.ErrImageChoiceNotAllowed, contentField(i))
			}
			continue
		}
		count, err := s.d.Content.RegisterViolatingImages(ctx, contentaction.SampleRegistration{
			MeasureID: created.MeasureID, DerivedFromMeasureID: created.DerivedFromMeasureID, StoreID: created.StoreID, AccountID: created.AccountID,
			PrimaryCategory: created.PrimaryCategory, OccurredAt: created.OccurredAt, EndsAt: created.EndsAt, Content: c.ContentRef, Snapshot: snapshot, Choice: c.Images,
		})
		if err != nil {
			return 0, imageError(err, contentField(i))
		}
		registered += count
	}
	return registered, nil
}

func chosenAssets(choice *contentaction.ImageChoice) []ids.AssetID {
	assetIDs := append([]ids.AssetID{}, choice.AssetIDs...)
	slices.SortFunc(assetIDs, ids.AssetID.Compare)
	return assetIDs
}

func saveImageChoice(ctx context.Context, q *store.Queries, measureID uuid.UUID, ref contentkind.ContentRef, choice *contentaction.ImageChoice, chosenAt time.Time) error {
	if choice == nil {
		return nil
	}
	rows, err := q.SetMeasureContentImages(ctx, store.SetMeasureContentImagesParams{
		MeasureID: measureID, ContentKind: string(ref.Kind), ContentID: ref.ID, AssetIds: ids.UUIDs(chosenAssets(choice)), ChosenAt: chosenAt,
	})
	if err == nil && rows != 1 {
		return errors.New("moderation: the measure has no such content to record its images on")
	}
	return err
}

func (s *Service) sampleConfirmed(ctx context.Context, q *store.Queries, review store.ModerationMatchReview, target store.ModerationMeasure, category policy.Category, choice *contentaction.ImageChoice, now time.Time) error {
	ref := contentkind.ContentRef{Kind: contentkind.Kind(review.ContentKind), ID: review.ContentID}
	snapshot := sanction.EvidenceRefOf(review.EvidenceOwnerKind, review.EvidenceSnapshotID)
	if snapshot == nil {
		if choice != nil {
			return imageError(contentaction.ErrImageChoiceNotAllowed, contentField(0))
		}
		return nil
	}
	count, err := s.d.Content.RegisterViolatingImages(ctx, contentaction.SampleRegistration{
		MeasureID: target.ID, DerivedFromMeasureID: target.DerivedFromMeasureID, StoreID: review.StoreID, AccountID: target.AccountID,
		PrimaryCategory: category, OccurredAt: now, EndsAt: target.EndsAt, Content: ref, Snapshot: *snapshot, Choice: choice, Reconfirmed: true,
	})
	if err != nil {
		return imageError(err, contentField(0))
	}
	if err := saveImageChoice(ctx, q, target.ID, ref, choice, now); err != nil {
		return err
	}
	if count == 0 {
		return nil
	}
	return s.enqueueBackfill(ctx, target.ID)
}
