//go:build integration

package moderation

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

func (f *fixture) takedownTargetInput(storeID int64, kind contentkind.Kind, id uuid.UUID) seller.CreateMeasureInput {
	return seller.CreateMeasureInput{
		AdminID: 3, StoreID: storeID, Kind: seller.MeasureContentTakedown, StatementToSeller: "下架", Note: "測試",
		Violation: &seller.ViolationBasis{Finding: &seller.NewFinding{Category: policy.Spam, Severity: seller.Severity(seller.SeverityValues()[0])}},
		Takedown:  &seller.ContentTakedown{Contents: []seller.TakedownContent{{ContentRef: seller.ContentRef{Kind: kind, ID: id}}}},
	}
}

func TestImTakedownSnapshotWrittenByOwnerInMeasureTransaction(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	b, _ := f.newBuyer(t)
	_, ids := f.seedChat(t, b, storeID, 2, 0)

	errRollback := context.Canceled
	err := f.db.InTx(ctx, func(ctx context.Context) error {
		if _, err := f.seller.CreateMeasureInTx(ctx, f.takedownTargetInput(storeID, contentkind.ChatMessage, ids[2])); err != nil {
			return err
		}
		return errRollback
	})
	if !errors.Is(err, errRollback) {
		t.Fatal(err)
	}
	if n := f.count(t, "SELECT count(*) FROM im.evidence_snapshots"); n != 0 {
		t.Fatalf("措施回滾時快照跟著回滾：%d", n)
	}

	var body string
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT content FROM im.messages WHERE id = $1", ids[2]).Scan(&body))
	created := mustV[seller.CreateMeasureResult](t)(f.seller.CreateMeasure(ctx, f.takedownTargetInput(storeID, contentkind.ChatMessage, ids[2])))
	f.exec(t, "UPDATE im.messages SET content = '改過' WHERE id = $1", ids[2])
	rows := mustV[[]im.EvidenceSnapshot](t)(f.im.EvidenceSnapshots(ctx, im.EvidenceSourceMeasure, []uuid.UUID{created.Measure.ID}))
	if len(rows) != 1 || rows[0].ContentID != ids[2] || rows[0].Content.Body != body || rows[0].RetainUntil != nil || rows[0].StoreID != storeID {
		t.Fatalf("措施提交後訊息的快照是當下的版本、保全中：%+v（原文 %q）", rows, body)
	}
}

func TestReviewTakedownSnapshotWrittenByOwnerInMeasureTransaction(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	author := f.buyerProfile(t)
	r := f.reviewBy(t, author, storeID, 3, "普通")
	st := mustV[seller.Store](t)(f.sellerRd.Store(ctx, storeID))
	mustV[review.Review](t)(f.review.Reply(ctx, review.ReplyInput{Store: st, ReviewID: r.ID, Content: "不實的回覆"}))

	errRollback := context.Canceled
	err := f.db.InTx(ctx, func(ctx context.Context) error {
		if _, err := f.seller.CreateMeasureInTx(ctx, f.takedownTargetInput(storeID, contentkind.ReviewReply, r.ID)); err != nil {
			return err
		}
		return errRollback
	})
	if !errors.Is(err, errRollback) {
		t.Fatal(err)
	}
	if n := f.count(t, "SELECT count(*) FROM review.evidence_snapshots"); n != 0 {
		t.Fatalf("措施回滾時快照跟著回滾：%d", n)
	}

	created := mustV[seller.CreateMeasureResult](t)(f.seller.CreateMeasure(ctx, f.takedownTargetInput(storeID, contentkind.ReviewReply, r.ID)))
	f.exec(t, "UPDATE review.reviews SET reply_content = '改過' WHERE id = $1", r.ID)
	rows := mustV[[]review.EvidenceSnapshot](t)(f.review.EvidenceSnapshots(ctx, review.EvidenceSourceMeasure, []uuid.UUID{created.Measure.ID}))
	if len(rows) != 1 || rows[0].ContentID != r.ID || rows[0].Content.Body != "不實的回覆" || rows[0].RetainUntil != nil || rows[0].StoreID != storeID {
		t.Fatalf("措施提交後回覆的快照是當下的版本、保全中：%+v", rows)
	}
}
