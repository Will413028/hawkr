package seller

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/measurepb"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type fakeLinks struct {
	posts     map[uuid.UUID]bool
	threads   map[social.ForumThread]bool
	calls     *[][]uuid.UUID
	evidence  map[measurepb.EvidenceKey]measurepb.Evidence
	fullCalls *[]bool
}

func (f fakeLinks) AvailableLinks(_ context.Context, postIDs []uuid.UUID, threads []social.ForumThread) (social.LinkAvailability, error) {
	if f.calls != nil {
		*f.calls = append(*f.calls, postIDs)
	}
	out := social.LinkAvailability{Posts: map[uuid.UUID]bool{}, Threads: map[social.ForumThread]bool{}}
	for _, id := range postIDs {
		out.Posts[id] = f.posts[id]
	}
	for _, t := range threads {
		out.Threads[t] = f.threads[t]
	}
	return out, nil
}

func (f fakeLinks) MeasureEvidence(_ context.Context, _ []moderation.Measure, full bool) (map[measurepb.EvidenceKey]measurepb.Evidence, error) {
	if f.fullCalls != nil {
		*f.fullCalls = append(*f.fullCalls, full)
	}
	return f.evidence, nil
}

func (f fakeLinks) SnapshotEvidence(context.Context, []contentkind.EvidenceSnapshotRef) (map[uuid.UUID]measurepb.Evidence, error) {
	return nil, nil
}

var evidenceAuthoredAt = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

func linkedContent(m moderation.Measure, ev map[measurepb.EvidenceKey]measurepb.Evidence, kind contentkind.Kind, link measurepb.EvidenceLink) moderation.MeasureContent {
	c := moderation.MeasureContent{ContentRef: contentkind.ContentRef{Kind: kind, ID: uuid.NewV7()}}
	ev[measurepb.EvidenceKey{MeasureID: m.ID, Kind: kind, ID: c.ID}] = measurepb.Evidence{State: moderation.SnapshotCaptured, Body: "x", AuthoredAt: evidenceAuthoredAt, Link: link}
	return c
}

func TestSellerMeasureCarriesExcerptAuthoredTimeAndLink(t *testing.T) {
	ev := map[measurepb.EvidenceKey]measurepb.Evidence{}
	thread := uuid.NewV7()
	m := riskMeasureFixture()
	m.Kind = moderation.MeasureContentTakedown
	post := linkedContent(m, ev, contentkind.Post, measurepb.EvidenceLink{PostID: uuid.NewV7()})
	forum := linkedContent(m, ev, contentkind.ForumEntry, measurepb.EvidenceLink{StoreID: idfixture.Store(12), ThreadID: thread})
	m.Contents = []moderation.MeasureContent{post, forum}
	got, err := sellerMeasure(context.Background(), fakeLinks{evidence: ev, posts: map[uuid.UUID]bool{ev[measurepb.EvidenceKey{MeasureID: m.ID, Kind: post.Kind, ID: post.ID}].Link.PostID: true}}, m)
	if err != nil {
		t.Fatal(err)
	}
	c := got.GetContents()
	if !c[0].GetLinkAvailable() || c[1].GetLinkAvailable() {
		t.Errorf("link_available：%v", c)
	}
	if c[0].GetExcerpt() != "x" || !c[0].GetAuthoredTime().AsTime().Equal(evidenceAuthoredAt) || c[0].GetPostId() == "" || c[0].GetForumThread() != nil {
		t.Errorf("貼文 %v", c[0])
	}
	if c[1].GetPostId() != "" || c[1].GetForumThread().GetStoreId() != idfixture.Store(12).String() || c[1].GetForumThread().GetThreadId() != thread.String() {
		t.Errorf("討論區留言 %v", c[1])
	}
}
