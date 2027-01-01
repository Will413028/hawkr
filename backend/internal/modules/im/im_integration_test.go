//go:build integration

package im_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

var (
	b1 = idfixture.Buyer(11)
	b2 = idfixture.Buyer(12)
)

func TestSeqIsConsecutiveUnderConcurrentFirstSends(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	var mu sync.Mutex
	var seqs []int64
	var wg sync.WaitGroup
	send := func(from im.Party, counterpart uuid.UUID) {
		defer wg.Done()
		for i := range 50 {
			m, err := f.m.Send(ctx, im.SendInput{RequestID: uuid.NewV4(), Sender: from, CounterpartID: counterpart, Type: im.TypeText, Text: fmt.Sprintf("m%d", i)})
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			seqs = append(seqs, m.Seq)
			mu.Unlock()
		}
	}
	wg.Add(2)
	go send(f.buyerParty(b1.UUID()), f.s1)
	go send(f.storeParty(t, f.s1), b1.UUID())
	wg.Wait()
	if t.Failed() {
		return
	}
	slices.Sort(seqs)
	for i, s := range seqs {
		if s != int64(i+1) {
			t.Fatalf("seq 要是 1..100 不重複：第 %d 個是 %d", i, s)
		}
	}
	if n := f.scalar(t, "SELECT count(*) FROM im.conversations"); n != 1 {
		t.Fatalf("對話 %d 列", n)
	}
	if n := f.scalar(t, "SELECT count(*) FROM im.messages"); n != 100 {
		t.Fatalf("訊息 %d 則", n)
	}
	for kind, col := range map[string]string{"BUYER": "buyer_last_read_seq", "STORE": "store_last_read_seq"} {
		last := f.scalar(t, "SELECT max(seq) FROM im.messages WHERE sender_kind = $1", kind)
		if got := f.scalar(t, "SELECT "+col+" FROM im.conversations"); got != last {
			t.Fatalf("%s 的游標 %d，他最後一則的 seq 是 %d", kind, got, last)
		}
	}
}

