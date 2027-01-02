package buyer

import (
	"context"
	"embed"
	"io/fs"
	"log/slog"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/address"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/block"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/deletion"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/evidence"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/favorite"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/follow"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/membership"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/profile"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/restriction"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/visit"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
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

type Deps struct {
	DB     *db.DB
	Events *events.Bus

	Media        *media.Module
	Jobs         *jobs.Client
	NewID        func() uuid.UUID
	Now          func() time.Time
	Logger       *slog.Logger
	Preservation *preservation.Module
}

type ports struct {
	DB     *db.DB
	Events *events.Bus

	Media          model.Media
	Jobs           jobs.Enqueuer
	NewID          func() uuid.UUID
	Now            func() time.Time
	NicknameNumber func() int
	Logger         *slog.Logger
	Preservation   *preservation.Module
}

type Module struct {
	profile    *profile.Service
	address    *address.Service
	favorite   *favorite.Service
	follow     *follow.Service
	block      *block.Service
	visit      *visit.Service
	membership *membership.Service
	deletion   *deletion.Service
	evidence   *evidence.Service

	restriction *restriction.Service
}

func New(deps Deps) *Module {
	required.Deps("buyer.New", map[string]bool{"DB": deps.DB == nil, "Events": deps.Events == nil, "Media": deps.Media == nil, "Jobs": deps.Jobs == nil, "NewID": deps.NewID == nil, "Now": deps.Now == nil, "Preservation": deps.Preservation == nil})
	return newModule(portsOf(deps))
}

func portsOf(d Deps) ports {
	return ports{Preservation: d.Preservation, DB: d.DB, Events: d.Events, Media: d.Media, Jobs: d.Jobs, NewID: d.NewID, Now: d.Now, Logger: d.Logger}
}

func newModule(deps ports) *Module {
	if deps.Now == nil {
		panic("buyer: Now is required")
	}
	required.Deps("buyer.newModule", map[string]bool{"Logger": deps.Logger == nil})
	profiles := profile.New(profile.Deps{
		DB:             deps.DB,
		Media:          deps.Media,
		Now:            deps.Now,
		NicknameNumber: deps.NicknameNumber,
		NewID:          deps.NewID,
		Logger:         deps.Logger,
	})
	buyers := AccountLookup(deps.DB)
	ev := evidence.New(deps.DB, deps.Preservation, deps.Media, buyers, deps.Now, uuid.NewV7)
	restrictions := restriction.New(restriction.Deps{DB: deps.DB, Now: deps.Now})
	return &Module{
		profile:    profiles,
		address:    address.New(address.Deps{DB: deps.DB, NewID: deps.NewID, Now: deps.Now}),
		membership: membership.New(membership.Deps{DB: deps.DB, Now: deps.Now}),
		deletion: deletion.New(deletion.Deps{
			Preservation: deps.Preservation,
			DB:           deps.DB,
			Events:       deps.Events,
			Media:        deps.Media,
			Evidence:     ev,
			Jobs:         deps.Jobs,
			Buyers:       buyers,
			Now:          deps.Now,
		}),
		evidence:    ev,
		restriction: restrictions,
		favorite:    favorite.New(favorite.Deps{DB: deps.DB, Events: deps.Events, Now: deps.Now}),
		follow:      follow.New(follow.Deps{DB: deps.DB, Events: deps.Events, Restrictions: restrictions, Now: deps.Now}),
		block:       block.New(block.Deps{DB: deps.DB, Now: deps.Now}),
		visit:       visit.New(visit.Deps{DB: deps.DB, Now: deps.Now}),
	}
}

type Status = model.Status

type AccountRef = model.AccountRef

type Reference = model.Reference

const MaxLiveAccountsPage = model.MaxLiveAccountsPage

type Gender = model.Gender

type Profile = model.Profile

type UpdateProfileInput = model.UpdateProfileInput

type Display = model.Display

type EvidenceSnapshot = evidence.Snapshot
type EvidenceFreezeInput = evidence.FreezeInput
type EvidenceTarget = evidence.Target
type EvidenceImageUnavailableError = evidence.ImageUnavailableError
type EvidenceContent = evidence.Content
type EvidenceAvatar = evidence.Avatar

type Address = model.Address

type AddressInput = model.AddressInput

type AddressListInput = model.AddressListInput

type AddressPage = model.AddressPage

type AddressCursor = model.AddressCursor

type Cursor = model.Cursor

type ProductCursor = model.ProductCursor

type ProductListInput = model.ProductListInput

type ProductItem = model.ProductItem

type ProductPage = model.ProductPage

type ListInput = model.ListInput

type Item = model.Item

type Page = model.Page

type SubscribersInput = model.SubscribersInput

type Subscriber = model.Subscriber

type SubscriberPage = model.SubscriberPage

type TimeWindow = model.TimeWindow

type SubscriberStats = model.SubscriberStats

const MaxStatsWindows = model.MaxStatsWindows

type AdminStats = model.AdminStats

type Entitlement = model.Entitlement

const (
	Active = model.Active

	PendingDeletion = model.PendingDeletion

	Closed = model.Closed

	Male = model.Male

	Female = model.Female

	Other = model.Other
)

func (module *Module) OnAccountCreated(ctx context.Context, e identity.AccountCreated) error {
	return module.profile.Create(ctx, e.AccountID, e.Name)
}

func (module *Module) Profile(ctx context.Context, accountID ids.AccountID) (Profile, error) {
	return module.profile.Profile(ctx, accountID)
}

func (module *Module) CurrentBuyerID(ctx context.Context, accountID ids.AccountID) (ids.BuyerID, error) {
	return module.profile.CurrentBuyerID(ctx, accountID)
}

func (module *Module) ProfileByBuyerID(ctx context.Context, buyerID ids.BuyerID) (Profile, error) {
	return module.profile.ProfileByBuyerID(ctx, buyerID)
}

func (module *Module) RequireActive(ctx context.Context, buyerID ids.BuyerID) error {
	return module.profile.RequireActive(ctx, buyerID)
}

func (module *Module) RequireNotClosed(ctx context.Context, buyerID ids.BuyerID) error {
	return module.profile.RequireNotClosed(ctx, buyerID)
}

func (module *Module) LockActive(ctx context.Context, buyerID ids.BuyerID) error {
	return module.profile.LockActive(ctx, buyerID)
}

func (module *Module) LockExisting(ctx context.Context, buyerIDs []ids.BuyerID) ([]ids.BuyerID, error) {
	return module.profile.LockExisting(ctx, buyerIDs)
}

func (module *Module) ClosedByAccount(ctx context.Context, accountID ids.AccountID) (closed bool, err error) {
	return module.profile.ClosedByAccount(ctx, accountID)
}

func (module *Module) ListLiveAccounts(ctx context.Context, afterBuyerID ids.BuyerID, limit int) ([]AccountRef, error) {
	return module.profile.ListLiveAccounts(ctx, afterBuyerID, limit)
}

func (module *Module) ListLiveFollowerAccounts(ctx context.Context, storeID ids.StoreID, afterBuyerID ids.BuyerID, limit int, followedBy time.Time) ([]AccountRef, error) {
	return module.follow.ListLiveFollowerAccounts(ctx, storeID, afterBuyerID, limit, followedBy)
}

func (module *Module) CurrentBuyerIDsByAccounts(ctx context.Context, accountIDs []ids.AccountID) (map[ids.AccountID]ids.BuyerID, error) {
	return module.profile.CurrentBuyerIDsByAccounts(ctx, accountIDs)
}

func (module *Module) AccountIDByBuyerID(ctx context.Context, buyerID ids.BuyerID) (ids.AccountID, error) {
	return module.profile.AccountIDByBuyerID(ctx, buyerID)
}

func (module *Module) BatchDisplay(ctx context.Context, buyerIDs []ids.BuyerID) ([]Display, error) {
	return module.profile.BatchDisplay(ctx, buyerIDs)
}

func (module *Module) References(ctx context.Context, accountIDs []ids.AccountID, buyerIDs []ids.BuyerID) ([]Reference, error) {
	return module.profile.References(ctx, accountIDs, buyerIDs)
}

func (module *Module) BatchMeta(ctx context.Context, buyerIDs []ids.BuyerID) ([]Profile, error) {
	return module.profile.BatchMeta(ctx, buyerIDs)
}

func (module *Module) ResolvePrincipals(ctx context.Context, buyerIDs []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error) {
	return module.profile.ResolvePrincipals(ctx, buyerIDs)
}

func (module *Module) BuyerIDsByAccount(ctx context.Context, accountID ids.AccountID) ([]ids.BuyerID, error) {
	return module.profile.BuyerIDsByAccount(ctx, accountID)
}

func (module *Module) UpdateProfile(ctx context.Context, input UpdateProfileInput) (Profile, error) {
	return module.profile.UpdateProfile(ctx, input)
}

func (module *Module) StatsForAdmin(ctx context.Context) (AdminStats, error) {
	return module.profile.StatsForAdmin(ctx)
}

func (module *Module) ListAddresses(ctx context.Context, buyerID ids.BuyerID) ([]Address, error) {
	return module.address.List(ctx, buyerID)
}

func (module *Module) DefaultAddress(ctx context.Context, buyerID ids.BuyerID) (Address, bool, error) {
	return module.address.Default(ctx, buyerID)
}

func (module *Module) PageAddresses(ctx context.Context, input AddressListInput) (AddressPage, error) {
	return module.address.Page(ctx, input)
}

func (module *Module) GetAddress(ctx context.Context, buyerID ids.BuyerID, addressID uuid.UUID) (Address, error) {
	return module.address.Get(ctx, buyerID, addressID)
}

func (module *Module) AddAddress(ctx context.Context, input AddressInput) (Address, error) {
	return module.address.Add(ctx, input)
}

func (module *Module) UpdateAddress(ctx context.Context, input AddressInput) (Address, error) {
	return module.address.Update(ctx, input)
}

func (module *Module) DeleteAddress(ctx context.Context, buyerID ids.BuyerID, addressID uuid.UUID, expectedVersion int64) error {
	return module.address.Delete(ctx, buyerID, addressID, expectedVersion)
}

func (module *Module) AddFavorite(ctx context.Context, buyerID ids.BuyerID, id ids.ProductID) error {
	return module.favorite.Add(ctx, buyerID, id)
}

func (module *Module) RemoveFavorite(ctx context.Context, buyerID ids.BuyerID, id ids.ProductID) error {
	return module.favorite.Remove(ctx, buyerID, id)
}

func (module *Module) CheckFavorite(ctx context.Context, buyerID ids.BuyerID, id ids.ProductID) (bool, error) {
	return module.favorite.Check(ctx, buyerID, id)
}

func (module *Module) Follow(ctx context.Context, buyerID ids.BuyerID, id ids.StoreID) error {
	return module.follow.Add(ctx, buyerID, id)
}

func (module *Module) Unfollow(ctx context.Context, buyerID ids.BuyerID, id ids.StoreID) error {
	return module.follow.Remove(ctx, buyerID, id)
}

func (module *Module) CheckFollow(ctx context.Context, buyerID ids.BuyerID, id ids.StoreID) (bool, error) {
	return module.follow.Check(ctx, buyerID, id)
}

func (module *Module) RecordVisit(ctx context.Context, buyerID ids.BuyerID, id ids.ProductID) error {
	return module.visit.Add(ctx, buyerID, id)
}

func (module *Module) ListFavorites(ctx context.Context, input ProductListInput) (ProductPage, error) {
	return module.favorite.List(ctx, input)
}

func (module *Module) ListFollows(ctx context.Context, input ListInput) (Page, error) {
	return module.follow.List(ctx, input)
}

func (module *Module) ListVisits(ctx context.Context, input ProductListInput) (ProductPage, error) {
	return module.visit.List(ctx, input)
}

func (module *Module) FavoriteCount(ctx context.Context, buyerID ids.BuyerID) (int64, error) {
	return module.favorite.Count(ctx, buyerID)
}

func (module *Module) FollowCount(ctx context.Context, buyerID ids.BuyerID) (int64, error) {
	return module.follow.Count(ctx, buyerID)
}

func (module *Module) FavoritedProductIDs(ctx context.Context, buyerID ids.BuyerID) ([]ids.ProductID, error) {
	return module.favorite.IDs(ctx, buyerID)
}

func (module *Module) FollowedStoreIDs(ctx context.Context, buyerID ids.BuyerID) ([]ids.StoreID, error) {
	return module.follow.IDs(ctx, buyerID)
}

func (module *Module) ClearVisits(ctx context.Context, buyerID ids.BuyerID) error {
	return module.visit.Clear(ctx, buyerID)
}

func (module *Module) BatchCheckFavorites(ctx context.Context, buyerID ids.BuyerID, ids []ids.ProductID) (map[ids.ProductID]bool, error) {
	return module.favorite.BatchCheck(ctx, buyerID, ids)
}

func (module *Module) BatchCheckFollows(ctx context.Context, buyerID ids.BuyerID, ids []ids.StoreID) (map[ids.StoreID]bool, error) {
	return module.follow.BatchCheck(ctx, buyerID, ids)
}

func (module *Module) Subscribers(ctx context.Context, input SubscribersInput) (SubscriberPage, error) {
	return module.follow.Subscribers(ctx, input)
}

func (module *Module) SubscriberCounts(ctx context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]int64, error) {
	return module.follow.SubscriberCounts(ctx, storeIDs)
}

