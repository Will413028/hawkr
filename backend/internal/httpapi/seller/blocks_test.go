package seller

import (
	"context"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"

	"github.com/Will413028/hawkr/backend/internal/httpapi/blocks"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type blockModuleFake struct {
	fakeModule
	blocked   [][2]uuid.UUID
	unblocked [][2]uuid.UUID
	changed   bool
	page      model.BlockedBuyerPage
	later     []model.BlockedBuyerPage
	input     model.BlockedBuyerListInput
}

func (f *blockModuleFake) BlockBuyer(_ context.Context, store ids.StoreID, b ids.BuyerID) (bool, error) {
	f.blocked = append(f.blocked, [2]uuid.UUID{store.UUID(), b.UUID()})
	return f.changed, nil
}
func (f *blockModuleFake) UnblockBuyer(_ context.Context, store ids.StoreID, b ids.BuyerID) (bool, error) {
	f.unblocked = append(f.unblocked, [2]uuid.UUID{store.UUID(), b.UUID()})
	return f.changed, nil
}
func (f *blockModuleFake) ListBlockedBuyers(_ context.Context, in model.BlockedBuyerListInput) (model.BlockedBuyerPage, error) {
	f.input = in
	page := f.page
	if len(f.later) > 0 {
		f.page, f.later = f.later[0], f.later[1:]
	}
	return page, nil
}

type authorFake struct {
	author social.ContentAuthor
	got    social.Caller
}

func (f *authorFake) ContentAuthorFor(_ context.Context, c social.Caller, _ social.Target) (social.ContentAuthor, error) {
	f.got = c
	return f.author, nil
}

type reviewFake struct {
	r         review.Review
	err       error
	gotViewer ids.BuyerID
}

func (f *reviewFake) GetReview(_ context.Context, _ uuid.UUID, viewer ids.BuyerID) (review.Review, error) {
	f.gotViewer = viewer
	return f.r, f.err
}

type messagesFake struct {
	parties im.ConversationParties
	err     error
	gotID   uuid.UUID
}

func (f *messagesFake) MessageParties(_ context.Context, id uuid.UUID) (im.ConversationParties, error) {
	f.gotID = id
	return f.parties, f.err
}

type accountsOf map[uuid.UUID]ids.AccountID

func (a accountsOf) AccountIDByBuyerID(_ context.Context, id ids.BuyerID) (ids.AccountID, error) {
	if v, ok := a[id.UUID()]; ok {
		return v, nil
	}
	return ids.AccountID{}, apperr.DeveloperOnly(apperr.KindNotFound, "no buyer")
}

type storesOf map[ids.StoreID]ids.AccountID

func (s storesOf) Store(_ context.Context, id ids.StoreID) (model.Store, error) {
	if v, ok := s[id]; ok {
		return model.Store{StoreID: id, AccountID: v}, nil
	}
	return model.Store{}, apperr.DeveloperOnly(apperr.KindNotFound, "no store")
}

type blockEnv struct {
	h       *App
	m       *blockModuleFake
	authors *authorFake
	f       *fakeFollowers
	reviews *reviewFake
	msgs    *messagesFake
	ctx     context.Context
}

func newBlockEnv(t *testing.T) *blockEnv {
	t.Helper()
	name := "阿美"
	m := &blockModuleFake{fakeModule: fakeModule{}, changed: true}
	authors := &authorFake{}
	reviews := &reviewFake{err: apperr.DeveloperOnly(apperr.KindNotFound, "no review")}
	f := &fakeFollowers{displays: []buyer.Display{{BuyerID: idfixture.Buyer(70), DisplayName: &name}, {BuyerID: idfixture.Buyer(80), DisplayName: &name}, {BuyerID: idfixture.Buyer(81), DisplayName: &name, Deleted: true}}}
	images, err := rpc.NewImages("http://localhost:8787")
	if err != nil {
		t.Fatal(err)
	}
	msgs := &messagesFake{err: apperr.DeveloperOnly(apperr.KindNotFound, "no message")}
	src := blocks.Sources{Authors: authors, Reviews: reviews, Messages: msgs, Identities: blocks.Identities{Buyers: accountsOf{idfixture.Buyer(70).UUID(): idfixture.Account(7), idfixture.Buyer(80).UUID(): idfixture.Account(8), idfixture.Buyer(81).UUID(): idfixture.Account(9)}, Stores: storesOf{idfixture.Store(11): idfixture.Account(7)}}}
	h, err := NewApp(m, rpc.Caller{}, m, m, noProfileProducts{}, &paymentModule{}, &closingOrders{}, f, images, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}), fakeLinks{}, mustWebOrigin(t), src, &delegationRunner{}, newMemIdem(), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return &blockEnv{h: h, m: m, authors: authors, f: f, reviews: reviews, msgs: msgs, ctx: ctxWithStore(currentStore())}
}

