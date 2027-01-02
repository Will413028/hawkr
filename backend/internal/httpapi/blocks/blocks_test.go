package blocks

import (
	"context"
	"errors"
	"strings"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type fakeBuyers map[uuid.UUID]ids.AccountID

func (f fakeBuyers) AccountIDByBuyerID(_ context.Context, id ids.BuyerID) (ids.AccountID, error) {
	if a, ok := f[id.UUID()]; ok {
		return a, nil
	}
	return ids.AccountID{}, apperr.DeveloperOnly(apperr.KindNotFound, "no buyer")
}

type fakeStores map[ids.StoreID]ids.AccountID

func (f fakeStores) Store(_ context.Context, id ids.StoreID) (seller.Store, error) {
	if a, ok := f[id]; ok {
		return seller.Store{StoreID: id, AccountID: a}, nil
	}
	return seller.Store{}, apperr.DeveloperOnly(apperr.KindNotFound, "no store")
}

func testIdentities() Identities {
	return Identities{Buyers: fakeBuyers{idfixture.Buyer(1).UUID(): idfixture.Account(100), idfixture.Buyer(2).UUID(): idfixture.Account(200)}, Stores: fakeStores{idfixture.Store(10): idfixture.Account(100), idfixture.Store(20): idfixture.Account(200)}}
}

func TestRejectSamePersonRejectsABuyerBlockingTheirOwnStore(t *testing.T) {
	err := testIdentities().RejectSamePerson(context.Background(), idfixture.Buyer(1), idfixture.Store(10))
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("買家封鎖自己的店要 invalid_argument：%v", err)
	}
}

func TestRejectSamePersonRejectsAStoreBlockingTheOwnersBuyerIdentity(t *testing.T) {
	err := testIdentities().RejectSamePerson(context.Background(), idfixture.Buyer(2), idfixture.Store(20))
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("店家封鎖店主本人的買家身分要 invalid_argument：%v", err)
	}
}

func TestRejectSamePersonAllowsDifferentPeople(t *testing.T) {
	for _, c := range []struct {
		buyer ids.BuyerID
		store ids.StoreID
	}{{idfixture.Buyer(1), idfixture.Store(20)}, {idfixture.Buyer(2), idfixture.Store(10)}} {
		if err := testIdentities().RejectSamePerson(context.Background(), c.buyer, c.store); err != nil {
			t.Fatalf("買家 %s 與店 %s 是不同的人：%v", c.buyer, c.store, err)
		}
	}
}

func TestRejectSamePersonHidesNothingForMissingParties(t *testing.T) {
	if err := testIdentities().RejectSamePerson(context.Background(), idfixture.Buyer(1), idfixture.Store(999)); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("店家不存在：%v", err)
	}
	if err := testIdentities().RejectSamePerson(context.Background(), idfixture.Buyer(999), idfixture.Store(10)); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("買家不存在：%v", err)
	}
}

type fakeAuthors struct {
	got    social.ContentAuthor
	err    error
	called social.Target
}

func (f *fakeAuthors) ContentAuthorFor(_ context.Context, _ social.Caller, t social.Target) (social.ContentAuthor, error) {
	f.called = t
	return f.got, f.err
}

func TestResolveAuthorReadsTheReferenceByItsKind(t *testing.T) {
	id := uuid.UUID{1}
	a := &fakeAuthors{got: social.ContentAuthor{Found: true, Author: social.Actor{Kind: social.ActorBuyer, ID: idfixture.Buyer(5).UUID()}}}
	if _, err := (Sources{Authors: a}).ResolveAuthor(context.Background(), social.Caller{}, Ref{CommentID: id.String()}); err != nil || a.called.Kind != social.TargetComment || a.called.ID != id {
		t.Fatalf("留言：%v %+v", err, a.called)
	}
	if _, err := (Sources{Authors: a}).ResolveAuthor(context.Background(), social.Caller{}, Ref{ForumEntryID: id.String()}); err != nil || a.called.Kind != social.TargetForumEntry {
		t.Fatalf("討論區：%v %+v", err, a.called)
	}
}

func TestResolveAuthorMapsAnUnreadableReferenceToNotFound(t *testing.T) {
	a := &fakeAuthors{}
	_, err := (Sources{Authors: a}).ResolveAuthor(context.Background(), social.Caller{}, Ref{CommentID: uuid.UUID{1}.String()})
	if apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("讀不到要 not_found：%v", err)
	}
}

