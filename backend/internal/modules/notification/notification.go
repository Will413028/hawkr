package notification

import (
	"context"
	"embed"
	"io/fs"
	"log/slog"
	"math"
	"net/http"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/accountsuspension"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/announce"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/app"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/deliver"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/intake"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/purge"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/reach"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/stream"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/suppress"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/fcm"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/resend"
)

//go:embed db/migrations/*.sql db/migrations/atlas.sum
var migrationFiles embed.FS

func Migrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "db/migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

type Buyers = intake.Buyers

type Stores = intake.Stores

type StoreCodes = app.StoreCodes

type Contacts = deliver.Contacts

type Locales = deliver.Locales

type SuppressionKeys = suppress.Keys

const MinSuppressionKeyBytes = suppress.MinKeyBytes

type Deps struct {
	DB       *db.DB
	Identity Accounts
	Buyer    Buyers
	Seller   Stores
	Jobs     jobs.Enqueuer
	Now      func() time.Time
	NewID    func() uuid.UUID
	Logger   *slog.Logger

	Contacts Contacts
	Locales  Locales
	Push     fcm.Sender
	Mail     resend.Sender

	ImageURL func(key string) string

	SuppressionKeys SuppressionKeys

	Inbox               *inbox.Inbox
	ResendWebhookSecret string

	Directory announce.Directory

	Resolver Resolver

	Validity Validity

	StoreCodes StoreCodes

	ListenConnConfig *pgx.ConnConfig
}

type Module struct {
	intake   *intake.Service
	purge    *purge.Service
	app      *app.Service
	announce *announce.Service
	deliver  *deliver.Service
	reach    *reach.Service
	suppress *suppress.Service
	hub      *stream.Hub

	pool      *db.DB
	listenCfg *pgx.ConnConfig
}

func New(d Deps) *Module { return newModule(d, registry.Registry{}) }

func newModule(d Deps, reg app.Registry) *Module {
	if d.Validity == nil {
		for _, e := range reg.All() {
			if sp := e.Spec(); sp.Revalidates {
				panic("notification：型別 " + sp.Name + " 宣告了送出前重查，Deps.Validity 必填")
			}
		}
	}
	appSvc := app.New(app.Deps{DB: d.DB, Accounts: d.Identity, Registry: reg, Signals: dbSignals{d.DB}, StoreCodes: d.StoreCodes, Now: d.Now, Logger: d.Logger})
	hub := stream.NewHub(inboxReader(appSvc), d.Logger, d.Now)
	locks := intake.Locks{Accounts: d.Identity, Buyers: d.Buyer, Stores: d.Seller}
	hasher := suppress.NewHasher(d.SuppressionKeys)
	return &Module{
		intake: intake.New(intake.Deps{
			DB: d.DB, Accounts: d.Identity, Buyers: d.Buyer, Stores: d.Seller, Registry: reg, Resolver: d.Resolver, Signals: dbSignals{d.DB}, Jobs: d.Jobs, Now: d.Now, NewID: d.NewID, Logger: d.Logger,
		}),
		purge: purge.New(purge.Deps{DB: d.DB, Jobs: d.Jobs, Now: d.Now, Logger: d.Logger, Departed: departedBy(intake.Locks{Accounts: d.Identity, Buyers: d.Buyer, Stores: d.Seller})}),
		app:   appSvc,
		announce: announce.New(announce.Deps{
			DB: d.DB, Locks: intake.Locks{Accounts: d.Identity, Buyers: d.Buyer, Stores: d.Seller}, Directory: d.Directory,
			Audit: adminaudit.New(d.DB, d.Now), Signals: dbSignals{d.DB}, Jobs: d.Jobs, Now: d.Now, NewID: d.NewID, Logger: d.Logger,
		}),
		deliver: deliver.New(deliver.Deps{
			DB: d.DB, Locks: locks, Contacts: d.Contacts, Locales: d.Locales, Registry: reg, Validity: d.Validity, Sources: appSvc,
			Push: d.Push, ImageURL: d.ImageURL, Mail: d.Mail, Suppression: hasher, Now: d.Now, Logger: d.Logger,
		}),
		reach:    reach.New(reach.Deps{DB: d.DB, Audit: adminaudit.New(d.DB, d.Now), Jobs: d.Jobs, Registry: reg, Now: d.Now, NewID: d.NewID}),
		suppress: suppress.New(suppress.Deps{DB: d.DB, Inbox: d.Inbox, WebhookSecret: d.ResendWebhookSecret, Hasher: hasher, Now: d.Now}),
		hub:      hub, pool: d.DB, listenCfg: d.ListenConnConfig,
	}
}

