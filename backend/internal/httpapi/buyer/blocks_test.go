package buyer

import (
	"context"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"

	"github.com/Will413028/hawkr/backend/internal/httpapi/blocks"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/buyer/v1"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	model "github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type blockFake struct {
	fakeModule
	blockedBuyers  [][2]ids.BuyerID
	blockedStores  [][2]uuid.UUID
	changed        bool
	buyerPage      model.BlockedBuyerPage
	storePage      model.BlockedStorePage
	display        []model.Display
	displayCalls   int
	gotBuyerInput  model.BlockedBuyerListInput
	unblockedStore [][2]uuid.UUID
}

func (f *blockFake) BlockBuyer(_ context.Context, b, t ids.BuyerID) (bool, error) {
	f.blockedBuyers = append(f.blockedBuyers, [2]ids.BuyerID{b, t})
	return f.changed, nil
}
func (f *blockFake) BlockStore(_ context.Context, b ids.BuyerID, s ids.StoreID) (bool, error) {
	f.blockedStores = append(f.blockedStores, [2]uuid.UUID{b.UUID(), s.UUID()})
	return f.changed, nil
}
func (f *blockFake) UnblockBuyer(context.Context, ids.BuyerID, ids.BuyerID) (bool, error) {
	return f.changed, nil
}
func (f *blockFake) UnblockStore(_ context.Context, b ids.BuyerID, s ids.StoreID) (bool, error) {
	f.unblockedStore = append(f.unblockedStore, [2]uuid.UUID{b.UUID(), s.UUID()})
	return f.changed, nil
}
func (f *blockFake) ListBlockedBuyers(_ context.Context, in model.BlockedBuyerListInput) (model.BlockedBuyerPage, error) {
	f.gotBuyerInput = in
	return f.buyerPage, nil
}
func (f *blockFake) ListBlockedStores(context.Context, model.BlockedStoreListInput) (model.BlockedStorePage, error) {
	return f.storePage, nil
}
func (f *blockFake) BatchDisplay(context.Context, []ids.BuyerID) ([]model.Display, error) {
	f.displayCalls++
	return f.display, nil
}

type fakeAuthors struct {
	author social.ContentAuthor
	got    social.Caller
}

func (f *fakeAuthors) ContentAuthorFor(_ context.Context, c social.Caller, _ social.Target) (social.ContentAuthor, error) {
	f.got = c
	return f.author, nil
}

type fakeReviews struct {
	r         review.Review
	err       error
	gotViewer ids.BuyerID
}

func (f *fakeReviews) GetReview(_ context.Context, _ uuid.UUID, viewer ids.BuyerID) (review.Review, error) {
	f.gotViewer = viewer
	return f.r, f.err
}

type fakeMessages struct {
	parties im.ConversationParties
	err     error
	gotID   uuid.UUID
}

func (f *fakeMessages) MessageParties(_ context.Context, id uuid.UUID) (im.ConversationParties, error) {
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

func (s storesOf) Store(_ context.Context, id ids.StoreID) (seller.Store, error) {
	if v, ok := s[id]; ok {
		return seller.Store{StoreID: id, AccountID: v}, nil
	}
	return seller.Store{}, apperr.DeveloperOnly(apperr.KindNotFound, "no store")
}

var callerBuyerID = idfixture.Buyer(5007)

type blockEnv struct {
	h       *App
	m       *blockFake
	authors *fakeAuthors
	reviews *fakeReviews
	msgs    *fakeMessages
	ctx     context.Context
}

func newBlockEnv(t *testing.T, cards ...seller.StoreCard) *blockEnv {
	t.Helper()
	m := &blockFake{fakeModule: fakeModule{profile: model.Profile{BuyerID: callerBuyerID, AccountID: idfixture.Account(1)}}}
	authors := &fakeAuthors{}
	reviews := &fakeReviews{err: apperr.DeveloperOnly(apperr.KindNotFound, "no review")}
	msgs := &fakeMessages{err: apperr.DeveloperOnly(apperr.KindNotFound, "no message")}
	src := blocks.Sources{Authors: authors, Reviews: reviews, Messages: msgs, Identities: blocks.Identities{
		Buyers: accountsOf{callerBuyerID.UUID(): idfixture.Account(1), idfixture.Buyer(6).UUID(): idfixture.Account(2)},
		Stores: storesOf{idfixture.Store(10): idfixture.Account(1), idfixture.Store(20): idfixture.Account(2)},
	}}
	images, err := rpc.NewImages("http://localhost:8787")
	if err != nil {
		t.Fatal(err)
	}
	h := mustAppWith(t, m, images, Ports{Stores: fakeStores{cards: cards}}, src)
	ctx := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(1)})
	return &blockEnv{h: h, m: m, authors: authors, reviews: reviews, msgs: msgs, ctx: ctx}
}

