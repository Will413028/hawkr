package coupon

import (
	"context"
	"embed"
	"io/fs"
	"slices"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"log/slog"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/admin"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/campaign"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/expiry"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/purge"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/qualify"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/read"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/voucher"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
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
	Logger *slog.Logger

	DB     *db.DB
	Stores *seller.Module
	Buyers *buyer.Module

	Events *events.Bus

	Jobs *jobs.Client

	NewID func() uuid.UUID

	Now          func() time.Time
	Preservation *preservation.Module
}

type ports struct {
	Logger *slog.Logger

	DB         *db.DB
	StoreFacts qualify.StoreFacts
	Buyers     voucher.Buyers

	Events *events.Bus

	Jobs    jobs.Enqueuer
	Parties retention.PartyAccounts

	ExpiryBatchSize int32

	NewID func() uuid.UUID

	Now          func() time.Time
	Preservation *preservation.Module
}

type (
	Campaign       = model.Campaign
	Voucher        = model.Voucher
	DiscountType   = model.DiscountType
	TargetType     = model.TargetType
	CampaignStatus = model.CampaignStatus
	VoucherStatus  = model.VoucherStatus
	Origin         = model.Origin
	Issuer         = model.Issuer
	CampaignSpec   = model.CampaignSpec
	Reason         = model.Reason
	MemberStores   = model.MemberStores

	CreateCampaignInput = campaign.CreateInput
	EndCampaignInput    = campaign.EndInput
	EndCampaignResult   = campaign.EndResult

	ClaimResult      = voucher.ClaimResult
	IssueInput       = voucher.IssueInput
	IssueResult      = voucher.IssueResult
	LockInput        = voucher.LockInput
	LockResult       = voucher.LockResult
	OrderShare       = qualify.OrderShare
	OrderDiscount    = qualify.OrderDiscount
	RedeemResult     = voucher.RedeemResult
	ReleaseResult    = voucher.ReleaseResult
	VoidVoucherInput = voucher.VoidInput

	Checkout           = read.Checkout
	StoreAmount        = read.StoreAmount
	VoucherCursor      = read.VoucherCursor
	CampaignCursor     = read.CampaignCursor
	VoucherView        = read.VoucherView
	VoucherListInput   = read.VoucherListInput
	VoucherPage        = read.VoucherPage
	ClaimableInput     = read.ClaimableInput
	CampaignPage       = read.CampaignPage
	SellerListInput    = read.SellerListInput
	SellerCampaignPage = read.SellerCampaignPage
	SellerCampaign     = read.SellerCampaign
	CampaignDetail     = read.CampaignDetail
	AdminListInput     = read.AdminListInput
	AdminCampaignPage  = read.AdminCampaignPage
)

const (
	DiscountCash    = model.DiscountCash
	DiscountPercent = model.DiscountPercent

	TargetAll        = model.TargetAll
	TargetMember     = model.TargetMember
	TargetDesignated = model.TargetDesignated

	StatusDraft  = model.StatusDraft
	StatusActive = model.StatusActive
	StatusEnded  = model.StatusEnded

	VoucherAvailable = model.VoucherAvailable
	VoucherLocked    = model.VoucherLocked
	VoucherRedeemed  = model.VoucherRedeemed
	VoucherVoided    = model.VoucherVoided

	OriginClaim = model.OriginClaim
	OriginGrant = model.OriginGrant

	DefaultPageSize = read.DefaultPageSize
	MaxPageSize     = read.MaxPageSize

	MaxIssueBatch         = model.MaxIssueBatch
	MaxIssueRequestBuyers = model.MaxIssueRequestBuyers
	MaxTargetBuyers       = model.MaxTargetBuyers
	MaxOrderNoLen         = model.MaxOrderNoLen
	MaxOrderAmount        = model.MaxOrderAmount
	MaxCheckoutStores     = model.MaxCheckoutStores
	DefaultSellerQuota    = model.DefaultSellerQuota

	ReasonCampaignNotFound          = model.ReasonCampaignNotFound
	ReasonStoreNotFound             = model.ReasonStoreNotFound
	ReasonStoreNotPublic            = model.ReasonStoreNotPublic
	ReasonVoucherNotFound           = model.ReasonVoucherNotFound
	ReasonCampaignNotActive         = model.ReasonCampaignNotActive
	ReasonOutsideWindow             = model.ReasonOutsideWindow
	ReasonNotEligible               = model.ReasonNotEligible
	ReasonStoreSuspended            = model.ReasonStoreSuspended
	ReasonIssueLimitReached         = model.ReasonIssueLimitReached
	ReasonVoucherUnavailable        = model.ReasonVoucherUnavailable
	ReasonVoucherLockedByOtherOrder = model.ReasonVoucherLockedByOtherOrder
	ReasonOrderHoldsAnotherVoucher  = model.ReasonOrderHoldsAnotherVoucher
	ReasonNotApplicableToStore      = model.ReasonNotApplicableToStore
	ReasonBelowThreshold            = model.ReasonBelowThreshold
	ReasonQuotaExceeded             = model.ReasonQuotaExceeded
	ReasonNotDesignated             = model.ReasonNotDesignated
	ReasonInvalidStatus             = model.ReasonInvalidStatus
	ReasonNoVoucherForOrder         = model.ReasonNoVoucherForOrder
	ReasonNoDiscount                = model.ReasonNoDiscount
)

