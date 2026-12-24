//go:build integration

package moderation

import (
	"context"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

func TestDecideReadsTheEvidenceAgainWhenTheTransactionIsRerun(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	author, other := f.buyerProfile(t), f.buyerProfile(t)
	r := f.reviewBy(t, author, storeID, 2, "不好吃")
	c := f.openCase(t, Target{Kind: TargetReview, ContentID: r.ID})
	testdb.BetweenAttempts(t, f.db, "moderation.cases", "40001", func() {
		f.exec(t, "UPDATE review.evidence_snapshots SET author_id = $1 WHERE content_id = $2", other.BuyerID, r.ID)
	})

	mustV[CaseDetail](t)(f.decide(t, c, ActionWarn, policy.Harassment))

	page := mustV[social.SanctionPage](t)(f.social.MySanctions(ctx, other.BuyerID, nil, 10))
	if len(page.Sanctions) != 1 {
		t.Fatalf("重跑要重讀證據，警告給證據記的作者：%+v", page)
	}
}