func TestResolveAuthorRejectsAnAmbiguousOrEmptyReference(t *testing.T) {
	a := &fakeAuthors{}
	id := uuid.UUID{1}.String()
	for name, ref := range map[string]Ref{
		"都沒設": {}, "都設了": {CommentID: id, ForumEntryID: id}, "留言與評價": {CommentID: id, ReviewID: id},
		"格式錯誤": {CommentID: "x"}, "評價格式錯誤": {ReviewID: "x"},
	} {
		if _, err := (Sources{Authors: a}).ResolveAuthor(context.Background(), social.Caller{}, ref); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Fatalf("%s要 invalid_argument：%v", name, err)
		}
	}
	boom := errors.New("boom")
	a.err = boom
	if _, err := (Sources{Authors: a}).ResolveAuthor(context.Background(), social.Caller{}, Ref{CommentID: id}); !errors.Is(err, boom) {
		t.Fatalf("模組錯誤原樣回傳：%v", err)
	}
}

type fakeDisplays struct {
	rows  []buyer.Display
	calls int
}

func (f *fakeDisplays) BatchDisplay(_ context.Context, _ []ids.BuyerID) ([]buyer.Display, error) {
	f.calls++
	return f.rows, nil
}

func TestBuyerViewsShowsClosedAndMissingBuyersAsDeletedWithOneLookup(t *testing.T) {
	name, avatar := "Amy", "k/a.png"
	d := &fakeDisplays{rows: []buyer.Display{
		{BuyerID: idfixture.Buyer(1), DisplayName: &name, Avatar: &avatar},
		{BuyerID: idfixture.Buyer(2), DisplayName: &name, Avatar: &avatar, Deleted: true},
	}}
	got, err := BuyerViews(context.Background(), d, []ids.BuyerID{idfixture.Buyer(1), idfixture.Buyer(2), idfixture.Buyer(3)})
	if err != nil || d.calls != 1 {
		t.Fatalf("批次一次：%v %d", err, d.calls)
	}
	if v := got[idfixture.Buyer(1)]; v.Deleted || v.DisplayName != "Amy" || v.Avatar == nil {
		t.Fatalf("存活的買家：%+v", v)
	}
	for _, id := range []ids.BuyerID{idfixture.Buyer(2), idfixture.Buyer(3)} {
		if v := got[id]; !v.Deleted || v.DisplayName != "" || v.Avatar != nil {
			t.Fatalf("買家 %s 要顯示成已刪除、不帶名稱與頭像：%+v", id, v)
		}
	}
}

func TestLiveBuyerRejectsClosedAndMissingBuyers(t *testing.T) {
	name := "Amy"
	d := &fakeDisplays{rows: []buyer.Display{{BuyerID: idfixture.Buyer(1), DisplayName: &name}, {BuyerID: idfixture.Buyer(2), Deleted: true}}}
	if err := LiveBuyer(context.Background(), d, idfixture.Buyer(1)); err != nil {
		t.Fatal(err)
	}
	for _, id := range []ids.BuyerID{idfixture.Buyer(2), idfixture.Buyer(3)} {
		if err := LiveBuyer(context.Background(), d, id); apperr.KindOf(err) != apperr.KindNotFound {
			t.Fatalf("買家 %s：%v", id, err)
		}
	}
}

type fakeReviews struct {
	r         review.Review
	err       error
	gotID     uuid.UUID
	gotViewer ids.BuyerID
	calls     int
}

func (f *fakeReviews) GetReview(_ context.Context, id uuid.UUID, viewer ids.BuyerID) (review.Review, error) {
	f.calls++
	f.gotID, f.gotViewer = id, viewer
	return f.r, f.err
}

func TestResolveAuthorOfAReviewForABuyerIsTheReplyingStoreReadAsTheViewer(t *testing.T) {
	id := uuid.UUID{7}
	f := &fakeReviews{r: review.Review{ID: id, BuyerID: idfixture.Buyer(3), StoreID: idfixture.Store(20), Reply: &review.Reply{Content: "謝謝"}}}
	a := &fakeAuthors{}
	got, err := (Sources{Authors: a, Reviews: f}).ResolveAuthor(context.Background(), social.Caller{BuyerID: idfixture.Buyer(5)}, Ref{ReviewID: id.String()})
	if err != nil || got.Author != (social.Actor{Kind: social.ActorStore, ID: idfixture.Store(20).UUID()}) || got.StoreID != idfixture.Store(20) {
		t.Fatalf("買家以評價封鎖的是回覆它的店：%+v %v", got, err)
	}
	if f.gotID != id || f.gotViewer != idfixture.Buyer(5) || a.called != (social.Target{}) {
		t.Fatalf("評價參照只問 review，而且帶買家自己的封鎖當觀看者：%+v 觀看者 %s social %+v", f.gotID, f.gotViewer, a.called)
	}
}

