package measurepb

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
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

func TestOwnerContentsUsesExcerptsForListsAndSnapshotsForDetail(t *testing.T) {
	id, snapshotID := uuid.NewV7(), uuid.NewV7()
	calls := []*evidenceCalls{{}, {}, {}}
	body := string(make([]rune, moderation.ExcerptRunes+2))
	src := NewContentSource(socialSourceFake{c: calls[0], rows: []social.EvidenceSnapshot{{ID: snapshotID, Kind: contentkind.Kind("POST"), ContentID: id, Content: social.EvidenceContent{Body: body, AuthoredAt: time.Now(), Images: []social.EvidenceImage{{}}}}}}, imSourceFake{calls[1]}, reviewSourceFake{calls[2]})
	m := moderation.Measure{ID: id, Contents: []moderation.MeasureContent{{ContentRef: contentkind.ContentRef{Kind: contentkind.Post, ID: id}, EvidenceRef: &contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerSocial, SnapshotID: snapshotID}}}}
	got, err := src.MeasureEvidence(context.Background(), []moderation.Measure{m}, false)
	if err != nil {
		t.Fatal(err)
	}
	e := got[EvidenceKey{MeasureID: id, Kind: contentkind.Post, ID: id}]
	if e.Body != moderation.Excerpt(body) || e.ImageCount != 1 {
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
	if got := detail[EvidenceKey{MeasureID: id, Kind: contentkind.Post, ID: id}].Body; got != body {
		t.Fatalf("detail evidence body = %q, want full snapshot", got)
	}
	if calls[0].snapshots != 1 || calls[1].snapshots != 0 || calls[2].snapshots != 0 {
		t.Fatalf("detail lookups: %+v", calls)
	}
}

func TestOwnerContentsQueriesOnlyInvolvedOwners(t *testing.T) {
	id := uuid.NewV7()
	calls := []*evidenceCalls{{}, {}, {}}
	src := NewContentSource(socialSourceFake{c: calls[0]}, imSourceFake{calls[1]}, reviewSourceFake{calls[2]})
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
					m := moderation.Measure{ID: id, Contents: []moderation.MeasureContent{{ContentRef: contentkind.ContentRef{Kind: tc.kind, ID: id}, EvidenceRef: &contentkind.EvidenceSnapshotRef{OwnerKind: owner, SnapshotID: id}}}}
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