func inboxReader(a *app.Service) func(context.Context, stream.Key, int64) (stream.Inbox, error) {
	return func(ctx context.Context, key stream.Key, storeID int64) (stream.Inbox, error) {
		r := app.Recipient{AccountID: key.AccountID, Audience: key.Audience, StoreID: storeID}
		unread, err := a.UnreadCount(ctx, r)
		if err != nil {
			return stream.Inbox{}, err
		}
		latest, err := a.LatestInboxItemID(ctx, r)
		if err != nil {
			return stream.Inbox{}, err
		}
		return stream.Inbox{UnreadCount: int32(min(unread, math.MaxInt32)), LatestItemID: latest}, nil //nolint:gosec // 已夾在 int32 範圍內
	}
}

type dbSignals struct{ db *db.DB }

func (s dbSignals) InboxChanged(ctx context.Context, accountID int64, audience model.Audience, storeID int64, hint model.StateHint, itemID uuid.UUID) error {
	return stream.NotifyInbox(ctx, s.db, stream.Key{AccountID: accountID, Audience: audience}, storeID, hint, itemID)
}

type StateHint = model.StateHint

const (
	StateHintNone         = model.StateHintNone
	StateHintOrder        = model.StateHintOrder
	StateHintAfterSale    = model.StateHintAfterSale
	StateHintSellerStatus = model.StateHintSellerStatus
)

type SellerWorkspaceChange = stream.SellerChange

const (
	SellerOrderChanged     = stream.SellerOrder
	SellerAfterSaleChanged = stream.SellerAfterSale
)

const MaxStreamsPerAccount = stream.MaxPerAccount

var ErrClosed = stream.ErrClosed

type Watcher interface {
	Next(ctx context.Context) (StreamEvent, error)
	Close()
}

type StreamEvent = stream.Event

type InboxSignal = stream.Inbox

type WatchParams struct {
	AccountID int64
	Audience  Audience
	StoreID   int64
}

func (m *Module) Watch(p WatchParams) (Watcher, error) {
	sub, err := m.hub.Subscribe(stream.Key{AccountID: p.AccountID, Audience: p.Audience}, p.StoreID)
	if err != nil {
		return nil, err
	}
	return sub, nil
}

func (m *Module) Run(ctx context.Context) error {
	cfg := m.listenCfg
	if cfg == nil {
		cfg = m.pool.Pool().Config().ConnConfig
	}
	return m.hub.Run(ctx, stream.DialPG(cfg))
}

func (m *Module) PublishSellerWorkspace(ctx context.Context, storeID int64, change SellerWorkspaceChange) error {
	return stream.NotifyWorkspace(ctx, m.pool, storeID, change)
}

func (m *Module) OnSuspended(ctx context.Context, e accountsuspension.Suspended) error {
	return m.intake.OnSuspended(ctx, e)
}

func (m *Module) OnUnsuspended(ctx context.Context, e accountsuspension.Unsuspended) error {
	return m.intake.OnUnsuspended(ctx, e)
}

func (m *Module) OnCommentCreated(ctx context.Context, e social.CommentCreated) error {
	return m.intake.OnCommentCreated(ctx, e)
}

func (m *Module) OnCommentRepliedToBuyer(ctx context.Context, e social.CommentReplied) error {
	return m.intake.OnCommentRepliedToBuyer(ctx, e)
}

func (m *Module) OnCommentRepliedToStore(ctx context.Context, e social.CommentReplied) error {
	return m.intake.OnCommentRepliedToStore(ctx, e)
}

func (m *Module) OnCommentLikedBuyerAuthor(ctx context.Context, e social.CommentLiked) error {
	return m.intake.OnCommentLikedBuyerAuthor(ctx, e)
}

