//go:build integration

package review_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unicode"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/events"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (f *fixture) takeDownReply(t *testing.T, storeID int64, reviewID uuid.UUID) uuid.UUID {
	t.Helper()
	sellerModule, err := sellerfixture.NewModuleWithEvents(f.db, f.bus, f.clock)
	if err != nil {
		t.Fatal(err)
	}
	res, err := sellerModule.CreateMeasure(context.Background(), seller.CreateMeasureInput{
		AdminID: 9, StoreID: storeID, Kind: seller.MeasureContentTakedown, StatementToSeller: "下架", Note: "測試處置",
		Violation: &seller.ViolationBasis{Finding: &seller.NewFinding{Category: policy.Spam, Severity: seller.SeverityLow}},
		Takedown:  &seller.ContentTakedown{Contents: []seller.TakedownContent{{ContentRef: contentkind.ContentRef{Kind: "REVIEW_REPLY", ID: reviewID}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return res.Measure.ID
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
	f.exec(t, "CREATE TABLE public.takedown_calls (n integer NOT NULL)")
	f.exec(t, "INSERT INTO public.takedown_calls VALUES (0)")
	f.exec(t, `CREATE FUNCTION public.takedown_facts() RETURNS TABLE (measure_id uuid, review_id uuid) LANGUAGE plpgsql VOLATILE AS $$
		BEGIN
			UPDATE public.takedown_calls SET n = n + 1;
			IF (SELECT n FROM public.takedown_calls) = 1 THEN
				RETURN QUERY SELECT uuidv7(), '`+r.ID.String()+`'::uuid;
			END IF;
		END $$`)
	f.exec(t, "DROP TABLE review.content_takedowns")
	f.exec(t, "CREATE VIEW review.content_takedowns AS SELECT * FROM public.takedown_facts()")

	got, err := f.module.Reply(ctx, review.ReplyInput{Store: f.store(t, storeID), ReviewID: r.ID, Content: "謝謝"})
	if err != nil || got.Reply == nil || got.Reply.Content != "謝謝" {
		t.Fatalf("第一次更新被下架擋下、診斷時已撤銷：要重試一次並成功：reply=%+v err=%v", got.Reply, err)
	}
	if n := f.scalar(t, "SELECT n FROM public.takedown_calls"); n != 3 {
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
		got, err := f.module.GetReview(ctx, r.ID, 0)
		if err != nil {
			t.Fatal(err)
		}
		return got.Reply != nil
	}
	sellerModule, err := sellerfixture.NewModuleWithEvents(f.db, f.bus, f.clock)
	if err != nil {
		t.Fatal(err)
	}
	measureID := f.takeDownReply(t, storeID, r.ID)
	if replied() {
		t.Fatal("下架中的回覆仍然可見")
	}
	err = f.db.InTx(ctx, func(ctx context.Context) error {
		return events.Publish(ctx, f.bus, seller.MeasureCreated{
			MeasureID: uuid.NewV7(), StoreID: storeID, Kind: seller.MeasureContentTakedown, OccurredAt: f.clock(),
			Contents: []contentkind.ContentRef{{Kind: "REVIEW_REPLY", ID: r.ID}}, EvidenceSnapshots: make(map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef),
		})
	})
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Reason != apperr.ReasonContentTakedownActive {
		t.Fatalf("同一回覆的第二個下架要回 CONTENT_TAKEDOWN_ACTIVE：%v", err)
	}
	if n := f.scalar(t, "SELECT count(*) FROM review.content_takedowns"); n != 1 {
		t.Fatalf("被拒絕的下架不能留下任何一列：%d", n)
	}
	current, err := sellerModule.CurrentMeasure(ctx, measureID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sellerModule.RevokeMeasure(ctx, seller.RevokeMeasureInput{MeasureID: measureID, ExpectedVersion: current.Version, AdminID: 9, Reason: seller.RevokeAdminCorrection}); err != nil {
		t.Fatal(err)
	}
	if !replied() {
		t.Fatal("撤銷下架後回覆沒有恢復")
	}
}
