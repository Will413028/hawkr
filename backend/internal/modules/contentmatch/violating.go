package contentmatch

import (
	"context"
	"slices"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
)

type ViolatingImage struct {
	AssetID     ids.AssetID
	Fingerprint pdq.Hash
	Quality     int16
	Detectable  bool
}

type ViolatingImages struct {
	contentaction.SampleRegistration
	Title            string
	SnapshotID       uuid.UUID
	Images           []ViolatingImage
	LinkedAccountIDs []ids.AccountID
}

func (m *Module) RegisterViolating(ctx context.Context, in ViolatingImages) (int, error) {
	assetIDs := make([]ids.AssetID, len(in.Images))
	for i, image := range in.Images {
		assetIDs[i] = image.AssetID
	}
	chosen, err := in.Choice.Select(assetIDs)
	if err != nil {
		return 0, err
	}
	picked := make([]ViolatingImage, 0, len(in.Images))
	for _, image := range in.Images {
		if chosen[image.AssetID] && image.Detectable {
			delete(chosen, image.AssetID)
			picked = append(picked, image)
		}
	}
	applicable := in.PrimaryCategory.ApplicableContentKinds()
	var alignment SampleAlignment
	if in.Reconfirmed {
		keep := make([]pdq.Hash, len(picked))
		for i, image := range picked {
			keep[i] = image.Fingerprint
		}
		if alignment, err = m.AlignContentSamples(ctx, in.MeasureID, in.Content.Kind, in.Content.ID, keep, applicable); err != nil {
			return 0, err
		}
	}
	registered := 0
	if alignment.Widened || alignment.Reenabled {
		registered++
	}
	picked = slices.DeleteFunc(picked, func(image ViolatingImage) bool { return slices.Contains(alignment.Retained, image.Fingerprint) })
	if len(picked) == 0 {
		return registered, nil
	}
	for _, image := range picked {
		if err := m.Register(ctx, Registration{
			ID: ids.New[ids.BankEntryID](uuid.NewV7), MeasureID: in.MeasureID, RootMeasureID: in.RootMeasureID(), ApplicableKinds: applicable, ContentKind: in.Content.Kind, ContentID: in.Content.ID,
			OwnerAccountID: in.AccountID, LinkedAccountIDs: in.LinkedAccountIDs, Fingerprint: image.Fingerprint,
			Quality: image.Quality, Title: in.Title, EndsAt: in.EndsAt, CreatedAt: in.OccurredAt,
			SnapshotID: in.SnapshotID, AssetID: image.AssetID,
		}); err != nil {
			return 0, err
		}
		registered++
	}
	return registered, nil
}