func ReasonOf(err error) Reason { return model.ReasonOf(err) }

type Module struct {
	admin       *admin.Service
	campaign    *campaign.Service
	voucher     *voucher.Service
	read        *read.Service
	storeFacts  qualify.StoreFacts
	expiry      *expiry.Service
	expiryReady bool
	purge       *purge.Service
}

func NewMemberStores(buyerID ids.BuyerID, members []ids.StoreID) MemberStores {
	return model.NewMemberStores(buyerID, members)
}

func New(d Deps) *Module {
	required.Deps("coupon.New", map[string]bool{"DB": d.DB == nil, "Stores": d.Stores == nil, "Buyers": d.Buyers == nil, "Events": d.Events == nil, "Jobs": d.Jobs == nil, "NewID": d.NewID == nil, "Now": d.Now == nil, "Preservation": d.Preservation == nil, "Logger": d.Logger == nil})
	return newModule(portsOf(d))
}

func portsOf(d Deps) ports {
	return ports{
		Logger:       d.Logger,
		Preservation: d.Preservation,
		DB:           d.DB, Events: d.Events, Jobs: d.Jobs, NewID: d.NewID, Now: d.Now,
		StoreFacts: couponStores{d.Stores}, Buyers: couponBuyers{d.Buyers},
		Parties: retention.PartyAccounts{Buyers: buyer.AccountLookup(d.DB), Stores: seller.AccountLookup(d.DB)},
	}
}

func newModule(d ports) *Module {
	if d.DB == nil || d.StoreFacts == nil || d.Buyers == nil || d.NewID == nil || d.Now == nil {
		panic("coupon：DB、StoreFacts、Buyers、NewID 與 Now 是必要的")
	}
	q := qualify.New(qualify.Deps{DB: d.DB, StoreFacts: d.StoreFacts})
	camp := campaign.New(campaign.Deps{DB: d.DB, NewID: d.NewID, Now: d.Now})
	vouch := voucher.New(voucher.Deps{
		DB: d.DB, Qualify: q, Buyers: d.Buyers, StoreFacts: d.StoreFacts,
		NewID: d.NewID, Now: d.Now,
	})
	return &Module{
		admin:       admin.New(admin.Deps{DB: d.DB, Audit: adminaudit.New(d.DB, d.Now), Campaign: camp, Voucher: vouch, Buyers: d.Buyers}),
		campaign:    camp,
		voucher:     vouch,
		storeFacts:  d.StoreFacts,
		read:        read.New(read.Deps{DB: d.DB, Qualify: q, StoreFacts: d.StoreFacts, Now: d.Now}),
		expiry:      expiry.New(expiry.Deps{DB: d.DB, Events: d.Events, NewID: d.NewID, Now: d.Now, BatchSize: d.ExpiryBatchSize, Logger: d.Logger}),
		expiryReady: d.Events != nil,
		purge:       purge.New(purge.Deps{Preservation: d.Preservation, DB: d.DB, Jobs: d.Jobs, Parties: d.Parties, Now: d.Now}),
	}
}

