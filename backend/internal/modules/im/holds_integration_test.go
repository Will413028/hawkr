//go:build integration

package im_test

import (
	"context"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *fixture) holdSubject(t *testing.T, subject preservation.Subject) (release func()) {
	t.Helper()
	ctx := context.Background()
	registry := preservation.New(preservation.Deps{DB: f.db, Now: f.clock})
	holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, subject, holder, preservation.Indefinite())
	}); err != nil {
		t.Fatal(err)
	}
	owner := preservation.OwnerIdentity
	if subject.Kind == preservation.SubjectStore {
		owner = preservation.OwnerSeller
	}
	return func() {
		if err := f.db.InTx(ctx, func(ctx context.Context) error { return registry.Release(ctx, owner, holder) }); err != nil {
			t.Fatal(err)
		}
	}
}

func (f *fixture) sendImage(t *testing.T, buyerID ids.BuyerID, storeID uuid.UUID) (im.Message, uuid.UUID) {
	t.Helper()
	token, asset := f.stage(t, idfixture.Account(idfixture.Number(idfixture.Offset(buyerID.UUID(), 1000))))
	m, err := f.m.Send(context.Background(), im.SendInput{RequestID: uuid.NewV4(), Sender: f.buyerParty(buyerID.UUID()), CounterpartID: storeID, Type: im.TypeImage, StagedToken: token})
	if err != nil {
		t.Fatal(err)
	}
	return m, asset
}

