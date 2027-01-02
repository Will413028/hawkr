package write

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/textfilter"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var (
	buyerID   = idfixture.Buyer(11)
	storeID   = idfixture.Store(22)
	buyerAcct = idfixture.Account(1001)
	storeAcct = idfixture.Account(2001)
)

type fakeBuyers struct {
	blocking    bool
	blockingErr error
	profileErr  error
	accountErr  error
	account     ids.AccountID
}

func (f *fakeBuyers) AccountIDByBuyerID(context.Context, ids.BuyerID) (ids.AccountID, error) {
	return f.account, f.accountErr
}

func (f *fakeBuyers) ProfileByBuyerID(context.Context, ids.BuyerID) (buyer.Profile, error) {
	return buyer.Profile{}, f.profileErr
}

func (f *fakeBuyers) RequireNotClosed(context.Context, ids.BuyerID) error { return nil }

func (f *fakeBuyers) RequireUnrestricted(context.Context, ids.BuyerID) error { return nil }

func (f *fakeBuyers) IsBlockingStore(context.Context, ids.BuyerID, ids.StoreID) (bool, error) {
	return f.blocking, f.blockingErr
}

type fakeStores struct {
	store       seller.Store
	err         error
	blocks      bool
	blocksErr   error
	storeCalled int
	blocksCalls int
}

func (f *fakeStores) Store(context.Context, ids.StoreID) (seller.Store, error) {
	f.storeCalled++
	return f.store, f.err
}

func (f *fakeStores) RequireNotRetired(context.Context, ids.StoreID) error { return nil }

func (f *fakeStores) StoreBlocksBuyer(context.Context, ids.StoreID, ids.BuyerID) (bool, error) {
	f.blocksCalls++
	return f.blocks, f.blocksErr
}

func (f *fakeStores) StoresBlockingBuyer(context.Context, ids.BuyerID, []ids.StoreID) (map[ids.StoreID]bool, error) {
	return map[ids.StoreID]bool{}, nil
}

func (f *fakeStores) BuyersBlockedByStore(context.Context, ids.StoreID, []ids.BuyerID) (map[ids.BuyerID]bool, error) {
	return map[ids.BuyerID]bool{}, nil
}

type fakeOrders struct {
	open      bool
	err       error
	calls     int
	paid      bool
	paidErr   error
	paidCalls int
}

func (o *fakeOrders) PaidOrderBetween(context.Context, ids.BuyerID, ids.StoreID) (bool, error) {
	o.paidCalls++
	return o.paid, o.paidErr
}

func (o *fakeOrders) OpenOrderBetween(context.Context, ids.BuyerID, ids.StoreID) (bool, error) {
	o.calls++
	return o.open, o.err
}

type fixture struct {
	s       *Service
	buyers  *fakeBuyers
	stores  *fakeStores
	orders  *fakeOrders
	gone    map[string]bool
	goneErr error

	hasConversation bool
	conversationErr error
}

func activeStore() seller.Store {
	return seller.Store{
		StoreID: storeID, AccountID: storeAcct, Status: seller.Active,
		Sanctions: seller.NoSanctions(), Conditions: seller.Conditions{Derived: true, Active: true, NotClosing: true},
	}
}

func newFixture() *fixture {
	f := &fixture{
		buyers: &fakeBuyers{account: buyerAcct}, stores: &fakeStores{store: activeStore()}, orders: &fakeOrders{paid: true},
		gone: map[string]bool{},
	}
	f.s = New(Deps{Logger: slog.New(slog.DiscardHandler), Buyers: f.buyers, Stores: f.stores, Orders: f.orders, Now: time.Now, NewID: uuid.New})
	f.s.inactive = func(_ context.Context, kind model.PartyKind, id uuid.UUID) (bool, error) {
		return f.gone[string(kind)+":"+id.String()], f.goneErr
	}
	f.s.conversationExists = func(context.Context, ids.BuyerID, ids.StoreID) (bool, error) {
		return f.hasConversation, f.conversationErr
	}
	return f
}