func commentRef() *pb.BlockBuyerRequest {
	return &pb.BlockBuyerRequest{Source: &pb.BlockBuyerRequest_CommentId{CommentId: uuid.UUID{9}.String()}}
}

func buyerAuthor(id uuid.UUID, storeID ids.StoreID) social.ContentAuthor {
	return social.ContentAuthor{Found: true, Author: social.Actor{Kind: social.ActorBuyer, ID: id}, StoreID: storeID}
}

func TestBlockBuyerBlocksTheAuthorOfAReferenceInTheCallersStore(t *testing.T) {
	for _, changed := range []bool{true, false} {
		e := newBlockEnv(t)
		e.m.changed = changed
		e.authors.author = buyerAuthor(idfixture.Buyer(80).UUID(), idfixture.Store(11))
		resp, err := e.h.BlockBuyer(e.ctx, connect.NewRequest(commentRef()))
		if err != nil || resp.Msg.GetChanged() != changed {
			t.Fatalf("changed=%v resp=%v err=%v", changed, resp, err)
		}
		if len(e.m.blocked) != 1 || e.m.blocked[0] != [2]uuid.UUID{idfixture.Store(11).UUID(), idfixture.Buyer(80).UUID()} {
			t.Fatalf("要以店 11 封鎖買家 80：%+v", e.m.blocked)
		}
		if e.authors.got.Store == nil || e.authors.got.Store.StoreID != idfixture.Store(11) || !e.authors.got.BuyerID.IsZero() {
			t.Fatalf("解析要以店主身分讀：%+v", e.authors.got)
		}
	}
}

func TestBlockBuyerRejectsTheOwnersOwnBuyerIdentity(t *testing.T) {
	e := newBlockEnv(t)
	e.authors.author = buyerAuthor(idfixture.Buyer(70).UUID(), idfixture.Store(11))
	_, err := e.h.BlockBuyer(e.ctx, connect.NewRequest(commentRef()))
	if apperr.KindOf(err) != apperr.KindInvalidInput || len(e.m.blocked) != 0 {
		t.Fatalf("店家封鎖店主本人的買家身分要 invalid_argument、不寫入：%v %+v", err, e.m.blocked)
	}
}

func TestBlockBuyerRejectsAStoreAuthorAndUnreadableOrForeignReferences(t *testing.T) {
	e := newBlockEnv(t)
	e.authors.author = social.ContentAuthor{Found: true, Author: social.Actor{Kind: social.ActorStore, ID: idfixture.Store(11).UUID()}, StoreID: idfixture.Store(11)}
	if _, err := e.h.BlockBuyer(e.ctx, connect.NewRequest(commentRef())); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("作者不是買家：%v", err)
	}
	e.authors.author = social.ContentAuthor{}
	if _, err := e.h.BlockBuyer(e.ctx, connect.NewRequest(commentRef())); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("讀不到：%v", err)
	}
	e.authors.author = buyerAuthor(idfixture.Buyer(80).UUID(), idfixture.Store(12))
	if _, err := e.h.BlockBuyer(e.ctx, connect.NewRequest(commentRef())); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("別家店的內容與讀不到同一個答案：%v", err)
	}
	if len(e.m.blocked) != 0 {
		t.Fatalf("被拒絕的請求不能寫入：%+v", e.m.blocked)
	}
}