func (f *fixture) assetOf(t *testing.T, messageID uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := f.db.Conn(context.Background()).QueryRow(context.Background(), "SELECT image_asset_id FROM im.messages WHERE id = $1", messageID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestHidingAClosedBuyerWithdrawsImagesAndKeepsTheMessages(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	m, public := f.sendImage(t, b1, f.s1)
	f.buyerDeleted(t, b1)
	for range 2 {
		if err := f.m.HideBuyerMessages(ctx, b1); err != nil {
			t.Fatal(err)
		}
	}
	kept := f.assetOf(t, m.ID)
	if kept == public || f.assetState(t, public) != "DELETING" || f.assetState(t, kept) == "DELETING" {
		t.Fatalf("公開圖要標記刪除、改指保留的副本：%s %s", f.assetState(t, public), f.assetState(t, kept))
	}
	page, err := f.m.ListMessages(ctx, m.ConversationID, f.storeParty(t, f.s1), 0, 10)
	if err != nil || len(page.Items) != 1 || !page.Items[0].Erased || page.Items[0].Image != nil {
		t.Fatalf("對方看到的要和清除後一樣：%+v %v", page.Items, err)
	}
	if n := f.scalar(t, "SELECT count(*) FROM im.messages WHERE erased_at IS NOT NULL"); n != 0 {
		t.Fatalf("隱藏不清內容：%d", n)
	}
	if err := f.m.ErasePartyMessages(ctx, im.PartyBuyer, b1.UUID()); err != nil {
		t.Fatal(err)
	}
	if got := f.assetState(t, kept); got != "DELETING" {
		t.Fatalf("清除時刪副本：%s", got)
	}
}

func TestErasureKeepsConversationsOfAHeldCounterpartUntilReleased(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	held, public := f.sendImage(t, b1, f.s1)
	f.say(t, f.buyerParty(b1.UUID()), f.s2, "沒有保留的店")
	store, err := f.stores.Store(ctx, f.s1)
	if err != nil {
		t.Fatal(err)
	}
	release := f.holdSubject(t, preservation.Account(store.AccountID))
	f.buyerDeleted(t, b1)
	const erased = "SELECT count(*) FROM im.messages m JOIN im.conversations c ON c.id = m.conversation_id WHERE c.store_id = $1 AND m.erased_at IS NOT NULL"
	for range 2 {
		if err := f.m.ErasePartyMessages(ctx, im.PartyBuyer, b1.UUID()); err != nil {
			t.Fatal(err)
		}
	}
	if f.scalar(t, erased, f.s1) != 0 || f.scalar(t, erased, f.s2) != 1 {
		t.Fatalf("只清沒有保留的對話：%d %d", f.scalar(t, erased, f.s1), f.scalar(t, erased, f.s2))
	}
	kept := f.assetOf(t, held.ID)
	if kept == public || f.assetState(t, public) != "DELETING" || f.assetState(t, kept) == "DELETING" {
		t.Fatalf("保留中的訊息圖要撤下公開檔、留副本：%s %s", f.assetState(t, public), f.assetState(t, kept))
	}
	release()
	if err := f.m.ErasePartyMessages(ctx, im.PartyBuyer, b1.UUID()); err != nil {
		t.Fatal(err)
	}
	if f.scalar(t, erased, f.s1) != 1 || f.assetState(t, kept) != "DELETING" {
		t.Fatalf("解除後補清：%d %s", f.scalar(t, erased, f.s1), f.assetState(t, kept))
	}
}

func TestErasureKeepsEverythingOfAHeldBuyerAndHeldStore(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.say(t, f.buyerParty(b1.UUID()), f.s1, "一")
	f.say(t, f.buyerParty(b1.UUID()), f.s2, "二")
	releaseBuyer := f.holdSubject(t, preservation.Account(idfixture.Account(idfixture.Number(idfixture.Offset(b1.UUID(), int64(1000))))))
	releaseStore := f.holdSubject(t, preservation.Store(f.s2))
	f.buyerDeleted(t, b1)
	const erased = "SELECT count(*) FROM im.messages WHERE erased_at IS NOT NULL"
	if err := f.m.ErasePartyMessages(ctx, im.PartyBuyer, b1.UUID()); err != nil {
		t.Fatal(err)
	}
	if n := f.scalar(t, erased); n != 0 {
		t.Fatalf("買家帳號被保留時不清：%d", n)
	}
	releaseBuyer()
	if err := f.m.ErasePartyMessages(ctx, im.PartyBuyer, b1.UUID()); err != nil {
		t.Fatal(err)
	}
	if n := f.scalar(t, erased); n != 1 {
		t.Fatalf("保留的店那一則留著：%d", n)
	}
	releaseStore()
	if err := f.m.ErasePartyMessages(ctx, im.PartyBuyer, b1.UUID()); err != nil {
		t.Fatal(err)
	}
	if n := f.scalar(t, erased); n != 2 {
		t.Fatalf("解除後清完：%d", n)
	}
}

func TestHideSweepFindsOnlyClosedBuyersWithPublicImages(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.sendImage(t, b1, f.s1)
	f.sendImage(t, b2, f.s1)
	f.buyerDeleted(t, b1)
	sweep := func(want int) {
		t.Helper()
		n, err := f.m.SweepHidden(ctx)
		if err != nil || n != want {
			t.Fatalf("隱藏補跑排了 %d 個 err=%v，預期 %d", n, err, want)
		}
	}
	sweep(1)
	sweep(1)
	if err := f.m.HideBuyerMessages(ctx, b1); err != nil {
		t.Fatal(err)
	}
	sweep(0)
}

func TestHideSweepStopsAfterAnImageThatIsNoLongerPublic(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, public := f.sendImage(t, b1, f.s1)
	f.buyerDeleted(t, b1)
	if err := f.db.InTx(ctx, func(ctx context.Context) error { return f.media.MarkDeleted(ctx, []uuid.UUID{public}) }); err != nil {
		t.Fatal(err)
	}
	if err := f.m.HideBuyerMessages(ctx, b1); err != nil {
		t.Fatal(err)
	}
	if n, err := f.m.SweepHidden(ctx); err != nil || n != 0 {
		t.Fatalf("公開檔已經不在的圖不能每輪重排：%d %v", n, err)
	}
}

func TestErasingEvidenceWaitsForAHoldBeingPlaced(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.say(t, f.buyerParty(b1.UUID()), f.s1, "要保全的訊息")
	messageID := mustMessageID(t, f, b1)
	caseID := uuid.NewV7()
	holder := preservation.Holder{Kind: preservation.HolderReportCase, ID: caseID}
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		_, err := f.m.FreezeEvidenceSnapshots(ctx, im.EvidenceFreezeInput{CaptureID: caseID, Holder: holder, CapturedAt: f.clock(), Refs: []im.EvidenceRef{{Kind: "CHAT_MESSAGE", ID: messageID}}})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	f.buyerDeleted(t, b1)
	if err := f.m.ErasePartyMessages(ctx, im.PartyBuyer, b1.UUID()); err != nil {
		t.Fatal(err)
	}
	registry := preservation.New(preservation.Deps{DB: f.db, Now: f.clock})
	if err := f.db.InTx(ctx, func(ctx context.Context) error { return registry.Release(ctx, preservation.OwnerIM, holder) }); err != nil {
		t.Fatal(err)
	}
	const snapshots = "SELECT count(*) FROM im.evidence_snapshots"
	if n := f.scalar(t, snapshots); n != 1 {
		t.Fatalf("前提：案件保全期間快照還在：%d", n)
	}
	waited := testdb.WaitsBehind(t, f.db, func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, preservation.Account(idfixture.Account(idfixture.Number(idfixture.Offset(b1.UUID(), int64(1000))))), preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}, preservation.Indefinite())
	}, func(ctx context.Context) error { return f.m.ErasePartyMessages(ctx, im.PartyBuyer, b1.UUID()) })
	if n := f.scalar(t, snapshots); !waited || n != 1 {
		t.Fatalf("清除要等正在登記的保留並留住證據：waited=%v snapshots=%d", waited, n)
	}
}