func (f *fixture) sender(kind model.PartyKind) model.Party {
	if kind == model.PartyBuyer {
		return model.Party{Kind: model.PartyBuyer, BuyerID: buyerID}
	}
	st := f.stores.store
	return model.Party{Kind: model.PartyStore, Store: &st}
}

func (f *fixture) input(kind model.PartyKind) model.SendInput {
	in := model.SendInput{Sender: f.sender(kind), Type: model.TypeText, Text: "你好", RequestID: uuid.NewV4()}
	if kind == model.PartyBuyer {
		in.Counterpart = model.StoreRef(storeID)
	} else {
		in.Counterpart = model.BuyerRef(buyerID)
	}
	return in
}

func (f *fixture) check(kind model.PartyKind, mutate func(*model.SendInput)) error {
	in := f.input(kind)
	if mutate != nil {
		mutate(&in)
	}
	body, err := f.s.checkInput("zh-TW", &in)
	if err != nil {
		return err
	}
	t, _, err := f.s.resolve(context.Background(), "zh-TW", in)
	if err != nil {
		return err
	}
	return f.s.guard(context.Background(), "zh-TW", in.Sender, t, body)
}

var kinds = []model.PartyKind{model.PartyBuyer, model.PartyStore}

func wantKind(t *testing.T, err error, kind apperr.Kind, reason model.Reason) {
	t.Helper()
	if err == nil {
		t.Fatalf("要回 %v/%q，實際成功", kind, reason)
	}
	if got := apperr.KindOf(err); got != kind || model.ReasonOf(err) != reason {
		t.Fatalf("got %v/%q（%v），want %v/%q", got, model.ReasonOf(err), err, kind, reason)
	}
}

func TestBlockGuardTable(t *testing.T) {
	type block struct {
		name          string
		buyerBlocks   bool
		storeBlocks   bool
		wantOrderCall bool
	}
	blocks := []block{{"none", false, false, false}, {"buyer blocks store", true, false, true}, {"store blocks buyer", false, true, true}}
	type open struct {
		name string
		open bool
		err  error
	}
	opens := []open{{"no open order", false, nil}, {"open order", true, nil}, {"lookup fails", false, errors.New("boom")}}
	for _, kind := range kinds {
		for _, b := range blocks {
			for _, o := range opens {
				t.Run(string(kind)+"/"+b.name+"/"+o.name, func(t *testing.T) {
					f := newFixture()
					f.buyers.blocking, f.stores.blocks = b.buyerBlocks, b.storeBlocks
					f.orders.open, f.orders.err = o.open, o.err
					err := f.check(kind, nil)
					switch {
					case !b.buyerBlocks && !b.storeBlocks:
						if err != nil || f.orders.calls != 0 {
							t.Fatalf("無封鎖：err=%v，Orders 被查 %d 次（不該查）", err, f.orders.calls)
						}
					case o.err != nil:
						wantKind(t, err, apperr.KindUnavailable, "")
					case o.open:
						if err != nil {
							t.Fatalf("有進行中的訂單要放行：%v", err)
						}
					default:
						wantKind(t, err, apperr.KindFailedPrecondition, model.ReasonChatBlocked)
					}
					if b.wantOrderCall && f.orders.calls != 1 {
						t.Fatalf("Orders 被查 %d 次，預期 1 次", f.orders.calls)
					}
				})
			}
		}
	}
}

func TestBlockLookupErrorsAreUnavailableNotAllowed(t *testing.T) {
	for _, kind := range kinds {
		f := newFixture()
		f.buyers.blockingErr = errors.New("boom")
		wantKind(t, f.check(kind, nil), apperr.KindUnavailable, "")
		f = newFixture()
		f.stores.blocksErr = errors.New("boom")
		wantKind(t, f.check(kind, nil), apperr.KindUnavailable, "")
	}
}