func TestBlockBuyerChecksThatTheTargetBuyerExists(t *testing.T) {
	e := newBlockEnv(t)
	e.authors.author = buyerAuthor(idfixture.Buyer(81).UUID(), idfixture.Store(11))
	if _, err := e.h.BlockBuyer(e.ctx, connect.NewRequest(commentRef())); apperr.KindOf(err) != apperr.KindNotFound || len(e.m.blocked) != 0 {
		t.Fatalf("已關閉的買家不能封鎖：%v %+v", err, e.m.blocked)
	}
}

func TestUnblockBuyerIsIdempotent(t *testing.T) {
	e := newBlockEnv(t)
	e.m.changed = false
	resp, err := e.h.UnblockBuyer(e.ctx, connect.NewRequest(&pb.UnblockBuyerRequest{BuyerId: idfixture.Buyer(80).String()}))
	if err != nil || resp.Msg.GetChanged() || e.m.unblocked[0] != [2]uuid.UUID{idfixture.Store(11).UUID(), idfixture.Buyer(80).UUID()} {
		t.Fatalf("%v %v %+v", resp, err, e.m.unblocked)
	}
}

func TestListBlockedBuyersLeavesClosedBuyersOut(t *testing.T) {
	e := newBlockEnv(t)
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	e.m.page = model.BlockedBuyerPage{
		Items: []model.BlockedBuyer{{BuyerID: idfixture.Buyer(80), BlockedAt: at}, {BuyerID: idfixture.Buyer(81), BlockedAt: at.Add(-time.Hour)}, {BuyerID: idfixture.Buyer(82), BlockedAt: at.Add(-2 * time.Hour)}},
		Next:  &model.BlockedBuyerCursor{Time: at.Add(-2 * time.Hour), BuyerID: idfixture.Buyer(82)},
	}
	resp, err := e.h.ListBlockedBuyers(e.ctx, connect.NewRequest(&pb.ListBlockedBuyersRequest{PageSize: 3}))
	if err != nil {
		t.Fatal(err)
	}
	got := resp.Msg.GetBlockedBuyers()
	if len(got) != 1 || e.m.input.StoreID != idfixture.Store(11) || e.m.input.PageSize != 3 {
		t.Fatalf("rows=%d in=%+v", len(got), e.m.input)
	}
	if b := got[0].GetBuyer(); b.GetDeleted() || b.GetDisplayName() != "阿美" {
		t.Fatalf("存活的買家：%v", b)
	}
	if _, err := e.h.ListBlockedBuyers(e.ctx, connect.NewRequest(&pb.ListBlockedBuyersRequest{PageToken: resp.Msg.GetNextPageToken()})); err != nil || e.m.input.After == nil || e.m.input.After.BuyerID != idfixture.Buyer(82) {
		t.Fatalf("游標：%v %+v", err, e.m.input.After)
	}
	other := currentStore()
	other.StoreID = idfixture.Store(12)
	if _, err := e.h.ListBlockedBuyers(ctxWithStore(other), connect.NewRequest(&pb.ListBlockedBuyersRequest{PageToken: resp.Msg.GetNextPageToken()})); err == nil {
		t.Fatal("別家店的 token 要被拒絕")
	}
}

