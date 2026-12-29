//go:build integration

package moderation

import (
	"context"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
)

func (f *fixture) allImages(ref contentkind.ContentRef) (*contentaction.ImageChoice, string) {
	if f.social == nil || f.catalog == nil || (ref.Kind != contentkind.Product && ref.Kind != contentkind.Post) {
		return nil, ""
	}
	current, err := f.module.TakedownImages(context.Background(), ref)
	if err != nil || len(current.Images) == 0 {
		return nil, ""
	}
	choice := &contentaction.ImageChoice{}
	for _, image := range current.Images {
		choice.AssetIDs = append(choice.AssetIDs, image.AssetID)
	}
	return choice, current.Identity
}

func (f *fixture) withImages(contents []TakedownContent) []TakedownContent {
	for i := range contents {
		if contents[i].Images == nil {
			contents[i].Images, contents[i].SeenIdentity = f.allImages(contents[i].ContentRef)
		}
	}
	return contents
}

func (f *fixture) chosen(in DecideInput) DecideInput {
	ctx := context.Background()
	if in.Action != ActionTakedown || f.social == nil || f.catalog == nil {
		return in
	}
	d, err := f.module.Case(ctx, in.CaseID)
	if err != nil {
		return in
	}
	ref := contentkind.ContentRef{Kind: contentkind.Kind(d.Case.Target.Kind), ID: d.Case.Target.ContentID}
	if ref.Kind != contentkind.Product && ref.Kind != contentkind.Post {
		return in
	}
	if active, err := f.module.ActiveTakedownOfContent(ctx, ref); err != nil || active != nil {
		return in
	}
	for _, s := range d.Snapshots {
		picked := in.Submission != nil && s.ReportID == in.Submission.ReportID && s.Seq == in.Submission.Seq
		if !picked && (in.Submission != nil || ref.Kind != contentkind.Post) {
			continue
		}
		choice := f.snapshotImages(ref.Kind, s.SnapshotID)
		if choice == nil {
			return in
		}
		snapshot := s.SnapshotID
		in.Submission, in.SeenSnapshotID, in.Images = &SubmissionRef{ReportID: s.ReportID, Seq: s.Seq}, &snapshot, choice
		break
	}
	return in
}

func (f *fixture) snapshotImages(kind contentkind.Kind, snapshotID uuid.UUID) *contentaction.ImageChoice {
	ctx := context.Background()
	choice := &contentaction.ImageChoice{}
	if kind == contentkind.Post {
		snapshots, err := f.social.EvidenceSnapshotsByIDs(ctx, []uuid.UUID{snapshotID})
		if err != nil {
			return nil
		}
		for _, snapshot := range snapshots {
			for _, image := range snapshot.Content.Images {
				choice.AssetIDs = append(choice.AssetIDs, image.OriginalAssetID)
			}
		}
	} else {
		snapshots, err := f.catalog.EvidenceSnapshotsByIDs(ctx, []uuid.UUID{snapshotID})
		if err != nil {
			return nil
		}
		for _, snapshot := range snapshots {
			for _, image := range snapshot.Content.Images() {
				choice.AssetIDs = append(choice.AssetIDs, image.OriginalAssetID)
			}
		}
	}
	if len(choice.AssetIDs) == 0 {
		return nil
	}
	return choice
}

func postImageChoice(t *testing.T, w *repostWorld, snapshotID uuid.UUID) *contentaction.ImageChoice {
	t.Helper()
	snapshots, err := w.social.EvidenceSnapshotsByIDs(context.Background(), []uuid.UUID{snapshotID})
	if err != nil {
		t.Fatal(err)
	}
	choice := &contentaction.ImageChoice{}
	for _, snapshot := range snapshots {
		for _, image := range snapshot.Content.Images {
			choice.AssetIDs = append(choice.AssetIDs, image.OriginalAssetID)
		}
	}
	if len(choice.AssetIDs) == 0 {
		return nil
	}
	return choice
}