func (module *Module) SubscriberStats(ctx context.Context, storeID ids.StoreID, windows []TimeWindow) (SubscriberStats, error) {
	return module.follow.SubscriberStats(ctx, storeID, windows)
}

func (module *Module) Entitlement(ctx context.Context, buyerID ids.BuyerID) (Entitlement, error) {
	return module.membership.Entitlement(ctx, buyerID)
}

func (module *Module) LockForDeletion(ctx context.Context, buyerID ids.BuyerID) error {
	return module.deletion.Lock(ctx, buyerID)
}

func (module *Module) BeginDeletion(ctx context.Context, buyerID ids.BuyerID) error {
	return module.deletion.BeginDeletion(ctx, buyerID)
}

func (module *Module) CloseForDeletion(ctx context.Context, buyerID ids.BuyerID) error {
	return module.deletion.CloseForDeletion(ctx, buyerID)
}

func (module *Module) OnAccountErasable(ctx context.Context, e identity.AccountErasable) error {
	return module.deletion.OnAccountErasable(ctx, e)
}

func (module *Module) EraseBuyer(ctx context.Context, buyerID ids.BuyerID) error {
	return module.deletion.Erase(ctx, buyerID)
}

func (module *Module) CleanupPII(ctx context.Context) error { return module.deletion.CleanupPII(ctx) }

