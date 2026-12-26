package seller

import (
	"context"
	"strings"
	"testing"
	"time"
	"uuid"

	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
)

type fakeLinks struct {
	posts     map[uuid.UUID]bool
	threads   map[social.ForumThread]bool
	calls     *[][]uuid.UUID
	evidence  map[EvidenceKey]Evidence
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

func (f fakeLinks) MeasureEvidence(_ context.Context, _ []model.Measure, full bool) (map[EvidenceKey]Evidence, error) {
	if f.fullCalls != nil {
		*f.fullCalls = append(*f.fullCalls, full)
	}
	return f.evidence, nil
}

var evidenceAuthoredAt = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

func linkedContent(m model.Measure, ev map[EvidenceKey]Evidence, kind contentkind.Kind, link EvidenceLink) model.MeasureContent {
	c := model.MeasureContent{ContentRef: contentkind.ContentRef{Kind: kind, ID: uuid.NewV7()}}
	ev[EvidenceKey{MeasureID: m.ID, Kind: kind, ID: c.ID}] = Evidence{State: model.SnapshotCaptured, Body: "x", AuthoredAt: evidenceAuthoredAt, Link: link}
	return c
}

func TestLinkAvailabilityFollowsTheTargetAndAsksOnce(t *testing.T) {
	livePost, deadPost, thread := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	var calls [][]uuid.UUID
	ev := map[EvidenceKey]Evidence{}
	src := fakeLinks{posts: map[uuid.UUID]bool{livePost: true}, threads: map[social.ForumThread]bool{{StoreID: 12, ThreadID: thread}: true}, calls: &calls, evidence: ev}
	m1 := riskMeasureFixture()
	m1.Kind = model.MeasureContentTakedown
	m1.Contents = []model.MeasureContent{
		linkedContent(m1, ev, contentkind.Post, EvidenceLink{PostID: livePost}),
		linkedContent(m1, ev, contentkind.Comment, EvidenceLink{PostID: deadPost}),
		linkedContent(m1, ev, contentkind.Comment, EvidenceLink{PostID: livePost}),
		linkedContent(m1, ev, contentkind.ForumEntry, EvidenceLink{StoreID: 12, ThreadID: thread}),
		linkedContent(m1, ev, contentkind.ForumEntry, EvidenceLink{StoreID: 12, ThreadID: uuid.NewV7()}),
		{ContentRef: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}},
	}
	m2 := m1
	got, err := adminMeasures(context.Background(), src, []model.Measure{m1, m2})
	if err != nil {
		t.Fatal(err)
	}
	want := []bool{true, false, true, true, false, false}
	for i := range got {
		for j, c := range got[i].GetContents() {
			if c.GetLinkAvailable() != want[j] {
				t.Errorf("措施 %d 內容 %d：link_available=%v，應為 %v", i, j, c.GetLinkAvailable(), want[j])
			}
		}
	}
	if len(calls) != 1 || len(calls[0]) != 2 {
		t.Fatalf("應只問一次、貼文目標去重成 2 個：%v", calls)
	}
	mine, err := sellerMeasure(context.Background(), src, m1)
	if err != nil || !mine.GetContents()[0].GetLinkAvailable() || mine.GetContents()[1].GetLinkAvailable() {
		t.Errorf("賣家端：%v err=%v", mine.GetContents(), err)
	}
}

func TestContentsWithoutEvidenceAreClearedAndNeedASource(t *testing.T) {
	var calls [][]uuid.UUID
	plain := riskMeasureFixture()
	if _, err := adminMeasures(context.Background(), fakeLinks{calls: &calls}, []model.Measure{plain}); err != nil || len(calls) != 0 {
		t.Fatalf("沒有目標：calls=%v err=%v", calls, err)
	}
	cleared := riskMeasureFixture()
	cleared.Contents = []model.MeasureContent{{ContentRef: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}}}
	got, err := adminMeasures(context.Background(), fakeLinks{calls: &calls}, []model.Measure{cleared})
	if err != nil || len(calls) != 0 {
		t.Fatalf("沒有快照不該問 social：calls=%v err=%v", calls, err)
	}
	c := got[0].GetContents()[0]
	if c.GetSnapshotState().String() != "CONTENT_SNAPSHOT_STATE_CLEARED" || c.GetExcerpt() != "" || c.GetLinkAvailable() {
		t.Errorf("沒有擁有模組的快照應是 CLEARED 且沒有內容：%v", c)
	}
	if _, err := adminMeasures(context.Background(), nil, []model.Measure{cleared}); err == nil {
		t.Fatal("有內容對象卻沒有來源應回錯誤")
	}
}

