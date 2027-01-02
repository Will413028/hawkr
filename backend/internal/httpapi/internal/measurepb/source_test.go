package measurepb

import (
	"context"
	"slices"
	"testing"
	"time"
	"uuid"

	modsharedpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type evidenceCalls struct{ snapshots int }

type socialSourceFake struct {
	c    *evidenceCalls
	rows []social.EvidenceSnapshot
}

func (f socialSourceFake) AvailableLinks(context.Context, []uuid.UUID, []social.ForumThread) (social.LinkAvailability, error) {
	return social.LinkAvailability{}, nil
}

func (f socialSourceFake) EvidenceSnapshotsByIDs(_ context.Context, ids []uuid.UUID) ([]social.EvidenceSnapshot, error) {
	f.c.snapshots++
	for _, row := range f.rows {
		for _, id := range ids {
			if row.ID == id {
				return []social.EvidenceSnapshot{row}, nil
			}
		}
	}
	return nil, nil
}

type imSourceFake struct{ c *evidenceCalls }

func (f imSourceFake) EvidenceSnapshotsByIDs(context.Context, []uuid.UUID) ([]im.EvidenceSnapshot, error) {
	f.c.snapshots++
	return nil, nil
}

type reviewSourceFake struct{ c *evidenceCalls }

func (f reviewSourceFake) EvidenceSnapshotsByIDs(context.Context, []uuid.UUID) ([]review.EvidenceSnapshot, error) {
	f.c.snapshots++
	return nil, nil
}

type catalogSourceFake struct{ rows []catalog.EvidenceSnapshot }

func (f catalogSourceFake) EvidenceSnapshotsByIDs(_ context.Context, ids []uuid.UUID) ([]catalog.EvidenceSnapshot, error) {
	var out []catalog.EvidenceSnapshot
	for _, row := range f.rows {
		if slices.Contains(ids, row.ID) {
			out = append(out, row)
		}
	}
	return out, nil
}

func TestAProductTakedownShowsItsNameAndImagesAndIsClearedWithoutASnapshot(t *testing.T) {
	snapshotID, productID, original, secure := uuid.NewV7(), ids.New[ids.ProductID](uuid.NewV7), ids.New[ids.AssetID](uuid.NewV7), ids.New[ids.AssetID](uuid.NewV7)
	snapshot := catalog.EvidenceSnapshot{ID: snapshotID, ProductID: productID, Content: catalog.EvidenceSnapshotContent{
		Title: "有機蜂蜜", Gallery: []catalog.EvidenceSnapshotImage{{OriginalAssetID: original, SecureAssetID: secure, Alt: "瓶身"}},
	}}
	m := riskMeasureFixture()
	m.Kind = moderation.MeasureContentTakedown
	m.Contents = []moderation.MeasureContent{{
		ContentRef:  contentkind.ContentRef{Kind: contentkind.Product, ID: productID.UUID()},
		EvidenceRef: &contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerCatalog, SnapshotID: snapshotID},
	}}
	calls := []*evidenceCalls{{}, {}, {}}
	source := func(rows ...catalog.EvidenceSnapshot) *OwnerContents {
		return NewContentSource(socialSourceFake{c: calls[0]}, imSourceFake{calls[1]}, reviewSourceFake{calls[2]}, catalogSourceFake{rows: rows})
	}
	got, err := AdminMeasure(context.Background(), source(snapshot), m)
	if err != nil {
		t.Fatal(err)
	}
	ref := got.GetContents()[0]
	if ref.GetSnapshotState() != modsharedpb.ContentSnapshotState_CONTENT_SNAPSHOT_STATE_CAPTURED || ref.GetExcerpt() != "有機蜂蜜" || ref.GetAuthoredTime() != nil || ref.GetLink() != nil {
		t.Fatalf("product content ref = %v", ref)
	}
	want := "/api/files/admin/moderation/evidence_snapshots/" + snapshotID.String() + "/images/" + secure.String()
	if bodies := got.GetContentBodies(); len(bodies) != 1 || bodies[0].GetBody() != "有機蜂蜜" || len(bodies[0].GetImages()) != 1 || bodies[0].GetImages()[0].GetViewUri() != want || bodies[0].GetImages()[0].GetAlt() != "瓶身" {
		t.Fatalf("product content bodies = %v", got.GetContentBodies())
	}
	cleared, err := AdminMeasure(context.Background(), source(), m)
	if err != nil || cleared.GetContents()[0].GetSnapshotState() != modsharedpb.ContentSnapshotState_CONTENT_SNAPSHOT_STATE_CLEARED || cleared.GetContents()[0].GetExcerpt() != "" || len(cleared.GetContentBodies()) != 0 {
		t.Fatalf("cleared product = %v err=%v", cleared, err)
	}
}

