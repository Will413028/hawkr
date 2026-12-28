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
	if n := f.count(t, "SELECT count(*) FROM preservation.holds WHERE owner_module = 'social' AND holder_kind = 'MEASURE'"); n != 0 {
		t.Fatalf("買家內容下架沿用案件的 hold，不另加措施 hold：%d", n)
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

func TestLiftingABuyerTakedownEndsItOnceWhetherOrNotTheContentExists(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct{ appeal, deleted bool }{
		"撤銷":        {},
		"撤銷已刪除的內容":  {deleted: true},
		"申覆成立":      {appeal: true},
		"申覆成立時內容已刪": {appeal: true, deleted: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			seen := f.watchEnforcements()
			w, _, measureID := f.hiddenComment(t)
			if tt.deleted {
				f.deleteComment(t, w.author, w.comment.ID)
			}
			if tt.appeal {
				f.enforcementAppeal(t, w.author, w.authorAccount, measureID)
				f.ruleOnAppeal(t, measureID, RequestAccepted)
				if len(seen.decided) != 1 || seen.decided[0].Outcome != RequestAccepted {
					t.Fatalf("內容在不在都要發申覆裁定事件：%+v", seen.decided)
				}
			} else {
				must(t, f.liftBuyerTakedown(measureID))
			}
			if len(seen.ended) != 1 || (seen.ended[0].Reason == RevokeAppealAccepted) != tt.appeal {
				t.Fatalf("內容在不在都要發一次解除事件（已刪除=%v）：%+v", tt.deleted, seen.ended)
			}
		})
	}
}