func TestSuspensionGuard(t *testing.T) {
	suspend := func(f *fixture) {
		f.stores.store.Sanctions = seller.SanctionedBy(seller.EffectiveRestriction{})
	}
	t.Run("store suspended, no open order", func(t *testing.T) {
		f := newFixture()
		suspend(f)
		wantKind(t, f.check(model.PartyStore, nil), apperr.KindPermissionDenied, model.ReasonSellerSuspended)
	})
	t.Run("store suspended, open order", func(t *testing.T) {
		f := newFixture()
		suspend(f)
		f.orders.open = true
		if err := f.check(model.PartyStore, nil); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("store suspended, lookup fails", func(t *testing.T) {
		f := newFixture()
		suspend(f)
		f.orders.err = errors.New("boom")
		wantKind(t, f.check(model.PartyStore, nil), apperr.KindUnavailable, "")
	})
	t.Run("buyer to suspended store", func(t *testing.T) {
		f := newFixture()
		suspend(f)
		if err := f.check(model.PartyBuyer, nil); err != nil || f.orders.calls != 0 {
			t.Fatalf("err=%v orders=%d", err, f.orders.calls)
		}
	})
	t.Run("not suspended never asks orders", func(t *testing.T) {
		f := newFixture()
		if err := f.check(model.PartyStore, nil); err != nil || f.orders.calls != 0 {
			t.Fatalf("err=%v orders=%d", err, f.orders.calls)
		}
	})
	t.Run("suspension and block share one lookup", func(t *testing.T) {
		f := newFixture()
		suspend(f)
		f.stores.blocks = true
		f.orders.open = true
		if err := f.check(model.PartyStore, nil); err != nil || f.orders.calls != 1 {
			t.Fatalf("err=%v orders=%d", err, f.orders.calls)
		}
	})
}

func TestClosedGuard(t *testing.T) {
	status := func(s seller.Status) func(*fixture) {
		return func(f *fixture) {
			f.stores.store.Status = s
			f.stores.store.Conditions = seller.Conditions{Derived: true, Active: s != seller.Closed, NotClosing: s != seller.Closing}
		}
	}
	cases := []struct {
		name     string
		mut      func(*fixture)
		wantPass bool
	}{
		{"active", status(seller.Active), true},
		{"pending deletion", status(seller.Closing), true},
		{"closed", status(seller.Closed), false},
	}
	for _, kind := range kinds {
		for _, tc := range cases {
			t.Run(string(kind)+"/"+tc.name, func(t *testing.T) {
				f := newFixture()
				tc.mut(f)
				err := f.check(kind, nil)
				if tc.wantPass {
					if err != nil {
						t.Fatal(err)
					}
					return
				}
				wantKind(t, err, apperr.KindFailedPrecondition, model.ReasonStoreClosed)
			})
		}
	}
	t.Run("conditions not derived fails closed", func(t *testing.T) {
		f := newFixture()
		f.stores.store.Conditions = seller.Conditions{}
		wantKind(t, f.check(model.PartyBuyer, nil), apperr.KindUnavailable, "")
	})
}

func TestStoreMayStartAConversation(t *testing.T) {
	f := newFixture()
	if err := f.check(model.PartyStore, nil); err != nil {
		t.Fatal(err)
	}
}

func TestReceiverDeletedGuard(t *testing.T) {
	f := newFixture()
	f.gone["STORE:"+idfixture.Store(22).String()] = true
	wantKind(t, f.check(model.PartyBuyer, nil), apperr.KindFailedPrecondition, model.ReasonReceiverDeleted)
	f = newFixture()
	f.gone["BUYER:"+idfixture.Buyer(11).String()] = true
	wantKind(t, f.check(model.PartyStore, nil), apperr.KindFailedPrecondition, model.ReasonReceiverDeleted)
	f = newFixture()
	f.gone["BUYER:"+idfixture.Buyer(11).String()] = true
	if err := f.check(model.PartyBuyer, nil); err != nil {
		t.Fatal(err)
	}
	f = newFixture()
	f.goneErr = errors.New("boom")
	if err := f.check(model.PartyBuyer, nil); err == nil {
		t.Fatal("查詢失敗不能放行")
	}
}

func TestModerationGuardOnlyChecksText(t *testing.T) {
	f := newFixture()
	err := f.check(model.PartyBuyer, func(in *model.SendInput) { in.Text = "x" + textfilter.Words[0] + "y" })
	wantKind(t, err, apperr.KindInvalidInput, model.ReasonModerationRejected)
}

func TestSelfMessageIsRejected(t *testing.T) {
	for _, kind := range kinds {
		f := newFixture()
		f.buyers.account = storeAcct
		wantKind(t, f.check(kind, nil), apperr.KindInvalidInput, model.ReasonSelfMessageNotAllowed)
	}
}

func TestCounterpartLookups(t *testing.T) {
	f := newFixture()
	f.stores.err = apperr.DeveloperOnly(apperr.KindNotFound, "no store")
	wantKind(t, f.check(model.PartyBuyer, nil), apperr.KindNotFound, "")
	f = newFixture()
	f.stores.err = errors.New("boom")
	wantKind(t, f.check(model.PartyBuyer, nil), apperr.KindUnavailable, "")
	f = newFixture()
	f.buyers.profileErr = apperr.DeveloperOnly(apperr.KindNotFound, "no buyer")
	wantKind(t, f.check(model.PartyStore, nil), apperr.KindNotFound, "")
	f = newFixture()
	f.buyers.profileErr = errors.New("boom")
	wantKind(t, f.check(model.PartyStore, nil), apperr.KindUnavailable, "")
	f = newFixture()
	f.buyers.accountErr = errors.New("boom")
	wantKind(t, f.check(model.PartyBuyer, nil), apperr.KindUnavailable, "")
}

func strangerFixture() *fixture {
	f := newFixture()
	f.orders.paid = false
	return f
}

func TestStoreCannotTellAStrangerFromAMissingBuyer(t *testing.T) {
	missing := newFixture()
	missing.buyers.profileErr = apperr.DeveloperOnly(apperr.KindNotFound, "no buyer")
	want := missing.check(model.PartyStore, nil)
	wantKind(t, want, apperr.KindNotFound, "")

	for name, arrange := range map[string]func(*fixture){
		"plain":          func(*fixture) {},
		"blocking buyer": func(f *fixture) { f.buyers.blocking = true },
		"blocking store": func(f *fixture) { f.stores.blocks = true },
		"suspended store": func(f *fixture) {
			f.stores.store.Sanctions = seller.SanctionedBy(seller.EffectiveRestriction{})
		},
		"gone buyer": func(f *fixture) { f.gone[string(model.PartyBuyer)+":"+buyerID.String()] = true },
	} {
		t.Run(name, func(t *testing.T) {
			f := strangerFixture()
			arrange(f)
			got := f.check(model.PartyStore, nil)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("err = %#v, want the same as a missing buyer %#v", got, want)
			}
		})
	}
}

func TestStoreNeedsAPaidOrderOrAConversation(t *testing.T) {
	f := newFixture()
	if err := f.check(model.PartyStore, nil); err != nil || f.orders.paidCalls != 1 {
		t.Fatalf("paid order: err = %v, calls = %d", err, f.orders.paidCalls)
	}

	f = strangerFixture()
	f.hasConversation = true
	if err := f.check(model.PartyStore, nil); err != nil || f.orders.paidCalls != 0 {
		t.Fatalf("existing conversation: err = %v, calls = %d", err, f.orders.paidCalls)
	}

	f = strangerFixture()
	if err := f.check(model.PartyBuyer, nil); err != nil || f.orders.paidCalls != 0 {
		t.Fatalf("buyer to store: err = %v, calls = %d", err, f.orders.paidCalls)
	}

	f = strangerFixture()
	f.buyers.account = storeAcct
	wantKind(t, f.check(model.PartyStore, nil), apperr.KindInvalidInput, model.ReasonSelfMessageNotAllowed)

	f = newFixture()
	f.orders.paidErr = errors.New("boom")
	wantKind(t, f.check(model.PartyStore, nil), apperr.KindUnavailable, "")

	f = newFixture()
	f.conversationErr = errors.New("boom")
	if err := f.check(model.PartyStore, nil); !errors.Is(err, f.conversationErr) {
		t.Fatalf("conversation lookup failure: err = %v", err)
	}
}

func TestInputValidation(t *testing.T) {
	f := newFixture()
	for name, mut := range map[string]func(*model.SendInput){
		"unknown type":   func(in *model.SendInput) { in.Type = "CARD" },
		"empty type":     func(in *model.SendInput) { in.Type = "" },
		"lowercase type": func(in *model.SendInput) { in.Type = "text" },
		"blank text":     func(in *model.SendInput) { in.Text = " \n\t" },
		"too long":       func(in *model.SendInput) { in.Text = strings.Repeat("字", model.MaxTextRunes+1) },
		"invalid utf8":   func(in *model.SendInput) { in.Text = "a\xffb" },
		"nul byte":       func(in *model.SendInput) { in.Text = "a\x00b" },
		"image no token": func(in *model.SendInput) { in.Type, in.Text, in.StagedToken = model.TypeImage, "", "  " },
		"no counterpart": func(in *model.SendInput) { in.Counterpart = model.PartyRef{} },
	} {
		t.Run(name, func(t *testing.T) {
			wantKind(t, f.check(model.PartyBuyer, mut), apperr.KindInvalidInput, "")
		})
	}
	if err := f.check(model.PartyBuyer, func(in *model.SendInput) { in.Text = "  " + strings.Repeat("字", model.MaxTextRunes) + "\n" }); err != nil {
		t.Fatalf("4096 個字要通過：%v", err)
	}
	in := f.input(model.PartyBuyer)
	in.Sender = model.Party{Kind: model.PartyStore}
	if _, err := f.s.checkInput("zh-TW", &in); err == nil || apperr.KindOf(err) == apperr.KindInvalidInput {
		t.Fatalf("store 沒有 Store：%v", err)
	}
	in.Sender = model.Party{}
	if _, err := f.s.checkInput("zh-TW", &in); err == nil {
		t.Fatal("空的寄件人要回錯誤")
	}
}

func TestCheckInputRequestID(t *testing.T) {
	v7 := uuid.NewV7()
	badVariant := uuid.NewV4()
	badVariant[8] = 0x00
	cases := []struct {
		name string
		id   uuid.UUID
		ok   bool
	}{
		{"v4", uuid.NewV4(), true},
		{"零值", uuid.UUID{}, false},
		{"v7", v7, false},
		{"variant 不是 RFC 9562", badVariant, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture()
			in := f.input(model.PartyBuyer)
			in.RequestID = c.id
			_, err := f.s.checkInput("zh-TW", &in)
			if c.ok {
				if err != nil {
					t.Fatalf("v4 應通過，實際 %v", err)
				}
				return
			}
			var ae *apperr.Error
			if apperr.KindOf(err) != apperr.KindInvalidInput || !errors.As(err, &ae) || len(ae.FieldViolations()) != 1 || ae.FieldViolations()[0].Field != "RequestID" {
				t.Fatalf("要回 InvalidInput 指向 RequestID，實際 %v", err)
			}
		})
	}
}

func TestSendRefusesACounterpartOfTheSendersOwnKind(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		sender      model.PartyKind
		counterpart model.PartyRef
	}{
		"buyer to buyer": {model.PartyBuyer, model.BuyerRef(buyerID)},
		"store to store": {model.PartyStore, model.StoreRef(storeID)},
	} {
		t.Run(name, func(t *testing.T) {
			err := newFixture().check(c.sender, func(in *model.SendInput) { in.Counterpart = c.counterpart })
			if err == nil || !strings.Contains(err.Error(), "種類不對") {
				t.Fatalf("err = %v，預期對象種類不對", err)
			}
		})
	}
}
