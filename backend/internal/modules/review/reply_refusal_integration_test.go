//go:build integration

package review_test

import (
	"context"
	"strings"
	"testing"
	"unicode"
	"uuid"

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
		Takedown:  &seller.ContentTakedown{Contents: []seller.TakedownContent{{ContentRef: seller.ContentRef{Kind: "REVIEW_REPLY", ID: reviewID}}}},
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

	taken := f.submit(t, f.newBuyer(t), storeID, 700, 5, "好")
	f.takeDownReply(t, storeID, taken.ID)
	if err := reply(taken.ID); kindOf(err) != apperr.KindFailedPrecondition || review.ReasonOf(err) != review.ReasonReplyTakenDown {
		t.Fatalf("回覆被下架：kind=%v reason=%q err=%v", kindOf(err), review.ReasonOf(err), err)
	}

	both := f.submit(t, f.newBuyer(t), storeID, 701, 5, "好")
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
	gone := f.submit(t, leaving, storeID, 703, 5, "好")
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
	f.exec(t, `CREATE OR REPLACE FUNCTION seller.pub_content_takedowns() RETURNS SETOF seller.pub_content_takedown LANGUAGE plpgsql VOLATILE AS $$
		BEGIN
			UPDATE public.takedown_calls SET n = n + 1;
			IF (SELECT n FROM public.takedown_calls) = 1 THEN
				RETURN QUERY SELECT uuidv7(), 'REVIEW_REPLY'::text, '`+r.ID.String()+`'::uuid;
			END IF;
		END $$`)

	got, err := f.module.Reply(ctx, review.ReplyInput{Store: f.store(t, storeID), ReviewID: r.ID, Content: "謝謝"})
	if err != nil || got.Reply == nil || got.Reply.Content != "謝謝" {
		t.Fatalf("第一次更新被下架擋下、診斷時已撤銷：要重試一次並成功：reply=%+v err=%v", got.Reply, err)
	}
	if n := f.scalar(t, "SELECT n FROM public.takedown_calls"); n != 3 {
		t.Fatalf("下架事實應被讀 3 次（更新、診斷、重試），實際 %d", n)
	}
}