func card(id ids.StoreID, status seller.CardStatus) seller.StoreCard {
	name := "店"
	return seller.StoreCard{StoreID: id, StoreCode: idfixture.Number(id.UUID()), Name: &name, Status: status}
}

func commentRef() *pb.BlockAuthorRequest {
	return &pb.BlockAuthorRequest{Source: &pb.BlockAuthorRequest_CommentId{CommentId: uuid.UUID{9}.String()}}
}

func TestBlockAuthorBlocksABuyerAuthorAndReportsWhetherStateChanged(t *testing.T) {
	for _, changed := range []bool{true, false} {
		e := newBlockEnv(t)
		e.m.changed = changed
		e.authors.author = social.ContentAuthor{Found: true, Author: social.Actor{Kind: social.ActorBuyer, ID: idfixture.Buyer(6).UUID()}, StoreID: idfixture.Store(20)}
		resp, err := e.h.BlockAuthor(declared(e.ctx, "BlockAuthor"), connect.NewRequest(commentRef()))
		if err != nil || resp.Msg.GetChanged() != changed {
			t.Fatalf("changed=%v resp=%v err=%v", changed, resp, err)
		}
		if len(e.m.blockedBuyers) != 1 || e.m.blockedBuyers[0] != [2]ids.BuyerID{callerBuyerID, idfixture.Buyer(6)} || len(e.m.blockedStores) != 0 {
			t.Fatalf("要以呼叫者的買家身分封鎖買家 6：%+v %+v", e.m.blockedBuyers, e.m.blockedStores)
		}
		if e.authors.got.BuyerID != callerBuyerID || e.authors.got.Store != nil {
			t.Fatalf("解析要以呼叫者的買家身分讀：%+v", e.authors.got)
		}
	}
}

func TestBlockAuthorBlocksAStoreAuthorAsAStore(t *testing.T) {
	e := newBlockEnv(t, card(idfixture.Store(20), seller.CardOpen))
	e.m.changed = true
	e.authors.author = social.ContentAuthor{Found: true, Author: social.Actor{Kind: social.ActorStore, ID: idfixture.Store(20).UUID()}, StoreID: idfixture.Store(20)}
	if _, err := e.h.BlockAuthor(declared(e.ctx, "BlockAuthor"), connect.NewRequest(commentRef())); err != nil {
		t.Fatal(err)
	}
	if len(e.m.blockedStores) != 1 || e.m.blockedStores[0] != [2]uuid.UUID{callerBuyerID.UUID(), idfixture.Store(20).UUID()} || len(e.m.blockedBuyers) != 0 {
		t.Fatalf("要封鎖店 20：%+v %+v", e.m.blockedBuyers, e.m.blockedStores)
	}
}

func TestBlockAuthorOfAnUnreadableReferenceIsNotFoundAndWritesNothing(t *testing.T) {
	e := newBlockEnv(t)
	_, err := e.h.BlockAuthor(declared(e.ctx, "BlockAuthor"), connect.NewRequest(commentRef()))
	if apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("讀不到的參照要 not_found：%v", err)
	}
	if len(e.m.blockedBuyers)+len(e.m.blockedStores) != 0 {
		t.Fatal("讀不到的參照不能寫入")
	}
}