func TestListBlockedBuyersSkipsAPageOfOnlyClosedBuyers(t *testing.T) {
	e := newBlockEnv(t)
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	cursor := &model.BlockedBuyerCursor{Time: at, BuyerID: idfixture.Buyer(81)}
	e.m.page = model.BlockedBuyerPage{Items: []model.BlockedBuyer{{BuyerID: idfixture.Buyer(81), BlockedAt: at}}, Next: cursor}
	e.m.later = []model.BlockedBuyerPage{{Items: []model.BlockedBuyer{{BuyerID: idfixture.Buyer(80), BlockedAt: at.Add(-time.Hour)}}}}
	resp, err := e.h.ListBlockedBuyers(e.ctx, connect.NewRequest(&pb.ListBlockedBuyersRequest{PageSize: 1}))
	if err != nil {
		t.Fatal(err)
	}
	if got := resp.Msg.GetBlockedBuyers(); len(got) != 1 || got[0].GetBuyer().GetId() != idfixture.Buyer(80).String() || resp.Msg.GetNextPageToken() != "" {
		t.Fatalf("整頁都是已關閉的買家要繼續往下讀：%v %q", got, resp.Msg.GetNextPageToken())
	}
	if e.m.input.After == nil || e.m.input.After.BuyerID != idfixture.Buyer(81) {
		t.Fatalf("第二次讀要帶上一頁的游標：%+v", e.m.input.After)
	}
}

func reviewRef() *pb.BlockBuyerRequest {
	return &pb.BlockBuyerRequest{Source: &pb.BlockBuyerRequest_ReviewId{ReviewId: uuid.UUID{9}.String()}}
}

func TestBlockBuyerByReviewBlocksTheReviewerInTheCallersStore(t *testing.T) {
	e := newBlockEnv(t)
	e.reviews.err = nil
	e.reviews.r = review.Review{ID: uuid.UUID{9}, BuyerID: idfixture.Buyer(80), StoreID: idfixture.Store(11)}
	resp, err := e.h.BlockBuyer(e.ctx, connect.NewRequest(reviewRef()))
	if err != nil || !resp.Msg.GetChanged() {
		t.Fatalf("%v %v", resp, err)
	}
	if len(e.m.blocked) != 1 || e.m.blocked[0] != [2]uuid.UUID{idfixture.Store(11).UUID(), idfixture.Buyer(80).UUID()} {
		t.Fatalf("要以店 11 封鎖寫評價的買家 80：%+v", e.m.blocked)
	}
	if !e.reviews.gotViewer.IsZero() || e.authors.got != (social.Caller{}) {
		t.Fatalf("店家以訪客的公開規則讀評價、不問 social：觀看者 %s social %+v", e.reviews.gotViewer, e.authors.got)
	}
}

func TestBlockBuyerByAnUnreadableReviewIsNotFound(t *testing.T) {
	e := newBlockEnv(t)
	if _, err := e.h.BlockBuyer(e.ctx, connect.NewRequest(reviewRef())); apperr.KindOf(err) != apperr.KindNotFound || len(e.m.blocked) != 0 {
		t.Fatalf("看不到的評價要 not_found、不寫入：%v %+v", err, e.m.blocked)
	}
}

func TestBlockBuyerByAnotherStoresReviewIsNotFound(t *testing.T) {
	e := newBlockEnv(t)
	e.reviews.err = nil
	e.reviews.r = review.Review{ID: uuid.UUID{9}, BuyerID: idfixture.Buyer(80), StoreID: idfixture.Store(12)}
	if _, err := e.h.BlockBuyer(e.ctx, connect.NewRequest(reviewRef())); apperr.KindOf(err) != apperr.KindNotFound || len(e.m.blocked) != 0 {
		t.Fatalf("別家店的評價與讀不到同一個答案：%v %+v", err, e.m.blocked)
	}
}

