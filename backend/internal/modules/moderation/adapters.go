package moderation

import (
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/accountsuspension"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

type Deps struct {
	Jobs       *jobs.Client
	DB         *db.DB
	Events     *events.Bus
	Social     *social.Module
	Review     *review.Module
	IM         *im.Module
	Seller     *seller.Module
	Buyer      *buyer.Module
	Suspension *accountsuspension.Module
	NewID      func() uuid.UUID
	Now        func() time.Time
	Logger     *slog.Logger
}

type RetentionDeps struct {
	DB     *db.DB
	Jobs   *jobs.Client
	Buyer  *buyer.Module
	Seller *seller.Module
	Now    func() time.Time
	Logger *slog.Logger
}

type ports struct {
	Jobs       jobs.Enqueuer
	DB         *db.DB
	Events     *events.Bus
	Social     *social.Module
	Review     *review.Module
	IM         *im.Module
	Seller     *seller.Module
	Buyer      *buyer.Module
	Suspension *accountsuspension.Module
	Parties    preservation.PartyAccounts
	NewID      func() uuid.UUID
	Now        func() time.Time
	Logger     *slog.Logger
}

type retentionPorts struct {
	DB      *db.DB
	Jobs    jobs.Enqueuer
	Buyer   *buyer.Module
	Seller  *seller.Module
	Parties preservation.PartyAccounts
	Now     func() time.Time
	Logger  *slog.Logger
}

func portsOf(d Deps) ports {
	p := ports{
		DB: d.DB, Events: d.Events, Social: d.Social, Review: d.Review, IM: d.IM, Seller: d.Seller, Buyer: d.Buyer, Suspension: d.Suspension,
		Parties: partyAccounts(d.DB), NewID: d.NewID, Now: d.Now, Logger: d.Logger,
	}
	if d.Jobs != nil {
		p.Jobs = d.Jobs
	}
	return p
}

func retentionPortsOf(d RetentionDeps) retentionPorts {
	p := retentionPorts{DB: d.DB, Buyer: d.Buyer, Seller: d.Seller, Parties: partyAccounts(d.DB), Now: d.Now, Logger: d.Logger}
	if d.Jobs != nil {
		p.Jobs = d.Jobs
	}
	return p
}

func partyAccounts(d *db.DB) preservation.PartyAccounts {
	return preservation.PartyAccounts{Buyers: buyer.AccountLookup(d), Stores: seller.AccountLookup(d)}
}
