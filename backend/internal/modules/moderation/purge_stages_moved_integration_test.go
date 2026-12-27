//go:build integration

package moderation

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func TestStoreRetirementVoidsMatchReviewPublishesEventAndReleasesHold(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, target := f.open(t)
	root := f.contentMatchRoot(t, target.StoreID, contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
	candidate := f.registerMatchCandidate(t, root, root, contentkind.Post)
	content := contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}
	snapshotID := uuid.NewV7()
	registry := preservation.New(f.db, func() time.Time { return f.now })
	f.content.onOpen = append(f.content.onOpen, func(eventCtx context.Context, event contentaction.ReviewOpening) error {
		event.EvidenceSnapshots[content] = contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerSocial, SnapshotID: snapshotID}
		return registry.Place(eventCtx, preservation.OwnerSocial, snapshotID,
			preservation.Holder{Kind: preservation.HolderMatchReview, ID: event.ReviewID},
			func(context.Context, uuid.UUID) (bool, error) { return true, nil })
	})
	assessed, err := f.assessMatch(t, AssessRepostInput{
		StoreID: target.StoreID, Content: content, Candidate: candidate, PDQDistance: 30, TitleJaccard: 0.5,
	})
	must(t, err)
	if assessed.Review == nil || assessed.Review.EvidenceRef == nil || assessed.Review.EvidenceRef.SnapshotID != snapshotID {
		t.Fatalf("opened review evidence = %+v, want snapshot %s", assessed.Review, snapshotID)
	}
	var held []uuid.UUID
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		var err error
		held, err = registry.HeldSet(ctx, preservation.OwnerSocial, []uuid.UUID{snapshotID}, f.now)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(held) != 1 || held[0] != snapshotID {
		t.Fatalf("opened review preservation holds = %v, want [%s]", held, snapshotID)
	}
	closed := recordClosedReviews(t, f)
	if _, err := sellerfixture.Close(ctx, f.db, f.seller, accountID); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(seller.StoreRetireAfter + time.Second)
	if _, err := f.seller.PurgePII(ctx); err != nil {
		t.Fatal(err)
	}
	if !f.retired(t, target.StoreID) {
		t.Fatal("store was not retired")
	}
	if got := closed.all(); len(got) != 0 {
		t.Fatalf("退場的待審由內容擁有者自己清，moderation 不回頭呼叫：%+v", got)
	}
	if n := f.countRows(t, "SELECT count(*) FROM moderation.match_reviews WHERE id = $1 AND status = 'VOIDED'", assessed.Review.ID); n != 1 {
		t.Fatalf("退場要作廢待審：%d", n)
	}
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		var err error
		held, err = registry.HeldSet(ctx, preservation.OwnerSocial, []uuid.UUID{snapshotID}, f.now)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(held) != 0 {
		t.Fatalf("retirement retained MatchReview preservation hold: %v", held)
	}
}

func TestHoldsBlockEachStageAndReleaseWhenTheyEnd(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	heldAccount, held := f.closedStore(t)
	appealAccount, appealed := f.closedStore(t)
	closedAt := f.now
	f.now = closedAt.Add(time.Hour)
	order := f.holdOrder(t, heldAccount)

	f.now = closedAt.Add(seller.StoreRetireAfter + time.Second)
	_, err := f.seller.PurgePII(ctx)
	must(t, err)
	if f.retired(t, held.StoreID) || !f.retired(t, appealed.StoreID) {
		t.Fatalf("來函的保存擋第一段：held=%v appealed=%v", f.retired(t, held.StoreID), f.retired(t, appealed.StoreID))
	}
	m := f.terminate(t, appealed.StoreID, seller.GroundOtherSerious)
	f.appeal(t, appealAccount, f.measureOf(t, m.ID), "異議")

	f.now = closedAt.Add(retention.Period(retention.StoreClosure) + time.Second)
	if n, err := f.seller.PurgePII(ctx); err != nil || n != 0 || f.purged(t, appealed.StoreID) || f.purged(t, held.StoreID) {
		t.Fatalf("申覆的 legal hold 擋第二段、來函的保存擋兩段：n=%d err=%v", n, err)
	}
	f.decideAppeal(t, m.ID, RequestRejected, "維持")
	if n, err := f.seller.PurgePII(ctx); err != nil || n != 1 || !f.purged(t, appealed.StoreID) {
		t.Fatalf("裁定之後下一輪清理：n=%d err=%v", n, err)
	}
	cur := f.orderOf(t, order.ID)
	_, err = f.module.RevokeAuthorityOrder(ctx, RevokeAuthorityOrderInput{ID: order.ID, AdminID: authorityRegistrar, Action: "/test/RevokeAuthorityOrder", ExpectedVersion: cur.Version, Reason: "帳號登記錯了"})
	must(t, err)
	if n, err := f.seller.PurgePII(ctx); err != nil || n != 1 || !f.retired(t, held.StoreID) || !f.purged(t, held.StoreID) {
		t.Fatalf("撤銷登記之後保存解除：n=%d err=%v", n, err)
	}
}
