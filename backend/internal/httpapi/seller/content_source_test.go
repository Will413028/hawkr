package seller

import (
	"context"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"testing"
	"time"
	"uuid"
)

type evidenceCalls struct{ snapshots, excerpts int }
type socialSourceFake struct {
	c   *evidenceCalls
	row social.EvidenceExcerpt
}

func (f socialSourceFake) AvailableLinks(context.Context, []uuid.UUID, []social.ForumThread) (social.LinkAvailability, error) {
	return social.LinkAvailability{}, nil
}
func (f socialSourceFake) EvidenceSnapshots(context.Context, string, []uuid.UUID) ([]social.EvidenceSnapshot, error) {
	f.c.snapshots++
	return nil, nil
}
func (f socialSourceFake) EvidenceExcerpts(context.Context, string, []uuid.UUID, int32) ([]social.EvidenceExcerpt, error) {
	f.c.excerpts++
	return []social.EvidenceExcerpt{f.row}, nil
}

type imSourceFake struct{ c *evidenceCalls }

func (f imSourceFake) EvidenceSnapshots(context.Context, string, []uuid.UUID) ([]im.EvidenceSnapshot, error) {
	f.c.snapshots++
	return nil, nil
}
func (f imSourceFake) EvidenceExcerpts(context.Context, string, []uuid.UUID, int32) ([]im.EvidenceExcerpt, error) {
	f.c.excerpts++
	return nil, nil
}

type reviewSourceFake struct{ c *evidenceCalls }

func (f reviewSourceFake) EvidenceSnapshots(context.Context, string, []uuid.UUID) ([]review.EvidenceSnapshot, error) {
	f.c.snapshots++
	return nil, nil
}
func (f reviewSourceFake) EvidenceExcerpts(context.Context, string, []uuid.UUID, int32) ([]review.EvidenceExcerpt, error) {
	f.c.excerpts++
	return nil, nil
}

type casesSourceFake struct{ c *evidenceCalls }

func (f casesSourceFake) CaseSnapshotViews(context.Context, []uuid.UUID) ([]moderation.CaseSnapshotView, error) {
	f.c.snapshots++
	return nil, nil
}
func (f casesSourceFake) CaseSnapshotExcerpts(context.Context, []uuid.UUID, int32) ([]moderation.CaseSnapshotView, error) {
	f.c.excerpts++
	return nil, nil
}
func TestOwnerContentsUsesExcerptsForListsAndSnapshotsForDetail(t *testing.T) {
	id := uuid.NewV7()
	calls := []*evidenceCalls{{}, {}, {}, {}}
	src := NewContentSource(socialSourceFake{c: calls[0], row: social.EvidenceExcerpt{SourceID: id, Kind: contentkind.Kind("POST"), ContentID: id, Excerpt: "short", ImageCount: 1, AuthoredAt: time.Now(), PostID: id}}, imSourceFake{calls[1]}, reviewSourceFake{calls[2]}, casesSourceFake{calls[3]})
	m := model.Measure{ID: id, Contents: []model.MeasureContent{{ContentRef: model.ContentRef{Kind: model.ContentPost, ID: id}}}}
	got, err := src.MeasureEvidence(context.Background(), []model.Measure{m}, false)
	if err != nil {
		t.Fatal(err)
	}
	e := got[EvidenceKey{MeasureID: id, Kind: model.ContentPost, ID: id}]
	if e.Body != "short" || e.ImageCount != 1 {
		t.Fatalf("mapped evidence=%+v", e)
	}
	if calls[0].excerpts != 1 || calls[1].excerpts != 0 || calls[2].excerpts != 0 || calls[3].excerpts != 0 {
		t.Fatalf("list methods: %+v", calls)
	}
	for _, c := range calls {
		*c = evidenceCalls{}
	}
	if _, err = src.MeasureEvidence(context.Background(), []model.Measure{m}, true); err != nil {
		t.Fatal(err)
	}
	if calls[0].snapshots != 1 || calls[1].snapshots != 0 || calls[2].snapshots != 0 || calls[3].snapshots != 0 {
		t.Fatalf("detail methods: %+v", calls)
	}
}

func TestOwnerContentsQueriesOnlyInvolvedOwners(t *testing.T) {
	id := uuid.NewV7()
	calls := []*evidenceCalls{{}, {}, {}, {}}
	src := NewContentSource(socialSourceFake{c: calls[0]}, imSourceFake{calls[1]}, reviewSourceFake{calls[2]}, casesSourceFake{calls[3]})
	for _, tc := range []struct {
		name string
		kind model.ContentKind
		want int
	}{{name: "social", kind: model.ContentPost, want: 0}, {name: "im", kind: model.ContentKind(contentkind.ChatMessage), want: 1}, {name: "review reply", kind: model.ContentKind(contentkind.ReviewReply), want: 2}} {
		t.Run(tc.name, func(t *testing.T) {
			for _, full := range []bool{false, true} {
				t.Run(map[bool]string{false: "list", true: "detail"}[full], func(t *testing.T) {
					for _, c := range calls {
						*c = evidenceCalls{}
					}
					m := model.Measure{ID: id, Contents: []model.MeasureContent{{ContentRef: model.ContentRef{Kind: tc.kind, ID: id}}}}
					if _, err := src.MeasureEvidence(context.Background(), []model.Measure{m}, full); err != nil {
						t.Fatal(err)
					}
					for i, c := range calls {
						want := 0
						if i == tc.want {
							want = 1
						}
						if full {
							if c.snapshots != want || c.excerpts != 0 {
								t.Fatalf("owner %d calls = %+v, want snapshots %d", i, c, want)
							}
						} else if c.excerpts != want || c.snapshots != 0 {
							t.Fatalf("owner %d calls = %+v, want excerpts %d", i, c, want)
						}
					}
				})
			}
		})
	}
}
