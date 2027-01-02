package notification

import (
	"context"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/announce"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/app"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/deliver"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/intake"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/fcm"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/resend"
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
	Preservation        *preservation.Module
}

type accounts interface {
	app.Accounts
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

	StoreAccounts func(context.Context, []ids.StoreID) (map[ids.StoreID]ids.AccountID, error)
	Preservation  *preservation.Module
}

func portsOf(d Deps) ports {
	p := ports{
		Preservation: d.Preservation,
		DB:           d.DB, Now: d.Now, NewID: d.NewID, Logger: d.Logger, SuppressionKeys: d.SuppressionKeys, Inbox: d.Inbox, ResendWebhookSecret: d.ResendWebhookSecret,
		StoreAccounts: seller.AccountLookup(d.DB),
		Identity:      d.Identity, Contacts: d.Identity, Locales: d.Identity,
		Buyer: d.Buyer, Seller: d.Seller, StoreCodes: newStoreCodes(d.Seller), Jobs: d.Jobs, Push: d.Push, Mail: d.Mail,
		Directory: newDirectory(d.Buyer, d.Seller), Resolver: newResolver(d.Buyer, d.Seller, d.Cases), Validity: newValidity(d.Coupons),
	}
	if prefix := d.PushImagePrefix; prefix != "" {
		p.ImageURL = func(key string) string { return prefix + key }
	}
	return p
}

func (Deps) LogValue() slog.Value { return slog.StringValue("***") }

func (ports) LogValue() slog.Value { return slog.StringValue("***") }