func TestBlockingTheCallersOwnStoreIsRejectedOnEveryEntryPoint(t *testing.T) {
	e := newBlockEnv(t, card(idfixture.Store(10), seller.CardOpen))
	_, err := e.h.BlockStore(declared(e.ctx, "BlockStore"), connect.NewRequest(&pb.BlockStoreRequest{StoreId: idfixture.Store(10).String()}))
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("封鎖自己的店要 invalid_argument：%v", err)
	}
	e.authors.author = social.ContentAuthor{Found: true, Author: social.Actor{Kind: social.ActorStore, ID: idfixture.Store(10).UUID()}, StoreID: idfixture.Store(10)}
	_, err = e.h.BlockAuthor(declared(e.ctx, "BlockAuthor"), connect.NewRequest(commentRef()))
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("從留言封鎖自己的店要 invalid_argument：%v", err)
	}
	if len(e.m.blockedStores) != 0 {
		t.Fatalf("被拒絕的請求不能寫入：%+v", e.m.blockedStores)
	}
}

func TestBlockStoreRejectsAStoreWithoutACardWithoutRevealingItExists(t *testing.T) {
	e := newBlockEnv(t)
	_, err := e.h.BlockStore(declared(e.ctx, "BlockStore"), connect.NewRequest(&pb.BlockStoreRequest{StoreId: idfixture.Store(20).String()}))
	if apperr.KindOf(err) != apperr.KindNotFound || len(e.m.blockedStores) != 0 {
		t.Fatalf("err=%v writes=%+v", err, e.m.blockedStores)
	}
}

func TestBlockStoreAndUnblocksReportChange(t *testing.T) {
	e := newBlockEnv(t, card(idfixture.Store(20), seller.CardOpen))
	e.m.changed = true
	bs, err := e.h.BlockStore(declared(e.ctx, "BlockStore"), connect.NewRequest(&pb.BlockStoreRequest{StoreId: idfixture.Store(20).String()}))
	if err != nil || !bs.Msg.GetChanged() {
		t.Fatalf("%v %v", bs, err)
	}
	us, err := e.h.UnblockStore(declared(e.ctx, "UnblockStore"), connect.NewRequest(&pb.UnblockStoreRequest{StoreId: idfixture.Store(20).String()}))
	if err != nil || !us.Msg.GetChanged() || e.m.unblockedStore[0] != [2]uuid.UUID{callerBuyerID.UUID(), idfixture.Store(20).UUID()} {
		t.Fatalf("%v %v %+v", us, err, e.m.unblockedStore)
	}
	e.m.changed = false
	ub, err := e.h.UnblockBuyer(declared(e.ctx, "UnblockBuyer"), connect.NewRequest(&pb.UnblockBuyerRequest{BuyerId: idfixture.Buyer(6).String()}))
	if err != nil || ub.Msg.GetChanged() {
		t.Fatalf("冪等：本來就沒封鎖 changed 要是 false：%v %v", ub, err)
	}
	if _, err := e.h.UnblockBuyer(declared(e.ctx, "UnblockBuyer"), connect.NewRequest(&pb.UnblockBuyerRequest{BuyerId: "x"})); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("ID 格式錯誤：%v", err)
	}
}

func TestListBlockedBuyersShowsClosedBuyersAsDeletedWithOneBatchLookup(t *testing.T) {
	e := newBlockEnv(t)
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	name := "阿美"
	e.m.buyerPage = model.BlockedBuyerPage{
		Items: []model.BlockedBuyerItem{{BuyerID: idfixture.Buyer(6), Time: at}, {BuyerID: idfixture.Buyer(7), Time: at.Add(-time.Hour)}, {BuyerID: idfixture.Buyer(8), Time: at.Add(-2 * time.Hour)}},
		Next:  &model.BlockedBuyerCursor{Time: at.Add(-2 * time.Hour), BuyerID: idfixture.Buyer(8)},
	}
	e.m.display = []model.Display{{BuyerID: idfixture.Buyer(6), DisplayName: &name}, {BuyerID: idfixture.Buyer(7), DisplayName: &name, Deleted: true}}
	resp, err := e.h.ListBlockedBuyers(declared(e.ctx, "ListBlockedBuyers"), connect.NewRequest(&pb.ListBlockedBuyersRequest{PageSize: 3}))
	if err != nil {
		t.Fatal(err)
	}
	got := resp.Msg.GetBlockedBuyers()
	if e.m.displayCalls != 1 || len(got) != 3 || e.m.gotBuyerInput.BuyerID != callerBuyerID || e.m.gotBuyerInput.PageSize != 3 {
		t.Fatalf("批次一次、帶呼叫者與頁大小：calls=%d rows=%d in=%+v", e.m.displayCalls, len(got), e.m.gotBuyerInput)
	}
	if got[0].GetDeleted() || got[0].GetDisplayName() != "阿美" {
		t.Fatalf("存活的買家：%v", got[0])
	}
	for _, i := range []int{1, 2} {
		if !got[i].GetDeleted() || got[i].GetDisplayName() != "" || got[i].GetAvatar() != nil || got[i].GetBuyerId() == "" {
			t.Fatalf("已關閉的買家要顯示成已刪除（沒有名稱與頭像）、仍有 id 可解除：%v", got[i])
		}
	}
	if resp.Msg.GetNextPageToken() == "" {
		t.Fatal("有下一頁要帶 token")
	}
	if _, err := e.h.ListBlockedBuyers(declared(e.ctx, "ListBlockedBuyers"), connect.NewRequest(&pb.ListBlockedBuyersRequest{PageToken: resp.Msg.GetNextPageToken()})); err != nil || e.m.gotBuyerInput.After == nil || e.m.gotBuyerInput.After.BuyerID != idfixture.Buyer(8) {
		t.Fatalf("游標：%v %+v", err, e.m.gotBuyerInput.After)
	}
	if _, err := e.h.ListBlockedBuyers(declared(e.ctx, "ListBlockedBuyers"), connect.NewRequest(&pb.ListBlockedBuyersRequest{PageToken: "garbage"})); err == nil || connect.CodeOf(rpc.ConnectError(e.ctx, err)) != connect.CodeInvalidArgument {
		t.Fatalf("壞 token：%v", err)
	}
}