func TestResolveAuthorOfAReviewForAStoreIsTheReviewingBuyerReadAsAnAnonymousViewer(t *testing.T) {
	id := uuid.UUID{7}
	f := &fakeReviews{r: review.Review{ID: id, BuyerID: idfixture.Buyer(3), StoreID: idfixture.Store(20)}}
	got, err := (Sources{Reviews: f}).ResolveAuthor(context.Background(), social.Caller{Store: &seller.Store{StoreID: idfixture.Store(20)}}, Ref{ReviewID: id.String()})
	if err != nil || got.Author != (social.Actor{Kind: social.ActorBuyer, ID: idfixture.Buyer(3).UUID()}) || got.StoreID != idfixture.Store(20) {
		t.Fatalf("店家以評價封鎖的是寫評價的買家：%+v %v", got, err)
	}
	if !f.gotViewer.IsZero() {
		t.Fatalf("店家以訪客的公開可讀規則讀評價：觀看者 %s", f.gotViewer)
	}
}

func TestResolveAuthorOfAReviewWithoutAVisibleReplyHasNoStoreToBlock(t *testing.T) {
	f := &fakeReviews{r: review.Review{ID: uuid.UUID{7}, BuyerID: idfixture.Buyer(3), StoreID: idfixture.Store(20)}}
	_, err := (Sources{Reviews: f}).ResolveAuthor(context.Background(), social.Caller{BuyerID: idfixture.Buyer(5)}, Ref{ReviewID: uuid.UUID{7}.String()})
	if apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("沒有回覆（或回覆被下架）的評價沒有可封鎖的店：%v", err)
	}
}

func TestResolveAuthorOfAnUnreadableReviewIsNotFound(t *testing.T) {
	f := &fakeReviews{err: apperr.DeveloperOnly(apperr.KindNotFound, "no review")}
	for _, c := range []social.Caller{{BuyerID: idfixture.Buyer(5)}, {Store: &seller.Store{StoreID: idfixture.Store(20)}}} {
		_, err := (Sources{Reviews: f}).ResolveAuthor(context.Background(), c, Ref{ReviewID: uuid.UUID{7}.String()})
		if apperr.KindOf(err) != apperr.KindNotFound {
			t.Fatalf("讀不到的評價要 not_found：%v", err)
		}
		_, hidden := (Sources{Reviews: &fakeReviews{r: review.Review{ID: uuid.UUID{7}, BuyerID: idfixture.Buyer(3), StoreID: idfixture.Store(20)}}}).ResolveAuthor(context.Background(), social.Caller{BuyerID: idfixture.Buyer(5)}, Ref{ReviewID: uuid.UUID{7}.String()})
		if hidden == nil || err.Error() != hidden.Error() {
			t.Fatalf("讀不到的評價要和沒有可封鎖對象的評價相同：%v，%v", err, hidden)
		}
	}
	boom := errors.New("boom")
	f.err = boom
	if _, err := (Sources{Reviews: f}).ResolveAuthor(context.Background(), social.Caller{BuyerID: idfixture.Buyer(5)}, Ref{ReviewID: uuid.UUID{7}.String()}); !errors.Is(err, boom) {
		t.Fatalf("模組錯誤原樣回傳：%v", err)
	}
}

type fakeMessages struct {
	p     im.ConversationParties
	err   error
	gotID uuid.UUID
	calls int
}

func (f *fakeMessages) MessageParties(_ context.Context, id uuid.UUID) (im.ConversationParties, error) {
	f.calls++
	f.gotID = id
	return f.p, f.err
}

func TestResolveAuthorOfAMessageIsTheCounterpartOfTheCaller(t *testing.T) {
	id := uuid.UUID{7}
	f := &fakeMessages{p: im.ConversationParties{BuyerID: idfixture.Buyer(3), StoreID: idfixture.Store(20)}}
	got, err := (Sources{Messages: f}).ResolveAuthor(context.Background(), social.Caller{BuyerID: idfixture.Buyer(3)}, Ref{MessageID: id.String()})
	if err != nil || got.Author != (social.Actor{Kind: social.ActorStore, ID: idfixture.Store(20).UUID()}) || got.StoreID != idfixture.Store(20) {
		t.Fatalf("買家以訊息封鎖的是對話的店：%+v %v", got, err)
	}
	got, err = (Sources{Messages: f}).ResolveAuthor(context.Background(), social.Caller{Store: &seller.Store{StoreID: idfixture.Store(20)}}, Ref{MessageID: id.String()})
	if err != nil || got.Author != (social.Actor{Kind: social.ActorBuyer, ID: idfixture.Buyer(3).UUID()}) || got.StoreID != idfixture.Store(20) {
		t.Fatalf("店家以訊息封鎖的是對話的買家：%+v %v", got, err)
	}
	if f.gotID != id {
		t.Fatalf("問 im 的是請求的訊息：%v", f.gotID)
	}
}