func TestBlockBuyerByAReviewWrittenByTheOwnersBuyerIdentityIsRejected(t *testing.T) {
	e := newBlockEnv(t)
	e.reviews.err = nil
	e.reviews.r = review.Review{ID: uuid.UUID{9}, BuyerID: idfixture.Buyer(70), StoreID: idfixture.Store(11)}
	if _, err := e.h.BlockBuyer(e.ctx, connect.NewRequest(reviewRef())); apperr.KindOf(err) != apperr.KindInvalidInput || len(e.m.blocked) != 0 {
		t.Fatalf("店家封鎖店主本人的買家身分要 invalid_argument、不寫入：%v %+v", err, e.m.blocked)
	}
}

func messageRef() *pb.BlockBuyerRequest {
	return &pb.BlockBuyerRequest{Source: &pb.BlockBuyerRequest_MessageId{MessageId: uuid.UUID{9}.String()}}
}

func TestBlockBuyerByMessageBlocksTheConversationsBuyerForTheStoreSide(t *testing.T) {
	e := newBlockEnv(t)
	e.msgs.err = nil
	e.msgs.parties = im.ConversationParties{BuyerID: idfixture.Buyer(80), StoreID: idfixture.Store(11)}
	resp, err := e.h.BlockBuyer(e.ctx, connect.NewRequest(messageRef()))
	if err != nil || !resp.Msg.GetChanged() {
		t.Fatalf("%v %v", resp, err)
	}
	if len(e.m.blocked) != 1 || e.m.blocked[0] != [2]uuid.UUID{idfixture.Store(11).UUID(), idfixture.Buyer(80).UUID()} {
		t.Fatalf("要以店 11 封鎖對話的買家 80：%+v", e.m.blocked)
	}
	if e.msgs.gotID != (uuid.UUID{9}) || e.authors.got != (social.Caller{}) || !e.reviews.gotViewer.IsZero() {
		t.Fatalf("訊息參照只問 im：%v social %+v", e.msgs.gotID, e.authors.got)
	}
}

func TestBlockBuyerByMessageOfAnotherStoresConversationIsNotFoundLikeAMissingMessage(t *testing.T) {
	e := newBlockEnv(t)
	e.msgs.err = nil
	e.msgs.parties = im.ConversationParties{BuyerID: idfixture.Buyer(80), StoreID: idfixture.Store(12)}
	_, notParty := e.h.BlockBuyer(e.ctx, connect.NewRequest(messageRef()))
	e.msgs.err = apperr.DeveloperOnly(apperr.KindNotFound, "no message")
	_, missing := e.h.BlockBuyer(e.ctx, connect.NewRequest(messageRef()))
	if apperr.KindOf(notParty) != apperr.KindNotFound || apperr.KindOf(missing) != apperr.KindNotFound {
		t.Fatalf("非對話方 %v；不存在 %v", notParty, missing)
	}
	if notParty.Error() != missing.Error() || errsentence.Of(notParty) != errsentence.Of(missing) {
		t.Fatalf("兩種 not_found 的訊息不同會洩漏訊息存在：%q vs %q", notParty, missing)
	}
	if len(e.m.blocked) != 0 {
		t.Fatalf("被拒絕的請求不能寫入：%+v", e.m.blocked)
	}
}

func TestBlockBuyerByMessageRejectsTheOwnersOwnBuyerIdentityAndAClosedBuyer(t *testing.T) {
	e := newBlockEnv(t)
	e.msgs.err = nil
	for buyerID, kind := range map[ids.BuyerID]apperr.Kind{idfixture.Buyer(70): apperr.KindInvalidInput, idfixture.Buyer(81): apperr.KindNotFound} {
		e.msgs.parties = im.ConversationParties{BuyerID: buyerID, StoreID: idfixture.Store(11)}
		if _, err := e.h.BlockBuyer(e.ctx, connect.NewRequest(messageRef())); apperr.KindOf(err) != kind {
			t.Fatalf("買家 %s：%v", buyerID, err)
		}
	}
	if len(e.m.blocked) != 0 {
		t.Fatalf("被拒絕的請求不能寫入：%+v", e.m.blocked)
	}
}