func TestListBlockedStoresShowsATerminatedStoreAsClosed(t *testing.T) {
	e := newBlockEnv(t, card(idfixture.Store(20), seller.CardOpen), card(idfixture.Store(21), seller.CardClosed))
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	e.m.storePage = model.BlockedStorePage{Items: []model.BlockedStoreItem{{StoreID: idfixture.Store(20), Time: at}, {StoreID: idfixture.Store(21), Time: at.Add(-time.Hour)}, {StoreID: idfixture.Store(22), Time: at.Add(-2 * time.Hour)}}}
	resp, err := e.h.ListBlockedStores(declared(e.ctx, "ListBlockedStores"), connect.NewRequest(&pb.ListBlockedStoresRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	got := resp.Msg.GetBlockedStores()
	if len(got) != 3 {
		t.Fatalf("所有封鎖的列都在名單裡：%d", len(got))
	}
	if got[0].GetStore().GetStatus() != commonpb.StoreCardStatus_STORE_CARD_STATUS_OPEN || got[1].GetStore().GetStatus() != commonpb.StoreCardStatus_STORE_CARD_STATUS_CLOSED {
		t.Fatalf("營業中與已關閉的店：%v %v", got[0].GetStore(), got[1].GetStore())
	}
	if got[2].GetStore() != nil || got[2].GetStoreId() != idfixture.Store(22).String() {
		t.Fatalf("沒有卡片的店不顯示卡片但仍可解除：%v", got[2])
	}
}

func TestEveryBlockEntryPointRequiresTheBuyerIdentity(t *testing.T) {
	e := newBlockEnv(t)
	anon := context.Background()
	_, err1 := e.h.BlockStore(declared(anon, "BlockStore"), connect.NewRequest(&pb.BlockStoreRequest{StoreId: idfixture.Store(20).String()}))
	_, err2 := e.h.BlockAuthor(declared(anon, "BlockAuthor"), connect.NewRequest(commentRef()))
	_, err3 := e.h.ListBlockedBuyers(declared(anon, "ListBlockedBuyers"), connect.NewRequest(&pb.ListBlockedBuyersRequest{}))
	for i, err := range []error{err1, err2, err3} {
		if err == nil || connect.CodeOf(rpc.ConnectError(anon, err)) != connect.CodeInternal {
			t.Fatalf("入口 %d 沒有呼叫者要 internal（授權鏈壞了）：%v", i, err)
		}
	}
}

func TestBlockAuthorTwiceSucceedsAndTheSecondCallChangesNothing(t *testing.T) {
	e := newBlockEnv(t)
	e.authors.author = social.ContentAuthor{Found: true, Author: social.Actor{Kind: social.ActorBuyer, ID: idfixture.Buyer(6).UUID()}, StoreID: idfixture.Store(20)}
	for i, want := range []bool{true, false} {
		e.m.changed = want
		resp, err := e.h.BlockAuthor(declared(e.ctx, "BlockAuthor"), connect.NewRequest(commentRef()))
		if err != nil || resp.Msg.GetChanged() != want {
			t.Fatalf("第 %d 次：changed=%v resp=%v err=%v", i+1, want, resp, err)
		}
	}
	if len(e.m.blockedBuyers) != 2 {
		t.Fatalf("兩次都要走封鎖入口：%+v", e.m.blockedBuyers)
	}
}

func reviewRef() *pb.BlockAuthorRequest {
	return &pb.BlockAuthorRequest{Source: &pb.BlockAuthorRequest_ReviewId{ReviewId: uuid.UUID{9}.String()}}
}

func TestBlockAuthorByReviewBlocksTheReplyingStoreAsAStore(t *testing.T) {
	e := newBlockEnv(t, card(idfixture.Store(20), seller.CardOpen))
	e.m.changed = true
	e.reviews.err = nil
	e.reviews.r = review.Review{ID: uuid.UUID{9}, BuyerID: idfixture.Buyer(6), StoreID: idfixture.Store(20), Reply: &review.Reply{Content: "謝謝"}}
	resp, err := e.h.BlockAuthor(declared(e.ctx, "BlockAuthor"), connect.NewRequest(reviewRef()))
	if err != nil || !resp.Msg.GetChanged() {
		t.Fatalf("%v %v", resp, err)
	}
	if len(e.m.blockedStores) != 1 || e.m.blockedStores[0] != [2]uuid.UUID{callerBuyerID.UUID(), idfixture.Store(20).UUID()} || len(e.m.blockedBuyers) != 0 {
		t.Fatalf("評價的作者是回覆它的店 20，要以店家封鎖：%+v %+v", e.m.blockedBuyers, e.m.blockedStores)
	}
	if e.reviews.gotViewer != callerBuyerID || e.authors.got != (social.Caller{}) {
		t.Fatalf("評價以呼叫者的買家身分讀、不問 social：觀看者 %s social %+v", e.reviews.gotViewer, e.authors.got)
	}
}

func TestBlockAuthorByAnUnreadableReviewIsNotFoundAndWritesNothing(t *testing.T) {
	e := newBlockEnv(t, card(idfixture.Store(20), seller.CardOpen))
	_, err := e.h.BlockAuthor(declared(e.ctx, "BlockAuthor"), connect.NewRequest(reviewRef()))
	if apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("看不到的評價要 not_found：%v", err)
	}
	if len(e.m.blockedBuyers)+len(e.m.blockedStores) != 0 {
		t.Fatal("看不到的評價不能寫入")
	}
}

func TestBlockAuthorByAReviewRepliedByTheCallersOwnStoreIsRejected(t *testing.T) {
	e := newBlockEnv(t, card(idfixture.Store(10), seller.CardOpen))
	e.reviews.err = nil
	e.reviews.r = review.Review{ID: uuid.UUID{9}, BuyerID: idfixture.Buyer(6), StoreID: idfixture.Store(10), Reply: &review.Reply{Content: "謝謝"}}
	_, err := e.h.BlockAuthor(declared(e.ctx, "BlockAuthor"), connect.NewRequest(reviewRef()))
	if apperr.KindOf(err) != apperr.KindInvalidInput || len(e.m.blockedStores) != 0 {
		t.Fatalf("從評價封鎖自己的店要 invalid_argument、不寫入：%v %+v", err, e.m.blockedStores)
	}
}

func messageRef() *pb.BlockAuthorRequest {
	return &pb.BlockAuthorRequest{Source: &pb.BlockAuthorRequest_MessageId{MessageId: uuid.UUID{9}.String()}}
}

func TestBlockAuthorByMessageBlocksTheConversationsStoreForTheBuyerSide(t *testing.T) {
	e := newBlockEnv(t, card(idfixture.Store(20), seller.CardOpen))
	e.m.changed = true
	e.msgs.err = nil
	e.msgs.parties = im.ConversationParties{BuyerID: callerBuyerID, StoreID: idfixture.Store(20)}
	resp, err := e.h.BlockAuthor(declared(e.ctx, "BlockAuthor"), connect.NewRequest(messageRef()))
	if err != nil || !resp.Msg.GetChanged() {
		t.Fatalf("%v %v", resp, err)
	}
	if len(e.m.blockedStores) != 1 || e.m.blockedStores[0] != [2]uuid.UUID{callerBuyerID.UUID(), idfixture.Store(20).UUID()} || len(e.m.blockedBuyers) != 0 {
		t.Fatalf("要以呼叫者的買家身分封鎖對話的店 20：%+v %+v", e.m.blockedBuyers, e.m.blockedStores)
	}
	if e.msgs.gotID != (uuid.UUID{9}) || e.authors.got != (social.Caller{}) || !e.reviews.gotViewer.IsZero() {
		t.Fatalf("訊息參照只問 im：%v social %+v", e.msgs.gotID, e.authors.got)
	}
}

func TestBlockAuthorByMessageBlocksAConversationStoreWithoutAStoreCard(t *testing.T) {
	e := newBlockEnv(t)
	e.m.changed = true
	e.msgs.err = nil
	e.msgs.parties = im.ConversationParties{BuyerID: callerBuyerID, StoreID: idfixture.Store(20)}
	resp, err := e.h.BlockAuthor(declared(e.ctx, "BlockAuthor"), connect.NewRequest(messageRef()))
	if err != nil || !resp.Msg.GetChanged() || len(e.m.blockedStores) != 1 || e.m.blockedStores[0] != [2]uuid.UUID{callerBuyerID.UUID(), idfixture.Store(20).UUID()} {
		t.Fatalf("沒有店家卡片的對話店仍可經 message_id 封鎖：%v %v %+v", resp, err, e.m.blockedStores)
	}
}

func TestBlockAuthorByMessageOfAConversationTheCallerIsNotInIsNotFoundLikeAMissingMessage(t *testing.T) {
	e := newBlockEnv(t, card(idfixture.Store(20), seller.CardOpen))
	e.msgs.err = nil
	e.msgs.parties = im.ConversationParties{BuyerID: idfixture.Buyer(6), StoreID: idfixture.Store(20)}
	_, notParty := e.h.BlockAuthor(declared(e.ctx, "BlockAuthor"), connect.NewRequest(messageRef()))
	e.msgs.err = apperr.DeveloperOnly(apperr.KindNotFound, "no message")
	_, missing := e.h.BlockAuthor(declared(e.ctx, "BlockAuthor"), connect.NewRequest(messageRef()))
	if apperr.KindOf(notParty) != apperr.KindNotFound || apperr.KindOf(missing) != apperr.KindNotFound {
		t.Fatalf("非對話方 %v；不存在 %v", notParty, missing)
	}
	if notParty.Error() != missing.Error() || errsentence.Of(notParty) != errsentence.Of(missing) {
		t.Fatalf("兩種 not_found 的訊息不同會洩漏訊息存在：%q vs %q", notParty, missing)
	}
	if len(e.m.blockedBuyers)+len(e.m.blockedStores) != 0 {
		t.Fatal("被拒絕的請求不能寫入")
	}
}

func TestBlockAuthorByMessageRejectsTheCallersOwnStoreConversation(t *testing.T) {
	e := newBlockEnv(t, card(idfixture.Store(10), seller.CardOpen))
	e.msgs.err = nil
	e.msgs.parties = im.ConversationParties{BuyerID: callerBuyerID, StoreID: idfixture.Store(10)}
	_, err := e.h.BlockAuthor(declared(e.ctx, "BlockAuthor"), connect.NewRequest(messageRef()))
	if apperr.KindOf(err) != apperr.KindInvalidInput || len(e.m.blockedStores) != 0 {
		t.Fatalf("封鎖自己的店要 invalid_argument、不寫入：%v %+v", err, e.m.blockedStores)
	}
}

func TestBlockAuthorByMessageRejectsAMalformedMessageID(t *testing.T) {
	e := newBlockEnv(t)
	_, err := e.h.BlockAuthor(declared(e.ctx, "BlockAuthor"), connect.NewRequest(&pb.BlockAuthorRequest{Source: &pb.BlockAuthorRequest_MessageId{MessageId: "x"}}))
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("message_id 格式錯誤：%v", err)
	}
}
