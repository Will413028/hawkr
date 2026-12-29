//go:build integration

package app

import (
	"context"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
)

func currentImageChoice(m *moderation.Module, ref contentkind.ContentRef) (*contentaction.ImageChoice, string) {
	if ref.Kind != contentkind.Product && ref.Kind != contentkind.Post {
		return nil, ""
	}
	current, err := m.TakedownImages(context.Background(), ref)
	if err != nil || len(current.Images) == 0 {
		return nil, ""
	}
	choice := &contentaction.ImageChoice{}
	for _, image := range current.Images {
		choice.AssetIDs = append(choice.AssetIDs, image.AssetID)
	}
	return choice, current.Identity
}

func withImages(m *moderation.Module, contents []moderation.TakedownContent) []moderation.TakedownContent {
	for i := range contents {
		choice, identity := currentImageChoice(m, contents[i].ContentRef)
		contents[i].Images = choice
		if contents[i].EvidenceRef == nil {
			contents[i].SeenIdentity = identity
		}
	}
	return contents
}

func chosenDecision(m *moderation.Module, in moderation.DecideInput) moderation.DecideInput {
	ctx := context.Background()
	d, err := m.Case(ctx, in.CaseID)
	if err != nil || in.Action != moderation.ActionTakedown {
		return in
	}
	ref := contentkind.ContentRef{Kind: contentkind.Kind(d.Case.Target.Kind), ID: d.Case.Target.ContentID}
	choice, _ := currentImageChoice(m, ref)
	if choice == nil {
		return in
	}
	for _, s := range d.Snapshots {
		picked := in.Submission != nil && s.ReportID == in.Submission.ReportID && s.Seq == in.Submission.Seq
		if !picked && (in.Submission != nil || ref.Kind != contentkind.Post) {
			continue
		}
		snapshot := s.SnapshotID
		in.Submission, in.SeenSnapshotID, in.Images = &moderation.SubmissionRef{ReportID: s.ReportID, Seq: s.Seq}, &snapshot, choice
		break
	}
	return in
}

func chosenConfirmation(t *testing.T, posts *social.Module, products *catalog.Module, sanctions *moderation.Module, in moderation.ResolveMatchReviewInput) moderation.ResolveMatchReviewInput {
	t.Helper()
	ctx := context.Background()
	review, err := sanctions.GetMatchReview(ctx, in.ReviewID)
	if err != nil {
		t.Fatal(err)
	}
	if review.EvidenceRef == nil {
		return in
	}
	snapshot := review.EvidenceRef.SnapshotID
	in.SeenSnapshotID = &snapshot
	choice := &contentaction.ImageChoice{}
	switch review.EvidenceRef.OwnerKind {
	case contentkind.EvidenceOwnerSocial:
		found, err := posts.EvidenceSnapshotsByIDs(ctx, []uuid.UUID{snapshot})
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range found {
			for _, image := range s.Content.Images {
				choice.AssetIDs = append(choice.AssetIDs, image.OriginalAssetID)
			}
		}
	case contentkind.EvidenceOwnerCatalog:
		found, err := products.EvidenceSnapshotsByIDs(ctx, []uuid.UUID{snapshot})
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range found {
			for _, image := range s.Content.Images() {
				choice.AssetIDs = append(choice.AssetIDs, image.OriginalAssetID)
			}
		}
	case contentkind.EvidenceOwnerIM, contentkind.EvidenceOwnerReview:
		return in
	}
	if len(choice.AssetIDs) > 0 {
		in.Images = choice
	}
	return in
}