func (m *Module) CreateCampaign(ctx context.Context, in CreateCampaignInput) (Campaign, error) {
	if !in.Issuer.StoreID.IsZero() {
		fact, err := qualify.RequireCampaignStore(ctx, m.storeFacts, in.Issuer.StoreID, true)
		if err != nil {
			return Campaign{}, err
		}
		if in.Currency != fact.Currency {
			return Campaign{}, model.Invalid(ctx, "Currency", model.InvalidCurrencyStoreMismatch)
		}
	}
	c, err := m.campaign.Create(ctx, in)
	return c, err
}

func (m *Module) PublishCampaign(ctx context.Context, id ids.CampaignID) error {
	return m.campaign.Publish(ctx, id)
}

func (m *Module) EndCampaign(ctx context.Context, in EndCampaignInput) (EndCampaignResult, error) {
	return m.campaign.End(ctx, in)
}

func (m *Module) SetSellerQuota(ctx context.Context, storeID ids.StoreID, maxCount int32) error {
	return m.campaign.SetQuota(ctx, storeID, maxCount)
}

func (m *Module) Claim(ctx context.Context, campaignID ids.CampaignID, buyerID ids.BuyerID, members MemberStores) (ClaimResult, error) {
	return m.voucher.Claim(ctx, campaignID, buyerID, members)
}

func (m *Module) Issue(ctx context.Context, in IssueInput) (IssueResult, error) {
	return m.voucher.Issue(ctx, in)
}

func (m *Module) Quote(ctx context.Context, in LockInput) (LockResult, error) {
	return m.voucher.Quote(ctx, in)
}

func (m *Module) Lock(ctx context.Context, in LockInput) (LockResult, error) {
	return m.voucher.Lock(ctx, in)
}

func (m *Module) Redeem(ctx context.Context, orderNo string) (RedeemResult, error) {
	return m.voucher.Redeem(ctx, orderNo)
}

func (m *Module) Release(ctx context.Context, orderNo string) (ReleaseResult, error) {
	return m.voucher.Release(ctx, orderNo)
}

func (m *Module) VoidVoucher(ctx context.Context, in VoidVoucherInput) error {
	return m.voucher.Void(ctx, in)
}

func (m *Module) ListVouchers(ctx context.Context, in VoucherListInput) (VoucherPage, error) {
	return m.read.ListVouchers(ctx, in)
}

func (m *Module) ListClaimable(ctx context.Context, in ClaimableInput) (CampaignPage, error) {
	return m.read.ListClaimable(ctx, in)
}

func (m *Module) ListSellerCampaigns(ctx context.Context, in SellerListInput) (SellerCampaignPage, error) {
	return m.read.ListSellerCampaigns(ctx, in)
}

func (m *Module) GetSellerCampaign(ctx context.Context, storeID ids.StoreID, id ids.CampaignID) (CampaignDetail, error) {
	return m.read.GetSellerCampaign(ctx, storeID, id)
}

func (m *Module) GetVoucher(ctx context.Context, buyerID ids.BuyerID, id ids.VoucherID) (VoucherView, error) {
	return m.read.GetVoucher(ctx, buyerID, id)
}

func (m *Module) AddWorkers(workers *river.Workers) {
	if !m.expiryReady {
		panic("coupon：到期提醒需要 Deps.Events")
	}
	expiry.AddWorkers(workers, m.expiry)
	purge.AddWorkers(workers, m.purge)
}

func (m *Module) PeriodicJobs() []*river.PeriodicJob {
	if !m.expiryReady {
		panic("coupon：到期提醒需要 Deps.Events")
	}
	return slices.Concat(expiry.PeriodicJobs(), purge.PeriodicJobs())
}

func (m *Module) RunExpiryReminder(ctx context.Context) (int, error) { return m.expiry.Run(ctx) }

func (m *Module) OnBuyerDeleted(ctx context.Context, e buyer.BuyerDeleted) error {
	return m.purge.VoidBuyerVouchers(ctx, e.BuyerID)
}

func (m *Module) OnBuyerErasable(ctx context.Context, e buyer.BuyerErasable) error {
	return m.purge.EnqueuePurge(ctx, e.BuyerID)
}

func (m *Module) Purge(ctx context.Context, buyerID ids.BuyerID) error {
	return m.purge.Purge(ctx, buyerID)
}

func (m *Module) SweepPurge(ctx context.Context) (int, error) { return m.purge.Sweep(ctx) }
