//go:build integration

package moderation

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/social"
)

func TestABuyerContentTakedownRegistersNoContentMatch(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w, _, _ := f.hiddenComment(t)
	if n := f.count(t, "SELECT count(*) FROM contentmatch.bank_entries") + f.count(t, "SELECT count(*) FROM social.pending_match_reviews"); n != 0 {
		t.Fatalf("買家內容下架不登記內容比對：%d", n)
	}
	repost := f.comment(t, w.post.ID, w.author, w.comment.Body)
	if !f.readable(t, social.TargetComment, repost.ID) {
		t.Fatal("同樣文字的新留言不被衍生下架")
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.measures WHERE kind = 'CONTENT_TAKEDOWN'"); n != 1 {
		t.Fatalf("只有案件決定的那一筆下架：%d", n)
	}
}

func TestADeletedTakenDownCommentCanStillBeAppealedAndRestored(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w, _, measureID := f.hiddenComment(t)
	f.deleteComment(t, w.author, w.comment.ID)
	f.enforcementAppeal(t, w.author, w.authorAccount, measureID)
	f.ruleOnAppeal(t, measureID, RequestAccepted)
	if e := f.enforcement(t, w.author, measureID); e.State != EnforcementRevoked || e.Appeal.State != RequestAccepted {
		t.Fatalf("內容刪除後仍可申覆並撤銷：%+v", e)
	}
	if n := f.count(t, socialTakedownRows, w.comment.ID); n != 0 {
		t.Fatalf("撤銷後不留下架列：%d", n)
	}
}