func TestUnreadEquationAndMarkRead(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	for i := range 3 {
		f.say(t, f.buyerParty(b1.UUID()), f.s1, fmt.Sprintf("m%d", i))
	}
	conv := f.conversation(t, b1, f.s1)
	store := f.storeParty(t, f.s1)
	buyerP := f.buyerParty(b1.UUID())
	unread := func(p im.Party) int64 {
		n, err := f.m.UnreadTotal(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if got := unread(store); got != 3 {
		t.Fatalf("店家未讀 %d，預期 3", got)
	}
	if got := unread(buyerP); got != 0 {
		t.Fatalf("寄件人自己的未讀 %d，預期 0", got)
	}
	if err := f.m.MarkRead(ctx, conv, store, 99); err != nil {
		t.Fatal(err)
	}
	if got := f.scalar(t, "SELECT store_last_read_seq FROM im.conversations"); got != 3 {
		t.Fatalf("MarkRead(99) 只推到 last_seq：%d", got)
	}
	if err := f.m.MarkRead(ctx, conv, store, 1); err != nil {
		t.Fatal(err)
	}
	if got := f.scalar(t, "SELECT store_last_read_seq FROM im.conversations"); got != 3 {
		t.Fatalf("MarkRead 給較小的 seq 不倒退：%d", got)
	}
	if got := unread(store); got != 0 {
		t.Fatalf("已讀後未讀 %d", got)
	}
	for _, sql := range []string{
		"UPDATE im.conversations SET buyer_last_read_seq = last_seq + 1",
		"UPDATE im.conversations SET store_last_read_seq = last_seq + 1",
		"UPDATE im.conversations SET buyer_last_read_seq = -1",
	} {
		if _, err := f.db.Conn(ctx).Exec(ctx, sql); err == nil {
			t.Fatalf("CHECK 要擋下：%s", sql)
		}
	}
	f.say(t, f.buyerParty(b1.UUID()), f.s1, "again")
	if err := f.m.MarkAllRead(ctx, store); err != nil {
		t.Fatal(err)
	}
	if got := unread(store); got != 0 {
		t.Fatalf("MarkAllRead 後未讀 %d", got)
	}
}

func TestReadsDoNotMoveTheReadCursors(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.say(t, f.buyerParty(b1.UUID()), f.s1, "a")
	f.say(t, f.storeParty(t, f.s1), b1.UUID(), "b")
	f.say(t, f.buyerParty(b1.UUID()), f.s1, "c")
	conv := f.conversation(t, b1, f.s1)
	cursors := func() [2]int64 {
		return [2]int64{f.scalar(t, "SELECT buyer_last_read_seq FROM im.conversations"), f.scalar(t, "SELECT store_last_read_seq FROM im.conversations")}
	}
	before := cursors()
	for _, p := range []im.Party{f.buyerParty(b1.UUID()), f.storeParty(t, f.s1)} {
		if _, err := f.m.ListMessages(ctx, conv, p, 0, 10); err != nil {
			t.Fatal(err)
		}
		if _, err := f.m.MessagesAfter(ctx, conv, p, 0, 10); err != nil {
			t.Fatal(err)
		}
		if _, err := f.m.ListConversations(ctx, p, nil, 10); err != nil {
			t.Fatal(err)
		}
		if _, err := f.m.UnreadTotal(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	if after := cursors(); after != before {
		t.Fatalf("讀取改了游標：%v -> %v", before, after)
	}
}

func TestListMessagesKeysetPagesAreStable(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	for i := range 25 {
		f.say(t, f.buyerParty(b1.UUID()), f.s1, fmt.Sprintf("m%d", i))
	}
	conv := f.conversation(t, b1, f.s1)
	p := f.buyerParty(b1.UUID())
	var seen []int64
	var before int64
	for page := range 3 {
		got, err := f.m.ListMessages(ctx, conv, p, before, 10)
		if err != nil {
			t.Fatal(err)
		}
		if want := []int{10, 10, 5}[page]; len(got.Items) != want {
			t.Fatalf("第 %d 頁 %d 則，預期 %d", page, len(got.Items), want)
		}
		if got.HasMore != (page < 2) {
			t.Fatalf("第 %d 頁 HasMore=%v", page, got.HasMore)
		}
		for _, m := range got.Items {
			seen = append(seen, m.Seq)
		}
		before = got.Items[len(got.Items)-1].Seq
		if page == 0 {
			f.say(t, f.buyerParty(b1.UUID()), f.s1, "inserted between pages")
		}
	}
	if len(seen) != 25 {
		t.Fatalf("共 %d 則", len(seen))
	}
	for i, s := range seen {
		if want := int64(25 - i); s != want {
			t.Fatalf("第 %d 則是 seq %d，預期 %d（不重複、不漏、新到的訊息不擠進舊頁）", i, s, want)
		}
	}
	after, err := f.m.MessagesAfter(ctx, conv, p, 24, 10)
	if err != nil || len(after.Items) != 2 || after.Items[0].Seq != 25 || after.Items[1].Seq != 26 {
		t.Fatalf("MessagesAfter(24) = %+v %v", after, err)
	}
}

func TestConversationAuthorizationIsByIDAndSide(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	seedBuyers(t, f.db, []ids.BuyerID{ids.From[ids.BuyerID](f.s1), ids.From[ids.BuyerID](f.s2)})
	f.say(t, f.buyerParty(f.s2), f.s1, "hi")
	conv := f.conversation(t, ids.From[ids.BuyerID](f.s2), f.s1)
	wrong := []im.Party{f.buyerParty(b2.UUID()), f.buyerParty(f.s1), f.storeParty(t, f.s2)}
	for i, p := range wrong {
		if _, err := f.m.ListMessages(ctx, conv, p, 0, 10); kindOf(err) != apperr.KindNotFound {
			t.Fatalf("案例 %d ListMessages：%v", i, err)
		}
		if _, err := f.m.MessagesAfter(ctx, conv, p, 0, 10); kindOf(err) != apperr.KindNotFound {
			t.Fatalf("案例 %d MessagesAfter：%v", i, err)
		}
		if err := f.m.MarkRead(ctx, conv, p, 1); kindOf(err) != apperr.KindNotFound {
			t.Fatalf("案例 %d MarkRead：%v", i, err)
		}
		in := im.SendInput{RequestID: uuid.NewV4(), Sender: p, ConversationID: conv, Type: im.TypeText, Text: "intrude"}
		if _, err := f.m.Send(ctx, in); kindOf(err) != apperr.KindNotFound {
			t.Fatalf("案例 %d Send：%v", i, err)
		}
		page, err := f.m.ListConversations(ctx, p, nil, 10)
		if err != nil || len(page.Items) != 0 {
			t.Fatalf("案例 %d ListConversations 不該看到別人的對話：%+v %v", i, page, err)
		}
	}
	if n := f.scalar(t, "SELECT count(*) FROM im.messages"); n != 1 {
		t.Fatalf("越權的送出留下了訊息：%d", n)
	}
	if _, err := f.m.ListMessages(ctx, uuid.New(), f.buyerParty(b1.UUID()), 0, 10); kindOf(err) != apperr.KindNotFound {
		t.Fatalf("不存在的對話：%v", err)
	}
}

func TestSendFailsClosedAndWritesNothing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	t.Run("store lookup fails", func(t *testing.T) {
		f := setup(t)
		f.stores.err = fmt.Errorf("seller down")
		_, err := f.m.Send(ctx, im.SendInput{RequestID: uuid.NewV4(), Sender: f.buyerParty(b1.UUID()), CounterpartID: f.s1, Type: im.TypeText, Text: "hi"})
		if kindOf(err) != apperr.KindUnavailable {
			t.Fatalf("err = %v", err)
		}
		if n := f.scalar(t, "SELECT count(*) FROM im.messages") + f.scalar(t, "SELECT count(*) FROM im.conversations"); n != 0 {
			t.Fatalf("留下了 %d 列", n)
		}
	})
	t.Run("orders lookup fails while blocked", func(t *testing.T) {
		f := setup(t)
		f.buyers.blocking = true
		f.orders.err = fmt.Errorf("ordering down")
		_, err := f.m.Send(ctx, im.SendInput{RequestID: uuid.NewV4(), Sender: f.buyerParty(b1.UUID()), CounterpartID: f.s1, Type: im.TypeText, Text: "hi"})
		if kindOf(err) != apperr.KindUnavailable {
			t.Fatalf("err = %v", err)
		}
		if n := f.scalar(t, "SELECT count(*) FROM im.messages") + f.scalar(t, "SELECT count(*) FROM im.conversations"); n != 0 {
			t.Fatalf("留下了 %d 列", n)
		}
	})
	t.Run("blocked with an open order goes through", func(t *testing.T) {
		f := setup(t)
		f.stores.block = true
		f.orders.open = true
		f.say(t, f.storeParty(t, f.s1), b1.UUID(), "about your order")
	})
}

func TestPreviewIsDerivedFromTheLastMessage(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.say(t, f.buyerParty(b1.UUID()), f.s1, "first")
	last := f.say(t, f.buyerParty(b1.UUID()), f.s1, "秘密內容")
	p := f.buyerParty(b1.UUID())
	preview := func() im.Preview {
		page, err := f.m.ListConversations(ctx, p, nil, 10)
		if err != nil || len(page.Items) != 1 {
			t.Fatalf("%+v %v", page, err)
		}
		return page.Items[0].Preview
	}
	if pv := preview(); pv.Text == nil || *pv.Text != "秘密內容" || pv.SenderKind != im.PartyBuyer {
		t.Fatalf("可見的預覽：%+v", pv)
	}
	measure, err := f.hide(ctx, last.ID)
	if err != nil {
		t.Fatal(err)
	}
	var active *apperr.Error
	if _, err := f.hide(ctx, last.ID); !errors.As(err, &active) || active.Reason != apperr.ReasonContentTakedownActive {
		t.Fatalf("已下架的訊息不能再下架：%v", err)
	}
	if pv := preview(); !pv.Hidden || pv.Text != nil {
		t.Fatalf("隱藏後的預覽洩漏內容：%+v", pv)
	}
	msgs, err := f.m.ListMessages(ctx, f.conversation(t, b1, f.s1), p, 0, 10)
	if err != nil || !msgs.Items[0].Hidden || msgs.Items[0].Text != nil {
		t.Fatalf("隱藏的訊息要回墓碑：%+v %v", msgs, err)
	}
	if err := f.release(ctx, measure, last.ID); err != nil {
		t.Fatal(err)
	}
	if pv := preview(); pv.Hidden || pv.Text == nil {
		t.Fatalf("還原後的預覽：%+v", pv)
	}
	f.buyerDeleted(t, b1)
	if err := f.m.ErasePartyMessages(ctx, im.PartyBuyer, b1.UUID()); err != nil {
		t.Fatal(err)
	}
	p = f.storeParty(t, f.s1)
	if pv := preview(); !pv.Erased || pv.Text != nil {
		t.Fatalf("抹除後的預覽：%+v", pv)
	}
}

func (f *fixture) buyerDeleted(t *testing.T, buyerID ids.BuyerID) {
	t.Helper()
	ctx := context.Background()
	if err := f.buyers.owner.CloseForDeletion(ctx, buyerID); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) buyerErasable(t *testing.T, buyerID ids.BuyerID) {
	t.Helper()
	ctx := context.Background()
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		return f.m.OnBuyerErasable(ctx, buyer.BuyerErasable{BuyerID: buyerID, OccurredAt: f.clock()})
	}); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) storeRetired(t *testing.T, storeID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	store, err := f.stores.owner.Store(ctx, storeID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sellerfixture.Close(ctx, f.db, f.stores.owner, store.AccountID); err != nil {
		t.Fatal(err)
	}
	f.advance(retention.Period(retention.StoreClosure) + time.Second)
	if _, err := f.stores.owner.PurgePII(ctx); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) erased(t *testing.T, kind string) (erased, kept int64) {
	t.Helper()
	return f.scalar(t, "SELECT count(*) FROM im.messages WHERE sender_kind = $1 AND erased_at IS NOT NULL", kind),
		f.scalar(t, "SELECT count(*) FROM im.messages WHERE sender_kind = $1 AND erased_at IS NULL AND content IS NOT NULL", kind)
}

func TestErasureIsPerIdentity(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.buyers.accounts[b1] = idfixture.Account(5000)
	f.stores.byID[f.s1] = activeStore(f.s1, idfixture.Account(5000))
	f.say(t, f.buyerParty(b1.UUID()), f.s2, "buyer identity message")
	f.say(t, f.storeParty(t, f.s1), b2.UUID(), "store identity message")
	f.say(t, f.buyerParty(b2.UUID()), f.s1, "other buyer")
	f.say(t, f.storeParty(t, f.s2), b1.UUID(), "other store")

	f.buyerDeleted(t, b1)
	if err := f.m.ErasePartyMessages(ctx, im.PartyBuyer, b1.UUID()); err != nil {
		t.Fatal(err)
	}
	if got := f.scalar(t, "SELECT count(*) FROM im.messages m JOIN im.conversations c ON c.id = m.conversation_id WHERE c.buyer_id = $1 AND m.sender_kind = 'BUYER' AND m.erased_at IS NOT NULL", b1); got != 1 {
		t.Fatalf("買家 11 寄的訊息要被抹除：%d", got)
	}
	if got := f.scalar(t, "SELECT count(*) FROM im.messages m JOIN im.conversations c ON c.id = m.conversation_id WHERE c.store_id = $1 AND m.sender_kind = 'STORE' AND m.erased_at IS NULL", f.s1); got != 1 {
		t.Fatalf("同一個帳號的店家身分寄的訊息要還在：%d", got)
	}
	if n := f.scalar(t, "SELECT count(*) FROM im.messages WHERE erased_at IS NOT NULL"); n != 1 {
		t.Fatalf("只該抹一則：%d", n)
	}

	f.storeRetired(t, f.s1)
	if err := f.m.ErasePartyMessages(ctx, im.PartyStore, f.s1); err != nil {
		t.Fatal(err)
	}
	if n := f.scalar(t, "SELECT count(*) FROM im.messages WHERE erased_at IS NOT NULL"); n != 2 {
		t.Fatalf("店家 22 退場後共抹 2 則：%d", n)
	}
	if got := f.scalar(t, "SELECT count(*) FROM im.messages WHERE content = 'other buyer' AND erased_at IS NULL"); got != 1 {
		t.Fatal("別的買家寄給該店的訊息要還在")
	}
	if got := f.scalar(t, "SELECT count(*) FROM im.messages WHERE content = 'other store' AND erased_at IS NULL"); got != 1 {
		t.Fatal("別的店寄給該買家的訊息要還在")
	}
}

func TestPartiesCannotSendOrReceiveAfterClosedOrRetired(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.say(t, f.buyerParty(b1.UUID()), f.s1, "hi")
	f.say(t, f.buyerParty(b2.UUID()), f.s2, "to the store that will retire")
	var relayID uuid.UUID
	if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT m.id FROM im.messages m JOIN im.conversations c ON c.id = m.conversation_id WHERE c.buyer_id = $1 AND m.sender_kind = 'BUYER'", b2).Scan(&relayID); err != nil {
		t.Fatal(err)
	}
	if r, err := f.m.MessageForRelay(ctx, relayID); err != nil || r.ReceiverInactive {
		t.Fatalf("退場之前收件人營運中：%+v %v", r, err)
	}

	f.buyerDeleted(t, b1)
	if _, err := f.m.Send(ctx, im.SendInput{RequestID: uuid.NewV4(), Sender: f.buyerParty(b1.UUID()), CounterpartID: f.s1, Type: im.TypeText, Text: "again"}); kindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("已關閉的寄件人：%v", err)
	}
	_, err := f.m.Send(ctx, im.SendInput{RequestID: uuid.NewV4(), Sender: f.storeParty(t, f.s1), CounterpartID: b1.UUID(), Type: im.TypeText, Text: "anyone there"})
	if kindOf(err) != apperr.KindFailedPrecondition || im.ReasonOf(err) != im.ReasonReceiverDeleted {
		t.Fatalf("寄給已關閉者：%v", err)
	}

	f.storeRetired(t, f.s2)
	_, err = f.m.Send(ctx, im.SendInput{RequestID: uuid.NewV4(), Sender: f.buyerParty(b2.UUID()), CounterpartID: f.s2, Type: im.TypeText, Text: "to retired"})
	if kindOf(err) != apperr.KindFailedPrecondition || im.ReasonOf(err) != im.ReasonReceiverDeleted {
		t.Fatalf("寄給已退場的店：%v", err)
	}
	_, err = f.m.Send(ctx, im.SendInput{RequestID: uuid.NewV4(), Sender: f.storeParty(t, f.s2), CounterpartID: b2.UUID(), Type: im.TypeText, Text: "from retired"})
	if kindOf(err) != apperr.KindFailedPrecondition || im.ReasonOf(err) == im.ReasonReceiverDeleted {
		t.Fatalf("已退場的寄件人要是寄件人已停用，不是 RECEIVER_DELETED：%v", err)
	}
	if got := f.scalar(t, "SELECT count(*) FROM im.messages"); got != 2 {
		t.Fatalf("被擋的送出留下了列：%d", got)
	}
	if r, err := f.m.MessageForRelay(ctx, relayID); err != nil || !r.ReceiverInactive {
		t.Fatalf("退場之後 relay 的 receiver_inactive 要為真：%+v %v", r, err)
	}
	r, err := f.m.MessageForRelay(ctx, mustMessageID(t, f, b1))
	if err != nil || r.ReceiverInactive {
		t.Fatalf("買家關閉時，買家寄出的訊息收件人是店家（營運中）：%+v %v", r, err)
	}
}

