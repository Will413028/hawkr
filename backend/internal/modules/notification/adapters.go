package notification

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/announce"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/app"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/deliver"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/intake"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/fcm"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/resend"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Deps struct {
	DB       *db.DB
	Identity *identity.Module
	Buyer    *buyer.Module
	Seller   *seller.Module
	Coupons  *coupon.Module
	Cases    *moderation.CaseReader
	Jobs     *jobs.Client
	Now      func() time.Time
	NewID    func() uuid.UUID
	Logger   *slog.Logger

	Push *fcm.Sender
	Mail *resend.Sender

	PushImagePrefix string

	SuppressionKeys SuppressionKeys

	Inbox               *inbox.Inbox
	ResendWebhookSecret string
}

type OfflineDeps struct {
	DB       *db.DB
	Identity *identity.Module
	Jobs     *jobs.Client
	Now      func() time.Time
	NewID    func() uuid.UUID
	Logger   *slog.Logger
}

func (d Deps) validate() error {
	for name, missing := range map[string]bool{
		"Identity": d.Identity == nil, "Buyer": d.Buyer == nil, "Seller": d.Seller == nil, "Coupons": d.Coupons == nil, "Cases": d.Cases == nil,
	} {
		if missing {
			return fmt.Errorf("notification：Deps.%s 必填", name)
		}
	}
	return nil
}

func offlinePortsOf(d OfflineDeps) ports {
	return portsOf(Deps{DB: d.DB, Identity: d.Identity, Jobs: d.Jobs, Now: d.Now, NewID: d.NewID, Logger: d.Logger})
}

type accounts interface {
	app.Accounts
	Account(ctx context.Context, id int64) (identity.Account, error)
}

type ports struct {
	DB       *db.DB
	Identity accounts
	Buyer    intake.Buyers
	Seller   intake.Stores
	Jobs     jobs.Enqueuer
	Now      func() time.Time
	NewID    func() uuid.UUID
	Logger   *slog.Logger

	Contacts deliver.Contacts
	Locales  deliver.Locales
	Push     deliver.Pusher
	Mail     deliver.Mailer

	ImageURL func(key string) string

	SuppressionKeys SuppressionKeys

	Inbox               *inbox.Inbox
	ResendWebhookSecret string

	Directory announce.Directory

	Resolver registry.Resolver

	Validity registry.Validity

	StoreCodes app.StoreCodes

	StoreAccounts func(context.Context, []int64) (map[int64]int64, error)
}

func portsOf(d Deps) ports {
	none := unassembled{}
	p := ports{
		DB: d.DB, Now: d.Now, NewID: d.NewID, Logger: d.Logger, SuppressionKeys: d.SuppressionKeys, Inbox: d.Inbox, ResendWebhookSecret: d.ResendWebhookSecret,
		StoreAccounts: seller.AccountLookup(d.DB),
		Identity:      none, Buyer: none, Seller: none, Jobs: none, Contacts: none, Locales: none,
		Push: none, Mail: unassembledMail{}, Directory: none, Resolver: none, Validity: none,
	}
	if d.Identity != nil {
		p.Identity, p.Contacts, p.Locales = d.Identity, d.Identity, d.Identity
	}
	if d.Buyer != nil {
		p.Buyer = d.Buyer
	}
	if d.Seller != nil {
		p.Seller, p.StoreCodes = d.Seller, newStoreCodes(d.Seller)
	}
	if d.Buyer != nil && d.Seller != nil {
		p.Directory = newDirectory(d.Buyer, d.Seller)
		if d.Cases != nil {
			p.Resolver = newResolver(d.Buyer, d.Seller, d.Cases)
		}
	}
	if d.Coupons != nil {
		p.Validity = newValidity(d.Coupons)
	}
	if d.Jobs != nil {
		p.Jobs = d.Jobs
	}
	if d.Push.Configured() {
		p.Push = d.Push
	}
	if d.Mail.Configured() {
		p.Mail = d.Mail
	}
	if prefix := d.PushImagePrefix; prefix != "" {
		p.ImageURL = func(key string) string { return prefix + key }
	}
	return p
}

var errUnassembled = errors.New("notification：這個組裝沒有接上這項依賴")

type unassembledMail struct{}

func (unassembledMail) Send(context.Context, resend.Email) error { return errUnassembled }

type unassembled struct{}

func (unassembled) Send(context.Context, []string, fcm.Message) ([]fcm.Result, error) {
	return nil, errUnassembled
}

func (unassembled) ShareLockAccount(context.Context, int64) (bool, error) {
	return false, errUnassembled
}

func (unassembled) SetPreferredLocale(context.Context, int64, uitext.Locale) (bool, error) {
	return false, errUnassembled
}

func (unassembled) Account(context.Context, int64) (identity.Account, error) {
	return identity.Account{}, errUnassembled
}

func (unassembled) ContactEmail(context.Context, int64) (identity.ContactEmail, bool, error) {
	return identity.ContactEmail{}, false, errUnassembled
}

func (unassembled) PreferredLocale(context.Context, int64) (uitext.Locale, error) {
	var locale uitext.Locale
	return locale, errUnassembled
}

func (unassembled) ShareLockByAccount(context.Context, int64) (bool, error) {
	return false, errUnassembled
}

func (unassembled) LockNotRetired(context.Context, int64) error { return errUnassembled }

func (unassembled) Enqueue(context.Context, river.JobArgs, *river.InsertOpts) error {
	return errUnassembled
}

func (unassembled) Buyers(context.Context, int64, int) ([]announce.Recipient, error) {
	return nil, errUnassembled
}

func (unassembled) Stores(context.Context, int64, int) ([]announce.Recipient, error) {
	return nil, errUnassembled
}

func (unassembled) BuyerAccounts(context.Context, []int64) (map[int64]int64, error) {
	return nil, errUnassembled
}

func (unassembled) StoreAccounts(context.Context, []int64) (map[int64]int64, error) {
	return nil, errUnassembled
}

func (unassembled) StoreSuspended(context.Context, int64) (bool, error) {
	return false, errUnassembled
}

func (unassembled) BuyersBlockedBetween(context.Context, int64, int64) (bool, error) {
	return false, errUnassembled
}

func (unassembled) BuyerBlocksStore(context.Context, int64, int64) (bool, error) {
	return false, errUnassembled
}

func (unassembled) StoreBlocksBuyer(context.Context, int64, int64) (bool, error) {
	return false, errUnassembled
}

func (unassembled) StoreFollowers(context.Context, int64, int64, int, time.Time) ([]registry.FollowerRef, error) {
	return nil, errUnassembled
}

func (unassembled) CaseReporters(context.Context, uuid.UUID, model.Audience, int64, int) ([]registry.ReporterRef, error) {
	return nil, errUnassembled
}

func (unassembled) VoucherAvailable(context.Context, int64, uuid.UUID) (bool, error) {
	return false, errUnassembled
}
