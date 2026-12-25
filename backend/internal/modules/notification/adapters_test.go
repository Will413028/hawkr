package notification

import (
	"context"
	"errors"
	"strings"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/fcm"
	"github.com/Will413028/hawkr/backend/internal/platform/resend"
)

func TestUnassembledPortsReturnErrorsInsteadOfPanicking(t *testing.T) {
	t.Parallel()
	for name, d := range map[string]Deps{"nil": {}, "零值供應商": {Push: &fcm.Sender{}, Mail: &resend.Sender{}}, "nil 替身": {Push: fcm.NewFakeSender(nil), Mail: resend.NewFakeSender(nil)}} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("用到沒有接上的依賴時 panic：%v", r)
				}
			}()
			ctx := context.Background()
			p := portsOf(d)
			_, pushErr := p.Push.Send(ctx, []string{"t"}, fcm.Message{})
			_, validityErr := p.Validity.VoucherAvailable(ctx, 1, uuid.UUID{})
			_, _, contactErr := p.Contacts.ContactEmail(ctx, 1)
			_, localeErr := p.Locales.PreferredLocale(ctx, 1)
			_, accountErr := p.Identity.Account(ctx, 1)
			_, directoryErr := p.Directory.Buyers(ctx, 0, 1)
			_, resolverErr := p.Resolver.BuyerAccounts(ctx, []int64{1})
			for port, err := range map[string]error{
				"push": pushErr, "mail": p.Mail.Send(ctx, resend.Email{}), "validity": validityErr, "contacts": contactErr, "locales": localeErr,
				"identity": accountErr, "directory": directoryErr, "resolver": resolverErr, "jobs": p.Jobs.Enqueue(ctx, nil, nil),
				"buyer": lockError(p.Buyer.ShareLockByAccount(ctx, 1)), "seller": p.Seller.LockNotRetired(ctx, 1),
			} {
				if !errors.Is(err, errUnassembled) {
					t.Errorf("%s：err = %v，預期 errUnassembled", port, err)
				}
			}
			if _, ok := p.Resolver.(interface{ Retained() registry.Resolver }); ok || p.StoreCodes != nil || p.ImageURL != nil {
				t.Errorf("沒有接上的組裝：StoreCodes = %v、ImageURL 是否為 nil = %v", p.StoreCodes, p.ImageURL == nil)
			}
		})
	}
}

func lockError(_ bool, err error) error { return err }

func TestPushImageURLAppendsTheKeyToThePrefix(t *testing.T) {
	t.Parallel()
	p := portsOf(Deps{PushImagePrefix: "https://media.example/i/card/"})
	if got, want := p.ImageURL("public/a.jpg"), "https://media.example/i/card/public/a.jpg"; got != want {
		t.Fatalf("ImageURL = %q，預期 %q", got, want)
	}
}

func TestAssembledFakeSendersAreWired(t *testing.T) {
	t.Parallel()
	push, mail := fcm.NewFake(nil), resend.NewFake(nil)
	p := portsOf(Deps{Push: fcm.NewFakeSender(push), Mail: resend.NewFakeSender(mail)})
	if _, err := p.Push.Send(context.Background(), []string{"t"}, fcm.Message{}); err != nil {
		t.Fatal(err)
	}
	if err := p.Mail.Send(context.Background(), resend.Email{To: "a@example.com"}); err != nil {
		t.Fatal(err)
	}
	if len(push.Calls()) != 1 || len(mail.Sent()) != 1 {
		t.Fatalf("push=%d mail=%d，預期各 1", len(push.Calls()), len(mail.Sent()))
	}
}

func TestNewRequiresEveryModuleItAsks(t *testing.T) {
	t.Parallel()
	full := func() Deps {
		return Deps{Identity: &identity.Module{}, Buyer: &buyer.Module{}, Seller: &seller.Module{}, Coupons: &coupon.Module{}, Cases: &moderation.CaseReader{}}
	}
	if err := full().validate(); err != nil {
		t.Fatalf("接齊的組裝：%v", err)
	}
	for name, drop := range map[string]func(*Deps){
		"Identity": func(d *Deps) { d.Identity = nil }, "Buyer": func(d *Deps) { d.Buyer = nil }, "Seller": func(d *Deps) { d.Seller = nil },
		"Coupons": func(d *Deps) { d.Coupons = nil }, "Cases": func(d *Deps) { d.Cases = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := full()
			drop(&d)
			defer func() {
				if err, ok := recover().(error); !ok || !strings.Contains(err.Error(), "Deps."+name) {
					t.Errorf("漏接 %s：%v，預期啟動時就失敗", name, err)
				}
			}()
			New(d)
		})
	}
}
