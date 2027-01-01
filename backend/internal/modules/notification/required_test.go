package notification

import (
	"log/slog"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/fcm"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/resend"
)

func TestNewNamesEveryMissingDependency(t *testing.T) {
	t.Parallel()
	complete := func() Deps {
		return Deps{
			Logger:       slog.New(slog.DiscardHandler),
			Preservation: &preservation.Module{},
			DB:           &db.DB{},
			Identity:     &identity.Module{},
			Buyer:        &buyer.Module{},
			Seller:       &seller.Module{},
			Coupons:      &coupon.Module{},
			Cases:        &moderation.CaseReader{},
			Jobs:         &jobs.Client{},
			Now:          time.Now,
			NewID:        uuid.NewV7,
			Push:         fcm.NewFakeSender(fcm.NewFake(nil)),
			Mail:         resend.NewFakeSender(resend.NewFake(nil)),
			Inbox:        inbox.New(inbox.Deps{DB: &db.DB{}, Jobs: jobs.NewDiscard(), Now: time.Now, Logger: slog.Default()}),
		}
	}
	New(complete())
	for name, drop := range map[string]func(*Deps){
		"Preservation": func(d *Deps) { d.Preservation = nil },
		"DB":           func(d *Deps) { d.DB = nil },
		"Identity":     func(d *Deps) { d.Identity = nil },
		"Buyer":        func(d *Deps) { d.Buyer = nil },
		"Seller":       func(d *Deps) { d.Seller = nil },
		"Coupons":      func(d *Deps) { d.Coupons = nil },
		"Cases":        func(d *Deps) { d.Cases = nil },
		"Jobs":         func(d *Deps) { d.Jobs = nil },
		"Now":          func(d *Deps) { d.Now = nil },
		"NewID":        func(d *Deps) { d.NewID = nil },
		"Push":         func(d *Deps) { d.Push = nil },
		"Mail":         func(d *Deps) { d.Mail = nil },
		"Inbox":        func(d *Deps) { d.Inbox = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := complete()
			drop(&d)
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "notification.New：Deps."+name+" ") {
					t.Errorf("缺 %s：panic = %q，預期啟動時就失敗並指名欄位", name, msg)
				}
			}()
			New(d)
		})
	}
}

func TestNewDelegationNoticesNamesEveryMissingDependency(t *testing.T) {
	t.Parallel()
	complete := func() DelegationNoticesDeps {
		return DelegationNoticesDeps{
			Logger:       slog.New(slog.DiscardHandler),
			Preservation: &preservation.Module{},
			DB:           &db.DB{},
			Jobs:         &jobs.Client{},
			Now:          time.Now,
			NewID:        uuid.NewV7,
		}
	}
	NewDelegationNotices(complete())
	for name, drop := range map[string]func(*DelegationNoticesDeps){
		"Preservation": func(d *DelegationNoticesDeps) { d.Preservation = nil },
		"DB":           func(d *DelegationNoticesDeps) { d.DB = nil },
		"Jobs":         func(d *DelegationNoticesDeps) { d.Jobs = nil },
		"Now":          func(d *DelegationNoticesDeps) { d.Now = nil },
		"NewID":        func(d *DelegationNoticesDeps) { d.NewID = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := complete()
			drop(&d)
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "notification.NewDelegationNotices：Deps."+name+" ") {
					t.Errorf("缺 %s：panic = %q，預期啟動時就失敗並指名欄位", name, msg)
				}
			}()
			NewDelegationNotices(d)
		})
	}
}

func TestNewTreatsUnbuiltSendersAsMissing(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		field string
		deps  Deps
	}{
		"零值推播":  {"Push", Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, Push: &fcm.Sender{}, Mail: resend.NewFakeSender(resend.NewFake(nil))}},
		"推播空替身": {"Push", Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, Push: fcm.NewFakeSender(nil), Mail: resend.NewFakeSender(resend.NewFake(nil))}},
		"零值寄信":  {"Mail", Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, Push: fcm.NewFakeSender(fcm.NewFake(nil)), Mail: &resend.Sender{}}},
		"寄信空替身": {"Mail", Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, Push: fcm.NewFakeSender(fcm.NewFake(nil)), Mail: resend.NewFakeSender(nil)}},
	} {
		t.Run(name, func(t *testing.T) {
			d := c.deps
			d.DB, d.Identity, d.Buyer, d.Seller, d.Coupons = &db.DB{}, &identity.Module{}, &buyer.Module{}, &seller.Module{}, &coupon.Module{}
			d.Cases, d.Jobs, d.Now, d.NewID = &moderation.CaseReader{}, &jobs.Client{}, time.Now, uuid.NewV7
			d.Inbox = inbox.New(inbox.Deps{DB: &db.DB{}, Jobs: jobs.NewDiscard(), Now: time.Now, Logger: slog.Default()})
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "notification.New：Deps."+c.field+" ") {
					t.Errorf("panic = %q，預期指名 %s", msg, c.field)
				}
			}()
			New(d)
		})
	}
}