func TestAdminDetailCarriesTheFullBodyAndListsOnlyTheExcerpt(t *testing.T) {
	ev := map[EvidenceKey]Evidence{}
	m := riskMeasureFixture()
	m.Kind = model.MeasureContentTakedown
	c := linkedContent(m, ev, contentkind.Kind(contentkind.ChatMessage), EvidenceLink{})
	long := ""
	for range model.ExcerptRunes + 5 {
		long += "字"
	}
	ev[EvidenceKey{MeasureID: m.ID, Kind: c.Kind, ID: c.ID}] = Evidence{State: model.SnapshotCaptured, Body: long, AuthoredAt: evidenceAuthoredAt, ImageCount: 1}
	m.Contents = []model.MeasureContent{c}
	src := fakeLinks{evidence: ev}
	detail, err := adminMeasure(context.Background(), src, m)
	if err != nil || len(detail.GetContentBodies()) != 1 || detail.GetContentBodies()[0].GetBody() != long || detail.GetContentBodies()[0].GetImageCount() != 1 {
		t.Fatalf("詳情要帶全文：%v err=%v", detail.GetContentBodies(), err)
	}
	if got := detail.GetContents()[0].GetExcerpt(); got != model.Excerpt(long) || got == long {
		t.Errorf("摘要要截斷：%q", got)
	}
	list, err := adminMeasures(context.Background(), src, []model.Measure{m})
	if err != nil || len(list[0].GetContentBodies()) != 0 {
		t.Fatalf("清單不帶全文：%v err=%v", list[0].GetContentBodies(), err)
	}
}

func TestSellerMeasureCarriesExcerptAuthoredTimeAndLink(t *testing.T) {
	ev := map[EvidenceKey]Evidence{}
	thread := uuid.NewV7()
	m := riskMeasureFixture()
	m.Kind = model.MeasureContentTakedown
	post := linkedContent(m, ev, contentkind.Post, EvidenceLink{PostID: uuid.NewV7()})
	forum := linkedContent(m, ev, contentkind.ForumEntry, EvidenceLink{StoreID: 12, ThreadID: thread})
	m.Contents = []model.MeasureContent{post, forum}
	got, err := sellerMeasure(context.Background(), fakeLinks{evidence: ev}, m)
	if err != nil {
		t.Fatal(err)
	}
	c := got.GetContents()
	if c[0].GetExcerpt() != "x" || !c[0].GetAuthoredTime().AsTime().Equal(evidenceAuthoredAt) || c[0].GetPostId() == "" || c[0].GetForumThread() != nil {
		t.Errorf("貼文 %v", c[0])
	}
	if c[1].GetPostId() != "" || c[1].GetForumThread().GetStoreId() != "12" || c[1].GetForumThread().GetThreadId() != thread.String() {
		t.Errorf("討論區留言 %v", c[1])
	}
}

func TestListReadsUseExcerptsAndDetailUsesSnapshots(t *testing.T) {
	ev := map[EvidenceKey]Evidence{}
	m := riskMeasureFixture()
	m.Kind = model.MeasureContentTakedown
	c := linkedContent(m, ev, contentkind.Post, EvidenceLink{PostID: uuid.NewV7()})
	m.Contents = []model.MeasureContent{c}
	var calls []bool
	src := fakeLinks{evidence: ev, fullCalls: &calls}
	if _, err := adminMeasures(context.Background(), src, []model.Measure{m}); err != nil {
		t.Fatal(err)
	}
	if _, err := adminMeasure(context.Background(), src, m); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || calls[0] || !calls[1] {
		t.Fatalf("MeasureEvidence full calls = %v", calls)
	}
}

func TestListExcerptRequestsOneExtraRuneToMarkTruncation(t *testing.T) {
	ev := map[EvidenceKey]Evidence{}
	m := riskMeasureFixture()
	m.Kind = model.MeasureContentTakedown
	c := linkedContent(m, ev, contentkind.Post, EvidenceLink{})
	long := strings.Repeat("x", model.ExcerptRunes+2)
	ev[EvidenceKey{MeasureID: m.ID, Kind: c.Kind, ID: c.ID}] = Evidence{State: model.SnapshotCaptured, Body: long}
	m.Contents = []model.MeasureContent{c}
	got, err := adminMeasures(context.Background(), fakeLinks{evidence: ev}, []model.Measure{m})
	if err != nil || !strings.HasSuffix(got[0].GetContents()[0].GetExcerpt(), "…") {
		t.Fatalf("excerpt=%q err=%v", got[0].GetContents()[0].GetExcerpt(), err)
	}
}