func TestOwnerContentsRejectsAnUnknownOwnerKind(t *testing.T) {
	src := NewContentSource(nil, nil, nil, nil)
	if _, err := src.SnapshotEvidence(context.Background(), []contentkind.EvidenceSnapshotRef{{OwnerKind: "OTHER", SnapshotID: uuid.NewV7()}}); err == nil {
		t.Fatal("an unknown owner kind must not read as a cleared snapshot")
	}
}

func TestOwnerContentsUsesExcerptsForListsAndSnapshotsForDetail(t *testing.T) {
	id, snapshotID := ids.New[ids.MeasureID](uuid.NewV7), uuid.NewV7()
	calls := []*evidenceCalls{{}, {}, {}}
	body := string(make([]rune, moderation.ExcerptRunes+2))
	src := NewContentSource(socialSourceFake{c: calls[0], rows: []social.EvidenceSnapshot{{ID: snapshotID, Kind: contentkind.Kind("POST"), ContentID: id.UUID(), Content: social.EvidenceContent{Body: body, AuthoredAt: time.Now(), Images: []social.EvidenceImage{{}}}}}}, imSourceFake{calls[1]}, reviewSourceFake{calls[2]}, catalogSourceFake{})
	m := moderation.Measure{ID: id, Contents: []moderation.MeasureContent{{ContentRef: contentkind.ContentRef{Kind: contentkind.Post, ID: id.UUID()}, EvidenceRef: &contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerSocial, SnapshotID: snapshotID}}}}
	got, err := src.MeasureEvidence(context.Background(), []moderation.Measure{m}, false)
	if err != nil {
		t.Fatal(err)
	}
	e := got[EvidenceKey{MeasureID: id, Kind: contentkind.Post, ID: id.UUID()}]
	if e.Body != moderation.Excerpt(body) || len(e.Images) != 1 {
		t.Fatalf("mapped evidence=%+v", e)
	}
	if calls[0].snapshots != 1 || calls[1].snapshots != 0 || calls[2].snapshots != 0 {
		t.Fatalf("list lookups: %+v", calls)
	}
	for _, c := range calls {
		*c = evidenceCalls{}
	}
	detail, err := src.MeasureEvidence(context.Background(), []moderation.Measure{m}, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := detail[EvidenceKey{MeasureID: id, Kind: contentkind.Post, ID: id.UUID()}].Body; got != body {
		t.Fatalf("detail evidence body = %q, want full snapshot", got)
	}
	if calls[0].snapshots != 1 || calls[1].snapshots != 0 || calls[2].snapshots != 0 {
		t.Fatalf("detail lookups: %+v", calls)
	}
}

func TestOwnerContentsQueriesOnlyInvolvedOwners(t *testing.T) {
	id := ids.New[ids.MeasureID](uuid.NewV7)
	calls := []*evidenceCalls{{}, {}, {}}
	src := NewContentSource(socialSourceFake{c: calls[0]}, imSourceFake{calls[1]}, reviewSourceFake{calls[2]}, catalogSourceFake{})
	for _, tc := range []struct {
		name string
		kind contentkind.Kind
		want int
	}{{name: "social", kind: contentkind.Post, want: 0}, {name: "im", kind: contentkind.Kind(contentkind.ChatMessage), want: 1}, {name: "review reply", kind: contentkind.Kind(contentkind.ReviewReply), want: 2}} {
		t.Run(tc.name, func(t *testing.T) {
			for _, full := range []bool{false, true} {
				t.Run(map[bool]string{false: "list", true: "detail"}[full], func(t *testing.T) {
					for _, c := range calls {
						*c = evidenceCalls{}
					}
					owner := []contentkind.EvidenceOwnerKind{contentkind.EvidenceOwnerSocial, contentkind.EvidenceOwnerIM, contentkind.EvidenceOwnerReview}[tc.want]
					m := moderation.Measure{ID: id, Contents: []moderation.MeasureContent{{ContentRef: contentkind.ContentRef{Kind: tc.kind, ID: id.UUID()}, EvidenceRef: &contentkind.EvidenceSnapshotRef{OwnerKind: owner, SnapshotID: id.UUID()}}}}
					if _, err := src.MeasureEvidence(context.Background(), []moderation.Measure{m}, full); err != nil {
						t.Fatal(err)
					}
					for i, c := range calls {
						want := 0
						if i == tc.want {
							want = 1
						}
						if c.snapshots != want {
							t.Fatalf("owner %d calls = %+v, want snapshot lookup %d", i, c, want)
						}
					}
				})
			}
		})
	}
}
