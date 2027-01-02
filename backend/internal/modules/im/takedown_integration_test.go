//go:build integration

package im_test

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

func TestContentTakedownHidesTheMessageUntilItIsRevokedAndRejectsASecondOne(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	msg := f.say(t, f.storeParty(t, f.s1), b1, "要下架的訊息")
	conversation := f.conversation(t, b1, f.s1)
	refs := []contentkind.ContentRef{{Kind: contentkind.ChatMessage, ID: msg.ID}}
	evidence := map[ids.MeasureID]map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef{}
	apply := func(measureID ids.MeasureID) error {
		return f.db.InTx(ctx, func(ctx context.Context) error {
			frozen, err := f.m.ApplyTakedown(ctx, contentaction.Takedown{
				MeasureID: measureID, StoreID: f.s1, AccountID: f.storeParty(t, f.s1).Store.AccountID, PrimaryCategory: policy.Spam, OccurredAt: f.clock(),
				Contents: refs, EvidenceSnapshots: make(map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef),
			})
			if err == nil {
				evidence[measureID] = frozen
			}
			return err
		})
	}
	hidden := func() bool {
		page, err := f.m.ListMessages(ctx, conversation, f.buyerParty(b1), 0, 10)
		if err != nil || len(page.Items) != 1 {
			t.Fatalf("%+v %v", page, err)
		}
		return page.Items[0].Hidden
	}

	first := ids.New[ids.MeasureID](uuid.NewV7)
	if err := apply(first); err != nil {
		t.Fatal(err)
	}
	if !hidden() {
		t.Fatal("下架中的訊息仍然可見")
	}
	err := apply(ids.New[ids.MeasureID](uuid.NewV7))
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Reason != apperr.ReasonContentTakedownActive {
		t.Fatalf("同一訊息的第二個下架要回 CONTENT_TAKEDOWN_ACTIVE：%v", err)
	}
	if n := f.scalar(t, "SELECT count(*) FROM im.content_takedowns"); n != 1 {
		t.Fatalf("被拒絕的下架不能留下任何一列：%d", n)
	}
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		return f.m.ReleaseTakedown(ctx, contentaction.Release{MeasureID: first, Contents: refs, EvidenceSnapshots: evidence[first]})
	}); err != nil {
		t.Fatal(err)
	}
	if hidden() {
		t.Fatal("撤銷下架後訊息沒有恢復")
	}
}
