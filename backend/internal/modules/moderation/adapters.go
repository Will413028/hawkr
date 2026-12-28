package moderation

import (
	"context"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/measure"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

type Deps struct {
	Jobs         *jobs.Client
	DB           *db.DB
	Events       *events.Bus
	Social       *social.Module
	Review       *review.Module
	IM           *im.Module
	Seller       *seller.Module
	Buyer        *buyer.Module
	Catalog      *catalog.Module
	Identity     *identity.Module
	Media        *media.Module
	Orders       *ordering.Reader
	Payment      *payment.Module
	Calendar     *bizcalendar.Store
	ContentMatch *contentmatch.Module
	Audit        *adminaudit.Log
	NewID        func() uuid.UUID
	Now          func() time.Time
	Logger       *slog.Logger
	Preservation *preservation.Module
}

type calendar interface {
	Load(context.Context) (*bizcalendar.Calendar, error)
}

type RetentionDeps struct {
	DB           *db.DB
	Jobs         *jobs.Client
	Buyer        *buyer.Module
	Seller       *seller.Module
	Media        *media.Module
	Now          func() time.Time
	Logger       *slog.Logger
	Preservation *preservation.Module
}

type ports struct {
	Jobs    jobs.Enqueuer
	DB      *db.DB
	Events  *events.Bus
	Social  *social.Module
	Review  *review.Module
	IM      *im.Module
	Seller  *seller.Module
	Buyer   *buyer.Module
	Parties retention.PartyAccounts
	NewID   func() uuid.UUID
	Now     func() time.Time
	Logger  *slog.Logger

	Catalog      *catalog.Module
	Identity     *identity.Module
	Media        sanction.Media
	Orders       *ordering.Reader
	Payment      *payment.Module
	Calendar     calendar
	ContentMatch measure.ContentMatch
	Audit        *adminaudit.Log
	Preservation *preservation.Module
}

type retentionPorts struct {
	DB           *db.DB
	Jobs         jobs.Enqueuer
	Buyer        *buyer.Module
	Seller       *seller.Module
	Media        media.Vault
	Parties      retention.PartyAccounts
	Now          func() time.Time
	Logger       *slog.Logger
	Preservation *preservation.Module
}

func portsOf(d Deps) ports {
	return ports{
		Preservation: d.Preservation,
		DB:           d.DB, Events: d.Events, Social: d.Social, Review: d.Review, IM: d.IM, Seller: d.Seller, Buyer: d.Buyer,
		Jobs: d.Jobs, Parties: partyAccounts(d.DB), NewID: d.NewID, Now: d.Now, Logger: d.Logger,
		Catalog: d.Catalog, Identity: d.Identity, Media: d.Media, Orders: d.Orders, Payment: d.Payment, Calendar: d.Calendar, ContentMatch: d.ContentMatch, Audit: d.Audit,
	}
}

func retentionPortsOf(d RetentionDeps) retentionPorts {
	return retentionPorts{Preservation: d.Preservation, DB: d.DB, Jobs: d.Jobs, Buyer: d.Buyer, Seller: d.Seller, Media: d.Media, Parties: partyAccounts(d.DB), Now: d.Now, Logger: d.Logger}
}

func partyAccounts(d *db.DB) retention.PartyAccounts {
	return retention.PartyAccounts{Buyers: buyer.AccountLookup(d), Stores: seller.AccountLookup(d)}
}