func (module *Module) LockReportEvidenceTarget(ctx context.Context, in EvidenceFreezeInput) (EvidenceTarget, error) {
	return module.evidence.LockTarget(ctx, in)
}

func (module *Module) FreezeReportEvidence(ctx context.Context, target EvidenceTarget, caseID ids.CaseID) (EvidenceSnapshot, error) {
	return module.evidence.FreezeReport(ctx, target, caseID)
}

func (module *Module) EvidenceSnapshotsByIDs(ctx context.Context, ids []uuid.UUID) ([]EvidenceSnapshot, error) {
	return module.evidence.SnapshotsByIDs(ctx, ids)
}

func (module *Module) HoldEvidenceSnapshot(ctx context.Context, id uuid.UUID, holderKind string, holderID uuid.UUID) error {
	return module.evidence.HoldEvidenceSnapshot(ctx, id, holderKind, holderID)
}

func (module *Module) CleanupEvidence(ctx context.Context) (int64, error) {
	return module.evidence.Cleanup(ctx)
}

func (module *Module) AddWorkers(workers *river.Workers) {
	module.deletion.AddWorkers(workers)
	evidence.AddWorkers(workers, module.evidence)
}

func (module *Module) PeriodicJobs() []*river.PeriodicJob {
	return append(module.deletion.PeriodicJobs(), evidence.PeriodicJobs()...)
}

