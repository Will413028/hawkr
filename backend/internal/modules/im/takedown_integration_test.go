//go:build integration

package im_test

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func TestContentTakedownHidesTheMessageUntilItIsRevokedAndRejectsASecondOne(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	events.Subscribe(f.bus, f.m.OnMeasureCreated)
	events.Subscribe(f.bus, f.m.OnContentReleased)
	msg := f.say(t, f.storeParty(t, f.s1), b1, "要下架的訊息")
	conversation := f.conversation(t, b1, f.s1)
	refs := []contentkind.ContentRef{{Kind: contentkind.ChatMessage, ID: msg.ID}}
	publish := func(event any) error {
		return f.db.InTx(ctx, func(ctx context.Context) error {
			switch e := event.(type) {
			case seller.MeasureCreated:
				return events.Publish(ctx, f.bus, e)
			case seller.ContentReleased:
				return events.Publish(ctx, f.bus, e)
			}
			return errors.New("unknown event")
		})
	}
	created := func(measureID uuid.UUID) seller.MeasureCreated {
		return seller.MeasureCreated{
			MeasureID: measureID, StoreID: f.s1, Kind: seller.MeasureContentTakedown, OccurredAt: f.clock(),
			Contents: refs, EvidenceSnapshots: make(map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef),
		}
	}
	hidden := func() bool {
		page, err := f.m.ListMessages(ctx, conversation, f.buyerParty(b1), 0, 10)
		if err != nil || len(page.Items) != 1 {
			t.Fatalf("%+v %v", page, err)
		}
		return page.Items[0].Hidden
	}

	first := uuid.NewV7()
	if err := publish(created(first)); err != nil {
		t.Fatal(err)
	}
	if !hidden() {
		t.Fatal("下架中的訊息仍然可見")
	}
	err := publish(created(uuid.NewV7()))
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Reason != apperr.ReasonContentTakedownActive {
		t.Fatalf("同一訊息的第二個下架要回 CONTENT_TAKEDOWN_ACTIVE：%v", err)
	}
	if n := f.scalar(t, "SELECT count(*) FROM im.content_takedowns"); n != 1 {
		t.Fatalf("被拒絕的下架不能留下任何一列：%d", n)
	}
	if err := publish(seller.ContentReleased{Measures: []seller.MeasureRevoked{{MeasureID: first, StoreID: f.s1, Contents: refs, OccurredAt: f.clock()}}, OccurredAt: f.clock()}); err != nil {
		t.Fatal(err)
	}
	if hidden() {
		t.Fatal("撤銷下架後訊息沒有恢復")
	}
}