func (m *Module) OnCommentLikedStoreAuthor(ctx context.Context, e social.CommentLiked) error {
	return m.intake.OnCommentLikedStoreAuthor(ctx, e)
}

func (m *Module) OnPostLiked(ctx context.Context, e social.PostLiked) error {
	return m.intake.OnPostLiked(ctx, e)
}

func (m *Module) OnPostPublished(ctx context.Context, e social.PostPublished) error {
	return m.intake.OnPostPublished(ctx, e)
}

func (m *Module) OnSellerFollowed(ctx context.Context, e buyer.SellerFollowed) error {
	return m.intake.OnSellerFollowed(ctx, e)
}

func (m *Module) OnRestockTargeted(ctx context.Context, e buyer.RestockTargeted) error {
	return m.intake.OnRestockTargeted(ctx, e)
}

func (m *Module) OnVoucherExpiring(ctx context.Context, e coupon.VoucherExpiring) error {
	return m.intake.OnVoucherExpiring(ctx, e)
}

func (m *Module) OnReviewCreated(ctx context.Context, e review.ReviewCreated) error {
	return m.intake.OnReviewCreated(ctx, e)
}

func (m *Module) OnMessageSentToBuyer(ctx context.Context, e im.MessageSent) error {
	return m.intake.OnMessageSentToBuyer(ctx, e)
}

func (m *Module) OnMessageSentToStore(ctx context.Context, e im.MessageSent) error {
	return m.intake.OnMessageSentToStore(ctx, e)
}

func (m *Module) OnAccountDeleted(ctx context.Context, e identity.AccountDeleted) error {
	return m.purge.OnAccountDeleted(ctx, e)
}

func (m *Module) OnBuyerDeleted(ctx context.Context, e buyer.BuyerDeleted) error {
	return m.purge.OnBuyerDeleted(ctx, e)
}

func (m *Module) OnStoreRetired(ctx context.Context, e seller.StoreRetired) error {
	return m.purge.OnStoreRetired(ctx, e)
}

func (m *Module) PurgeTokensOnSuspended(ctx context.Context, e accountsuspension.Suspended) error {
	return m.intake.PurgeTokensOnSuspended(ctx, e)
}

func (m *Module) PurgeTokensOnAccountDeleted(ctx context.Context, e identity.AccountDeleted) error {
	return m.intake.PurgeTokensOnAccountDeleted(ctx, e)
}

func (m *Module) ReceiveResendEvent(ctx context.Context, header http.Header, body []byte) error {
	return m.suppress.Receive(ctx, header, body)
}

func (m *Module) RemoveEmailSuppression(ctx context.Context, address string) (bool, error) {
	return m.suppress.RemoveHardBounce(ctx, address)
}

func (m *Module) AddWorkers(workers *river.Workers) {
	m.intake.AddWorkers(workers)
	m.deliver.AddWorkers(workers)
	purge.AddWorkers(workers, m.purge)
	m.announce.AddWorkers(workers)
}

func (m *Module) PeriodicJobs() []*river.PeriodicJob { return purge.PeriodicJobs() }

func departedBy(locks intake.Locks) func(context.Context, model.Audience, int64, int64) (purge.Departure, error) {
	return func(ctx context.Context, audience model.Audience, accountID, storeID int64) (purge.Departure, error) {
		if audience == model.AudienceStore && storeID == 0 {
			deleted, err := locks.Accounts.ShareLockAccount(ctx, accountID)
			if apperr.KindOf(err) == apperr.KindNotFound {
				return purge.Present, nil
			}
			if err != nil || !deleted {
				return purge.Present, err
			}
			return purge.DepartedAccount, nil
		}
		gone, err := intake.LockRecipient(ctx, locks, audience, accountID, storeID)
		if err != nil {
			return purge.Present, err
		}
		switch gone {
		case intake.GoneAccountDeleted:
			return purge.DepartedAccount, nil
		case intake.GoneBuyerClosed:
			return purge.DepartedBuyer, nil
		case intake.GoneStoreRetired:
			return purge.DepartedStore, nil
		case intake.GoneNone, intake.GoneNoAccount, intake.GoneNoBuyer:
		}
		return purge.Present, nil
	}
}