type RestrictInput = model.RestrictInput

type CurrentRestriction = model.CurrentRestriction

func (module *Module) CurrentRestriction(ctx context.Context, accountID ids.AccountID) (CurrentRestriction, bool, error) {
	return module.restriction.Current(ctx, accountID)
}

func (module *Module) RestrictBuyer(ctx context.Context, in RestrictInput) error {
	return module.restriction.Restrict(ctx, in)
}

func (module *Module) RescheduleRestriction(ctx context.Context, buyerID ids.BuyerID, measureID ids.MeasureID, endsAt *time.Time) error {
	return module.restriction.Reschedule(ctx, buyerID, measureID, endsAt)
}

func (module *Module) LiftRestriction(ctx context.Context, buyerID ids.BuyerID, measureID ids.MeasureID, at time.Time) error {
	return module.restriction.Lift(ctx, buyerID, measureID, at)
}

func (module *Module) RequireUnrestricted(ctx context.Context, buyerID ids.BuyerID) error {
	return module.restriction.Require(ctx, buyerID)
}

func (module *Module) RequireAccountUnrestricted(ctx context.Context, accountID ids.AccountID) error {
	return module.restriction.RequireAccount(ctx, accountID)
}

func (module *Module) AccountRestricted(ctx context.Context, accountID ids.AccountID) (bool, error) {
	return module.restriction.AccountRestricted(ctx, accountID)
}

