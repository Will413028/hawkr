//go:build integration

package im_test

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestRestrictedBuyerCannotSendButTheStoreCanStillReply(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	f.say(t, f.buyerParty(b1), f.s1, "先前的訊息")
	restrictionID := ids.New[ids.MeasureID](uuid.New)
	if err := f.buyers.owner.RestrictBuyer(ctx, buyer.RestrictInput{MeasureID: restrictionID, BuyerID: b1, At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	before := f.scalar(t, "SELECT count(*) FROM im.messages")
	_, err := f.m.Send(ctx, im.SendInput{RequestID: uuid.NewV4(), Sender: f.buyerParty(b1), Counterpart: im.StoreRef(f.s1), Type: im.TypeText, Text: "受限後"})
	var e *apperr.Error
	if !errors.As(err, &e) || e.Kind() != apperr.KindPermissionDenied || e.Reason != apperr.ReasonBuyerRestricted {
		t.Fatalf("受限的買家寄訊息 = %v，預期 BUYER_RESTRICTED", err)
	}
	if n := f.scalar(t, "SELECT count(*) FROM im.messages"); n != before {
		t.Fatalf("被擋的訊息寫進去了：%d → %d", before, n)
	}
	f.say(t, f.storeParty(t, f.s1), b1, "店家照常回覆")
	if err := f.buyers.owner.LiftRestriction(ctx, b1, restrictionID, time.Now()); err != nil {
		t.Fatal(err)
	}
	f.say(t, f.buyerParty(b1), f.s1, "解除後")
}