func TestResolveAuthorOfAMessageTheCallerIsNotPartyToIsNotFoundLikeAMissingOne(t *testing.T) {
	ref := Ref{MessageID: uuid.UUID{7}.String()}
	f := &fakeMessages{p: im.ConversationParties{BuyerID: idfixture.Buyer(3), StoreID: idfixture.Store(20)}}
	for name, c := range map[string]social.Caller{
		"別的買家":            {BuyerID: idfixture.Buyer(4)},
		"別家店":             {Store: &seller.Store{StoreID: idfixture.Store(21)}},
		"買家 ID 等於對話的店 ID": {BuyerID: ids.From[ids.BuyerID](idfixture.Store(20).UUID())},
	} {
		_, err := (Sources{Messages: f}).ResolveAuthor(context.Background(), c, ref)
		if apperr.KindOf(err) != apperr.KindNotFound {
			t.Fatalf("%s：%v", name, err)
		}
	}
	missing := &fakeMessages{err: apperr.DeveloperOnly(apperr.KindNotFound, "no message")}
	_, errMissing := (Sources{Messages: missing}).ResolveAuthor(context.Background(), social.Caller{BuyerID: idfixture.Buyer(3)}, ref)
	_, errNotParty := (Sources{Messages: f}).ResolveAuthor(context.Background(), social.Caller{BuyerID: idfixture.Buyer(4)}, ref)
	if errMissing == nil || errNotParty == nil || errMissing.Error() != errNotParty.Error() || errsentence.Of(errMissing) != errsentence.Of(errNotParty) {
		t.Fatalf("不存在與非對話方要是同一個答案：%v vs %v", errMissing, errNotParty)
	}
	boom := errors.New("boom")
	if _, err := (Sources{Messages: &fakeMessages{err: boom}}).ResolveAuthor(context.Background(), social.Caller{BuyerID: idfixture.Buyer(3)}, ref); !errors.Is(err, boom) {
		t.Fatalf("模組錯誤原樣回傳：%v", err)
	}
}

func TestResolveAuthorRequiresExactlyOneReferenceIncludingMessageID(t *testing.T) {
	s := Sources{Messages: &fakeMessages{}}
	if _, err := s.ResolveAuthor(context.Background(), social.Caller{BuyerID: idfixture.Buyer(3)}, Ref{}); apperr.KindOf(err) != apperr.KindInvalidInput || !strings.Contains(err.Error(), "message_id") {
		t.Fatalf("都沒設要指出 message_id：%v", err)
	}
	if _, err := s.ResolveAuthor(context.Background(), social.Caller{BuyerID: idfixture.Buyer(3)}, Ref{MessageID: uuid.UUID{7}.String(), CommentID: uuid.UUID{8}.String()}); apperr.KindOf(err) != apperr.KindInvalidInput || !strings.Contains(err.Error(), "only one of") {
		t.Fatalf("設兩個：%v", err)
	}
	if _, err := s.ResolveAuthor(context.Background(), social.Caller{BuyerID: idfixture.Buyer(3)}, Ref{MessageID: "x"}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("格式錯誤：%v", err)
	}
}

func TestSourcesCompleteNeedsEveryOwner(t *testing.T) {
	full := Sources{Authors: &fakeAuthors{}, Reviews: &fakeReviews{}, Messages: &fakeMessages{}, Identities: testIdentities()}
	if !full.Complete() {
		t.Fatal("來源齊全")
	}
	for name, s := range map[string]Sources{
		"沒有 Authors":  {Reviews: full.Reviews, Messages: full.Messages, Identities: full.Identities},
		"沒有 Reviews":  {Authors: full.Authors, Messages: full.Messages, Identities: full.Identities},
		"沒有 Messages": {Authors: full.Authors, Reviews: full.Reviews, Identities: full.Identities},
		"沒有身分來源":      {Authors: full.Authors, Reviews: full.Reviews, Messages: full.Messages},
	} {
		if s.Complete() {
			t.Fatalf("%s 要不完整", name)
		}
	}
}