func StatusValues() []Status { return model.StatusValues() }

func GenderValues() []Gender { return model.GenderValues() }

const MaxBatchSize = model.MaxBatchSize

const MaxAddresses = model.MaxAddresses

type BlockedBuyerCursor = model.BlockedBuyerCursor

type BlockedBuyerListInput = model.BlockedBuyerListInput

type BlockedBuyerItem = model.BlockedBuyerItem

type BlockedBuyerPage = model.BlockedBuyerPage

type BlockedStoreCursor = model.BlockedStoreCursor

type BlockedStoreListInput = model.BlockedStoreListInput

type BlockedStoreItem = model.BlockedStoreItem

type BlockedStorePage = model.BlockedStorePage

func (module *Module) BlockBuyer(ctx context.Context, buyerID, targetBuyerID ids.BuyerID) (bool, error) {
	return module.block.AddBuyer(ctx, buyerID, targetBuyerID)
}

func (module *Module) UnblockBuyer(ctx context.Context, buyerID, targetBuyerID ids.BuyerID) (bool, error) {
	return module.block.RemoveBuyer(ctx, buyerID, targetBuyerID)
}

func (module *Module) BlockStore(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID) (bool, error) {
	return module.block.AddStore(ctx, buyerID, storeID)
}

func (module *Module) UnblockStore(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID) (bool, error) {
	return module.block.RemoveStore(ctx, buyerID, storeID)
}

func (module *Module) ListBlockedBuyers(ctx context.Context, input BlockedBuyerListInput) (BlockedBuyerPage, error) {
	return module.block.ListBuyers(ctx, input)
}

func (module *Module) ListBlockedStores(ctx context.Context, input BlockedStoreListInput) (BlockedStorePage, error) {
	return module.block.ListStores(ctx, input)
}

func (module *Module) IsBlockingStore(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID) (bool, error) {
	return module.block.IsBlockingStore(ctx, buyerID, storeID)
}

func (module *Module) IsBlockedBetween(ctx context.Context, buyerA, buyerB ids.BuyerID) (bool, error) {
	return module.block.IsBlockedBetween(ctx, buyerA, buyerB)
}

func AccountLookup(database *db.DB) func(context.Context, []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error) {
	return profile.AccountLookup(database)
}