func mustMessageID(t *testing.T, f *fixture, buyerID ids.BuyerID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := f.db.Conn(context.Background()).QueryRow(context.Background(),
		"SELECT m.id FROM im.messages m JOIN im.conversations c ON c.id = m.conversation_id WHERE c.buyer_id = $1 AND m.sender_kind = 'BUYER'", buyerID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestPendingDeletionBuyerCanStillSend(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.say(t, f.buyerParty(b1.UUID()), f.s1, "before")
	if err := f.buyers.owner.BeginDeletion(ctx, b1); err != nil {
		t.Fatal(err)
	}
	f.say(t, f.buyerParty(b1.UUID()), f.s1, "buyer while pending")
	f.say(t, f.storeParty(t, f.s1), b1.UUID(), "store to pending buyer")
	if n := f.jobs.count("im.erase_party"); n != 0 {
		t.Fatalf("刪除申請不排抹除 job：%d", n)
	}
	if n := f.scalar(t, "SELECT count(*) FROM im.messages WHERE erased_at IS NOT NULL"); n != 0 {
		t.Fatalf("刪除申請不抹訊息：%d", n)
	}
	f.buyerDeleted(t, b1)
	if n := f.jobs.count("im.hide_buyer"); n != 1 || f.jobs.count("im.erase_party") != 0 {
		t.Fatalf("關閉之後只排隱藏 job：%d", n)
	}
	if _, err := f.m.Send(ctx, im.SendInput{RequestID: uuid.NewV4(), Sender: f.buyerParty(b1.UUID()), CounterpartID: f.s1, Type: im.TypeText, Text: "after"}); kindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("關閉之後被擋：%v", err)
	}
}

func TestSendCallsOrdersOutsideTheWriteTransaction(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.stores.block = true
	f.orders.open = true
	f.say(t, f.buyerParty(b1.UUID()), f.s1, "blocked but open order")
	f.orders.mu.Lock()
	defer f.orders.mu.Unlock()
	if f.orders.calls == 0 {
		t.Fatal("封鎖時 guard 要查訂單")
	}
	if f.orders.inTx {
		t.Fatal("Orders 在寫入 transaction 內被呼叫")
	}
}

func TestAStoreOpensAConversationOnlyWithABuyerWhoPaidIt(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.orders.paid = false
	first := im.SendInput{RequestID: uuid.NewV4(), Sender: f.storeParty(t, f.s1), CounterpartID: b1.UUID(), Type: im.TypeText, Text: "hello"}
	if _, err := f.m.Send(ctx, first); kindOf(err) != apperr.KindNotFound {
		t.Fatalf("沒有付款訂單：%v", err)
	}
	if n := f.scalar(t, `SELECT count(*) FROM im.conversations`); n != 0 {
		t.Fatalf("conversations = %d, want 0", n)
	}

	f.orders.paid = true
	opened, err := f.m.Send(ctx, first)
	if err != nil {
		t.Fatalf("付過款：%v", err)
	}

	f.orders.paid = false
	again, err := f.m.Send(ctx, first)
	if err != nil || again.ID != opened.ID {
		t.Fatalf("重送 = %v, %v, want %v", again.ID, err, opened.ID)
	}
	f.say(t, f.storeParty(t, f.s1), b1.UUID(), "follow up")

	f.orders.mu.Lock()
	defer f.orders.mu.Unlock()
	if f.orders.paidCalls != 2 {
		t.Fatalf("paidCalls = %d, want 2", f.orders.paidCalls)
	}
	if f.orders.inTx {
		t.Fatal("Orders 在寫入 transaction 內被呼叫")
	}
}

func TestSubscriberEnqueuesTheHideThenTheEraseJob(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.say(t, f.buyerParty(b1.UUID()), f.s1, "hi")
	f.buyerDeleted(t, b1)
	if n := f.jobs.count("im.hide_buyer"); n != 1 || f.jobs.count("im.erase_party") != 0 {
		t.Fatalf("停用只排隱藏 job %d 個", n)
	}
	f.buyerErasable(t, b1)
	if n := f.jobs.count("im.erase_party"); n != 1 {
		t.Fatalf("抹除 job %d 個", n)
	}
	if n := f.scalar(t, "SELECT count(*) FROM pg_tables WHERE schemaname = 'im' AND tablename = 'inactive_parties'"); n != 0 {
		t.Fatalf("複本表已刪除：%d", n)
	}
}

func TestEraseJobBatchesAndIsRerunnable(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.say(t, f.buyerParty(b1.UUID()), f.s1, "seed")
	conv := f.conversation(t, b1, f.s1)
	f.exec(t, `INSERT INTO im.messages (id, conversation_id, seq, sender_kind, message_type, content, created_at, request_id)
		SELECT uuidv7(), $1, 1 + g, 'BUYER', 'TEXT', 'bulk ' || g, now(), gen_random_uuid() FROM generate_series(1, 450) AS g`, conv)
	f.exec(t, `INSERT INTO im.messages (id, conversation_id, seq, sender_kind, message_type, content, created_at, request_id)
		SELECT uuidv7(), $1, 451 + g, 'STORE', 'TEXT', 'store ' || g, now(), gen_random_uuid() FROM generate_series(1, 10) AS g`, conv)
	f.exec(t, "UPDATE im.conversations SET last_seq = 461, buyer_last_read_seq = 461")
	f.buyerDeleted(t, b1)
	if err := f.m.ErasePartyMessages(ctx, im.PartyBuyer, b1.UUID()); err != nil {
		t.Fatal(err)
	}
	erased, kept := f.erased(t, "BUYER")
	if erased != 451 || kept != 0 {
		t.Fatalf("買家的訊息抹除 %d、仍有內容 %d", erased, kept)
	}
	if e, k := f.erased(t, "STORE"); e != 0 || k != 10 {
		t.Fatalf("店家的訊息不該被動：抹除 %d、仍有內容 %d", e, k)
	}
	if n := f.scalar(t, "SELECT count(*) FROM im.messages"); n != 461 {
		t.Fatalf("列要保留：%d", n)
	}
	firstRun := f.scalar(t, "SELECT extract(epoch FROM max(erased_at))::bigint FROM im.messages")
	if err := f.m.ErasePartyMessages(ctx, im.PartyBuyer, b1.UUID()); err != nil {
		t.Fatal(err)
	}
	if again := f.scalar(t, "SELECT extract(epoch FROM max(erased_at))::bigint FROM im.messages"); again != firstRun {
		t.Fatalf("重跑改了已抹除的列：%d -> %d", firstRun, again)
	}
	if err := f.m.ErasePartyMessages(ctx, "ROBOT", idfixture.Store(1)); err == nil {
		t.Fatal("不認得的身分要回錯誤")
	}
}

func TestSweepRequeuesDroppedEraseJobs(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.say(t, f.buyerParty(b1.UUID()), f.s1, "hi")
	f.buyerDeleted(t, b1)
	f.jobs.reset()
	if n, err := f.m.SweepErase(ctx); err != nil || n != 0 {
		t.Fatalf("只停用、還不可清除的買家不補排：n=%d err=%v", n, err)
	}
	f.exec(t, "UPDATE buyer.buyers SET status = 'CLOSED', deleted_at = now(), erasable_at = now() WHERE buyer_id = $1", b1)
	n, err := f.m.SweepErase(ctx)
	if err != nil || n != 1 || f.jobs.count("im.erase_party") != 1 {
		t.Fatalf("補排 n=%d jobs=%d err=%v", n, f.jobs.count("im.erase_party"), err)
	}
	if err := f.m.ErasePartyMessages(ctx, im.PartyBuyer, b1.UUID()); err != nil {
		t.Fatal(err)
	}
	f.jobs.reset()
	if n, err := f.m.SweepErase(ctx); err != nil || n != 0 || f.jobs.count("im.erase_party") != 0 {
		t.Fatalf("抹完不再補排：n=%d err=%v", n, err)
	}
}

func TestSweepReachesPartiesBeyondOneBatch(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	const parties = 230
	last := 1000 + parties - 1
	f.exec(t, `INSERT INTO buyer.buyers (buyer_id, account_id, status, display_name, created_at, updated_at, deleted_at, erasable_at)
		SELECT ('00000000-0000-7000-800b-' || lpad(to_hex(g), 12, '0'))::uuid, ('00000000-0000-7000-800a-' || lpad(to_hex(1000000 + g), 12, '0'))::uuid, 'CLOSED', 'b', now(), now(), now(), now() FROM generate_series(1000, $1::int) AS g`, last)
	f.exec(t, `INSERT INTO im.conversations (id, buyer_id, store_id, last_seq, last_message_at, created_at)
		SELECT gen_random_uuid(), ('00000000-0000-7000-800b-' || lpad(to_hex(g), 12, '0'))::uuid, $2, 1, now(), now() FROM generate_series(1000, $1::int) AS g`, last, f.s1)
	f.exec(t, `INSERT INTO im.messages (id, conversation_id, seq, sender_kind, message_type, content, created_at, request_id)
		SELECT gen_random_uuid(), c.id, 1, 'BUYER', 'TEXT', 'x', now(), gen_random_uuid() FROM im.conversations AS c`)
	seen := func() map[uuid.UUID]int {
		f.jobs.mu.Lock()
		defer f.jobs.mu.Unlock()
		out := map[uuid.UUID]int{}
		for _, a := range f.jobs.args {
			var v struct {
				PartyID uuid.UUID `json:"party_id"`
			}
			b, _ := json.Marshal(a)
			if err := json.Unmarshal(b, &v); err != nil {
				t.Fatal(err)
			}
			out[v.PartyID]++
		}
		return out
	}
	f.jobs.reset()
	n, err := f.m.SweepErase(ctx)
	if err != nil || n != parties {
		t.Fatalf("掃到 %d 個身分 err=%v，預期 %d", n, err, parties)
	}
	got := seen()
	if len(got) != parties || got[idfixture.Buyer(int64(last)).UUID()] != 1 || got[idfixture.Buyer(1000).UUID()] != 1 {
		t.Fatalf("補排了 %d 個不同的身分，最後一個 %d 次、第一個 %d 次", len(got), got[idfixture.Buyer(int64(last)).UUID()], got[idfixture.Buyer(1000).UUID()])
	}
}

func TestImageMessageConfirmsTheAssetAndEraseMarksItDeleted(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	token, asset := f.stage(t, idfixture.Account(idfixture.Number(idfixture.Offset(b1.UUID(), int64(1000)))))
	m, err := f.m.Send(ctx, im.SendInput{RequestID: uuid.NewV4(), Sender: f.buyerParty(b1.UUID()), CounterpartID: f.s1, Type: im.TypeImage, StagedToken: token})
	if err != nil || m.Image == nil || m.Image.AssetID != asset {
		t.Fatalf("%+v %v", m, err)
	}
	if got := f.assetState(t, asset); got != "ACTIVE" {
		t.Fatalf("送出後資產 state=%s，預期 ACTIVE", got)
	}
	f.buyerDeleted(t, b1)
	if err := f.m.ErasePartyMessages(ctx, im.PartyBuyer, b1.UUID()); err != nil {
		t.Fatal(err)
	}
	if got := f.assetState(t, asset); got != "DELETING" {
		t.Fatalf("抹除後資產 state=%s，預期 DELETING", got)
	}
	if n := f.scalar(t, "SELECT count(*) FROM im.messages WHERE image_asset_id IS NOT NULL"); n != 0 {
		t.Fatalf("抹除後圖片欄位要清空：%d", n)
	}
}

func TestRolledBackImageSendLeavesTheAssetStaged(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	token, asset := f.stage(t, idfixture.Account(idfixture.Number(idfixture.Offset(b1.UUID(), int64(1000)))))
	fail := true
	events.Subscribe(f.bus, func(context.Context, im.MessageSent) error {
		if fail {
			return errors.New("boom")
		}
		return nil
	})
	in := im.SendInput{RequestID: uuid.NewV4(), Sender: f.buyerParty(b1.UUID()), CounterpartID: f.s1, Type: im.TypeImage, StagedToken: token}
	if _, err := f.m.Send(ctx, in); err == nil {
		t.Fatal("訂閱者失敗應讓送出回滾")
	}
	if got := f.assetState(t, asset); got != "STAGED" {
		t.Fatalf("回滾後資產 state=%s，預期 STAGED", got)
	}
	if n := f.scalar(t, "SELECT count(*) FROM im.messages"); n != 0 {
		t.Fatalf("回滾後不得有訊息：%d", n)
	}
	fail = false
	if _, err := f.m.Send(ctx, in); err != nil {
		t.Fatalf("回滾後同一個 token 重送應成功：%v", err)
	}
}

func TestImageSendRefusesATokenStagedByAnotherAccount(t *testing.T) {
	t.Parallel()
	f := setup(t)
	token, asset := f.stage(t, idfixture.Account(idfixture.Number(idfixture.Offset(b2.UUID(), int64(1000)))))
	if _, err := f.m.Send(context.Background(), im.SendInput{RequestID: uuid.NewV4(), Sender: f.buyerParty(b1.UUID()), CounterpartID: f.s1, Type: im.TypeImage, StagedToken: token}); err == nil {
		t.Fatal("別的帳號的 token 應被拒絕")
	}
	if got := f.assetState(t, asset); got != "STAGED" {
		t.Fatalf("state=%s，預期 STAGED", got)
	}
}

func (f *fixture) waitLockWaiter(t *testing.T, done <-chan error) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for f.scalar(t, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'") == 0 {
		select {
		case err := <-done:
			t.Fatalf("應該等在守門鎖上，卻已回傳：%v", err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("沒有等在守門鎖上")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestReleasingAnotherMeasureLeavesTheMessageHidden(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.say(t, f.buyerParty(b1.UUID()), f.s1, "first")
	last := f.say(t, f.buyerParty(b1.UUID()), f.s1, "內容")
	measure, err := f.hide(ctx, last.ID)
	if err != nil {
		t.Fatal(err)
	}
	hidden := func() bool {
		msgs, err := f.m.ListMessages(ctx, f.conversation(t, b1, f.s1), f.buyerParty(b1.UUID()), 0, 10)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range msgs.Items {
			if m.Seq == last.Seq {
				return m.Hidden
			}
		}
		t.Fatal("找不到訊息")
		return false
	}
	if err := f.release(ctx, uuid.NewV7(), last.ID); err != nil || !hidden() {
		t.Fatalf("解除別的措施時隱藏仍在：%v", err)
	}
	if err := f.release(ctx, measure, last.ID); err != nil || hidden() {
		t.Fatalf("解除自己的措施後可見：%v", err)
	}
}

func TestABuyerTakedownRefusesAStoreMessage(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.say(t, f.buyerParty(b1.UUID()), f.s1, "first")
	reply := f.say(t, f.storeParty(t, f.s1), b1.UUID(), "店家回覆")
	var refused *im.TakedownContentError
	if _, err := f.hide(ctx, reply.ID); !errors.As(err, &refused) {
		t.Fatalf("買家處分不得下架店家的訊息：%v", err)
	}
	if n := f.scalar(t, "SELECT count(*) FROM im.content_takedowns"); n != 0 {
		t.Fatalf("content_takedowns = %d", n)
	}
}

func TestMessageForReportReturnsTombstonesForHiddenContext(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	buyerSide := f.buyerParty(b1.UUID())
	visibleText := f.say(t, buyerSide, f.s1, "可見的文字")
	hiddenText := f.say(t, buyerSide, f.s1, "被隱藏的文字")
	hidToken, _ := f.stage(t, idfixture.Account(idfixture.Number(idfixture.Offset(b1.UUID(), int64(1000)))))
	hiddenImage, err := f.m.Send(ctx, im.SendInput{RequestID: uuid.NewV4(), Sender: buyerSide, CounterpartID: f.s1, Type: im.TypeImage, StagedToken: hidToken})
	if err != nil {
		t.Fatal(err)
	}
	visToken, visAsset := f.stage(t, idfixture.Account(idfixture.Number(idfixture.Offset(b1.UUID(), int64(1000)))))
	visibleImage, err := f.m.Send(ctx, im.SendInput{RequestID: uuid.NewV4(), Sender: buyerSide, CounterpartID: f.s1, Type: im.TypeImage, StagedToken: visToken})
	if err != nil {
		t.Fatal(err)
	}
	target := f.say(t, buyerSide, f.s1, "被檢舉的訊息")
	for _, id := range []uuid.UUID{hiddenText.ID, hiddenImage.ID} {
		if _, err := f.hide(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	got, err := f.m.MessageForReport(ctx, target.ID, f.storeParty(t, f.s1), 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Context) != 4 {
		t.Fatalf("前後文應有 4 則：%+v", got.Context)
	}
	byID := map[uuid.UUID]im.ReportedChatMessage{}
	for _, c := range got.Context {
		byID[c.ID] = c
	}
	for _, id := range []uuid.UUID{hiddenText.ID, hiddenImage.ID} {
		c := byID[id]
		if !c.Hidden || c.Erased || c.Text != "" || c.AssetID != "" {
			t.Fatalf("已隱藏的前後文要是墓碑（只帶旗標）：%+v", c)
		}
	}
	if c := byID[visibleText.ID]; c.Hidden || c.Erased || c.Text != "可見的文字" || c.AssetID != "" {
		t.Fatalf("未隱藏的文字要帶內容：%+v", c)
	}
	if c := byID[visibleImage.ID]; c.Hidden || c.Erased || c.Text != "" || c.AssetID != visAsset.String() {
		t.Fatalf("未隱藏的圖片要帶 AssetID：%+v", c)
	}
}

func TestStoreConversationByBuyerIsScopedToTheCallersStore(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.say(t, f.buyerParty(b1.UUID()), f.s1, "hi")
	f.say(t, f.buyerParty(b2.UUID()), f.s2, "other store")

	c, err := f.m.StoreConversationByBuyer(ctx, f.storeParty(t, f.s1), b1)
	if err != nil {
		t.Fatal(err)
	}
	if c.ID != f.conversation(t, b1, f.s1) || c.BuyerID != b1 || c.StoreID != f.s1 || c.Unread != 1 || c.LastSeq != 1 {
		t.Fatalf("對話：%+v", c)
	}
	page, err := f.m.ListConversations(ctx, f.storeParty(t, f.s1), nil, 10)
	if err != nil || len(page.Items) != 1 || !reflect.DeepEqual(page.Items[0], c) {
		t.Fatalf("與列表同形：%+v %v", page, err)
	}
	for name, call := range map[string]func() error{
		"別家店的買家": func() error { _, err := f.m.StoreConversationByBuyer(ctx, f.storeParty(t, f.s1), b2); return err },
		"不存在的買家": func() error {
			_, err := f.m.StoreConversationByBuyer(ctx, f.storeParty(t, f.s1), idfixture.Buyer(999))
			return err
		},
		"買家方": func() error { _, err := f.m.StoreConversationByBuyer(ctx, f.buyerParty(b1.UUID()), b1); return err },
	} {
		if err := call(); kindOf(err) != apperr.KindNotFound {
			t.Errorf("%s：%v", name, err)
		}
	}
}
