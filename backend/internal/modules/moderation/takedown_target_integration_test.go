//go:build integration

package moderation

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

func (f *fixture) refusesWithoutWriting(t *testing.T, c Case, action Action) {
	t.Helper()
	if _, err := f.decide(t, c, action, policy.Spam); kindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("%s 對另一方寫的內容：%v，預期 FailedPrecondition", action, err)
	}
	for _, query := range []string{
		"SELECT count(*) FROM moderation.measures",
		"SELECT count(*) FROM moderation.violations",
		"SELECT count(*) FROM social.content_takedowns",
		"SELECT count(*) FROM im.content_takedowns",
		"SELECT count(*) FROM review.content_takedowns",
		"SELECT count(*) FROM moderation.cases WHERE closed_at IS NOT NULL",
	} {
		if n := f.count(t, query); n != 0 {
			t.Fatalf("拒絕之後不能有寫入：%s = %d", query, n)
		}
	}
}

func TestABuyerContentTakedownIsRefusedOnStoreContent(t *testing.T) {
	t.Parallel()
	f := setup(t)
	reporter, _ := f.newBuyer(t)
	storeID, _ := f.exposableStore(t)
	_, ids := f.seedChat(t, reporter, storeID, 3, 0)
	c := f.submit(t, reporter, Target{Kind: TargetChatMessage, ContentID: ids[2]}, policy.Harassment).Case
	f.refusesWithoutWriting(t, c, ActionBuyerTakedown)
}

func TestAStoreTakedownIsRefusedOnBuyerContent(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	c := f.openCase(t, commentTarget(w.comment))
	f.refusesWithoutWriting(t, c, ActionTakedown)
}
