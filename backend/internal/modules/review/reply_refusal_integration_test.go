//go:build integration

package review_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unicode"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

func (f *fixture) replyTakedown(t *testing.T, storeID ids.StoreID, reviewID uuid.UUID) contentaction.Takedown {
	t.Helper()
	return contentaction.Takedown{
		MeasureID: ids.New[ids.MeasureID](uuid.NewV7), StoreID: storeID, AccountID: f.store(t, storeID).AccountID, PrimaryCategory: policy.Spam, OccurredAt: f.clock(),
		Contents: []contentkind.ContentRef{{Kind: contentkind.ReviewReply, ID: reviewID}}, EvidenceSnapshots: make(map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef),
	}
}

func (f *fixture) applyTakedown(takedown contentaction.Takedown) (map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef, error) {
	var frozen map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef
	err := f.db.InTx(context.Background(), func(ctx context.Context) error {
		var err error
		frozen, err = f.module.ApplyTakedown(ctx, takedown)
		return err
	})
	return frozen, err
}

func (f *fixture) takeDownReply(t *testing.T, storeID ids.StoreID, reviewID uuid.UUID) contentaction.Release {
	t.Helper()
	takedown := f.replyTakedown(t, storeID, reviewID)
	frozen, err := f.applyTakedown(takedown)
	if err != nil {
		t.Fatal(err)
	}
	return contentaction.Release{MeasureID: takedown.MeasureID, Contents: takedown.Contents, EvidenceSnapshots: frozen}
}

func TestReplyRefusalIsDiagnosedAuthorInactiveThenHiddenThenReplyTakenDown(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	storeID := f.exposableStore(t)
	st := f.store(t, storeID)
	reply := func(id uuid.UUID) error {
		_, err := f.module.Reply(ctx, review.ReplyInput{Store: st, ReviewID: id, Content: "x"})
		if review.ReasonOf(err) != "" && strings.ContainsFunc(err.Error(), func(r rune) bool { return r > unicode.MaxASCII }) {
			t.Errorf("帶 ErrorReason 的錯誤訊息要是英文開發者訊息：%q", err.Error())
		}
		return err
	}

	submitReplied := func(b buyer.Profile, productID int) review.Review {
		t.Helper()
		r := f.submit(t, b, storeID, productID, 5, "好")
		if err := reply(r.ID); err != nil {
			t.Fatal(err)
		}
		return r
	}

	taken := submitReplied(f.newBuyer(t), 700)
	f.takeDownReply(t, storeID, taken.ID)
	if err := reply(taken.ID); kindOf(err) != apperr.KindFailedPrecondition || review.ReasonOf(err) != review.ReasonReplyTakenDown {
		t.Fatalf("回覆被下架：kind=%v reason=%q err=%v", kindOf(err), review.ReasonOf(err), err)
	}

	both := submitReplied(f.newBuyer(t), 701)
	f.takeDownReply(t, storeID, both.ID)
	hide(t, f, both.ID)
	if err := reply(both.ID); kindOf(err) != apperr.KindFailedPrecondition || review.ReasonOf(err) != review.ReasonHidden {
		t.Fatalf("隱藏與回覆下架同時成立要先回隱藏：kind=%v reason=%q err=%v", kindOf(err), review.ReasonOf(err), err)
	}

	hiddenOnly := f.submit(t, f.newBuyer(t), storeID, 702, 5, "好")
	hide(t, f, hiddenOnly.ID)
	if err := reply(hiddenOnly.ID); kindOf(err) != apperr.KindFailedPrecondition || review.ReasonOf(err) != review.ReasonHidden {
		t.Fatalf("評價被隱藏：kind=%v reason=%q err=%v", kindOf(err), review.ReasonOf(err), err)
	}

	leaving := f.newBuyer(t)
	gone := submitReplied(leaving, 703)
	hide(t, f, gone.ID)
	f.takeDownReply(t, storeID, gone.ID)
	if err := f.buyers.BeginDeletion(ctx, leaving.BuyerID); err != nil {
		t.Fatal(err)
	}
	if err := reply(gone.ID); kindOf(err) != apperr.KindNotFound || review.ReasonOf(err) != "" {
		t.Fatalf("作者已停用先於隱藏與下架，要是不帶 reason 的 not_found：kind=%v reason=%q err=%v", kindOf(err), review.ReasonOf(err), err)
	}
}

func TestReplyRetriesOnceWhenTheTakedownIsRevokedBetweenTheRefusalAndTheDiagnosis(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	storeID := f.exposableStore(t)
	r := f.submit(t, f.newBuyer(t), storeID, 700, 5, "好")
	f.exec(t, "CREATE TABLE public.takedown_reads (at timestamptz PRIMARY KEY)")
	f.exec(t, `CREATE FUNCTION public.takedown_facts() RETURNS TABLE (measure_id uuid, review_id uuid, content_kind text) LANGUAGE plpgsql VOLATILE AS $$
		BEGIN
			INSERT INTO public.takedown_reads VALUES (statement_timestamp()) ON CONFLICT DO NOTHING;
			IF statement_timestamp() = (SELECT min(at) FROM public.takedown_reads) THEN
				RETURN QUERY SELECT uuidv7(), '`+r.ID.String()+`'::uuid, 'REVIEW_REPLY'::text;
			END IF;
		END $$`)
	f.exec(t, "DROP TABLE review.content_takedowns")
	f.exec(t, "CREATE VIEW review.content_takedowns AS SELECT * FROM public.takedown_facts()")

	got, err := f.module.Reply(ctx, review.ReplyInput{Store: f.store(t, storeID), ReviewID: r.ID, Content: "謝謝"})
	if err != nil || got.Reply == nil || got.Reply.Content != "謝謝" {
		t.Fatalf("第一次更新被下架擋下、診斷時已撤銷：要重試一次並成功：reply=%+v err=%v", got.Reply, err)
	}
	if n := f.scalar(t, "SELECT count(*) FROM public.takedown_reads"); n != 3 {
		t.Fatalf("下架事實應被讀 3 次（更新、診斷、重試），實際 %d", n)
	}
}

func TestReplyTakedownHidesTheReplyUntilItIsRevokedAndRejectsASecondOne(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	storeID := f.exposableStore(t)
	r := f.submit(t, f.newBuyer(t), storeID, 700, 5, "好")
	if _, err := f.module.Reply(ctx, review.ReplyInput{Store: f.store(t, storeID), ReviewID: r.ID, Content: "謝謝"}); err != nil {
		t.Fatal(err)
	}
	replied := func() bool {
		got, err := f.module.GetReview(ctx, r.ID, ids.BuyerID{})
		if err != nil {
			t.Fatal(err)
		}
		return got.Reply != nil
	}
	release := f.takeDownReply(t, storeID, r.ID)
	if replied() {
		t.Fatal("下架中的回覆仍然可見")
	}
	_, err := f.applyTakedown(f.replyTakedown(t, storeID, r.ID))
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Reason != apperr.ReasonContentTakedownActive {
		t.Fatalf("同一回覆的第二個下架要回 CONTENT_TAKEDOWN_ACTIVE：%v", err)
	}
	if n := f.scalar(t, "SELECT count(*) FROM review.content_takedowns"); n != 1 {
		t.Fatalf("被拒絕的下架不能留下任何一列：%d", n)
	}
	if err := f.db.InTx(ctx, func(ctx context.Context) error { return f.module.ReleaseTakedown(ctx, release) }); err != nil {
		t.Fatal(err)
	}
	if !replied() {
		t.Fatal("撤銷下架後回覆沒有恢復")
	}
}
