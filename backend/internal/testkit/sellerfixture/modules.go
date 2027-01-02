//go:build integration

package sellerfixture

import (
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
)

type (
	Identity         = identity.Module
	LoginInput       = identity.LoginInput
	ProviderIdentity = identity.ProviderIdentity
	ContactEmail     = identity.ContactEmail
)

const (
	ProviderGoogle = identity.ProviderGoogle
	ClientApp      = identity.ClientApp
)

func IdentityMigration() migrate.Module {
	return migrate.Module{Name: "identity", Dir: identity.Migrations()}
}

func BuyerMigration() migrate.Module {
	return migrate.Module{Name: "buyer", Dir: buyer.Migrations()}
}

func PaymentMigration() migrate.Module {
	return migrate.Module{Name: "payment", Dir: payment.Migrations()}
}

func NewIdentity(d *db.DB, bus *events.Bus, queue *jobs.Client, now func() time.Time, logger *slog.Logger) *Identity {
	return identity.New(identity.Deps{NewID: uuid.NewV7, Preservation: preservation.New(preservation.Deps{DB: d, Now: now}), DB: d, Events: bus, Jobs: queue, Now: now, Logger: logger})
}

func NewPayment(d *db.DB, bus *events.Bus, queue *jobs.Client, now func() time.Time, logger *slog.Logger) *payment.Module {
	return payment.New(payment.Deps{Preservation: preservation.New(preservation.Deps{DB: d, Now: now}), Inbox: inbox.New(inbox.Deps{DB: d, Jobs: jobs.NewDiscard(), Now: now, Logger: logger}), Identity: &identity.Module{}, DB: d, Events: bus, Jobs: queue, Audit: adminaudit.New(d, now), Now: now, Logger: logger})
}

func NewFakeMedia() *mediatest.Fake {
	return mediatest.NewFake()
}

func AccountCreated(accountID ids.AccountID, name string) identity.AccountCreated {
	return identity.AccountCreated{AccountID: accountID, Name: name}
}

func AccountErasable(accountID ids.AccountID) identity.AccountErasable {
	return identity.AccountErasable{AccountID: accountID}
}
