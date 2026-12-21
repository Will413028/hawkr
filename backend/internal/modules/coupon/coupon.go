package coupon

import (
	"context"
	"embed"
	"io/fs"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/admin"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/campaign"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/expiry"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/membership"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/purge"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/qualify"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/read"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/voucher"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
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
	DB         *db.DB
	StoreFacts StoreFacts
	Buyers     Buyers

	Events *events.Bus

	ExpiryBatchSize int32

	NewID func() uuid.UUID

	Now func() time.Time
}

type (
	Campaign       = model.Campaign
	Voucher        = model.Voucher
	DiscountType   = model.DiscountType
	TargetType     = model.TargetType
	CampaignStatus = model.CampaignStatus
	VoucherStatus  = model.VoucherStatus
	Origin         = model.Origin
	SourceType     = model.SourceType
	Issuer         = model.Issuer
	CampaignSpec   = model.CampaignSpec
	Reason         = model.Reason

	CreateCampaignInput = campaign.CreateInput
	EndCampaignInput    = campaign.EndInput
	EndCampaignResult   = campaign.EndResult

	ClaimResult        = voucher.ClaimResult
	IssueInput         = voucher.IssueInput
	IssueResult        = voucher.IssueResult
	CompensationInput  = voucher.CompensationInput
	CompensationResult = voucher.CompensationResult
	LockInput          = voucher.LockInput
	LockResult         = voucher.LockResult
	OrderShare         = qualify.OrderShare
	OrderDiscount      = qualify.OrderDiscount
	RedeemResult       = voucher.RedeemResult
	ReleaseResult      = voucher.ReleaseResult
	VoidVoucherInput   = voucher.VoidInput

	Checkout           = read.Checkout
	Cursor             = read.Cursor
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

	TargetAll          = model.TargetAll
	TargetMember       = model.TargetMember
	TargetDesignated   = model.TargetDesignated
	TargetCompensation = model.TargetCompensation

	StatusDraft  = model.StatusDraft
	StatusActive = model.StatusActive
	StatusEnded  = model.StatusEnded

	VoucherAvailable = model.VoucherAvailable
	VoucherLocked    = model.VoucherLocked
	VoucherRedeemed  = model.VoucherRedeemed
	VoucherVoided    = model.VoucherVoided

	OriginClaim        = model.OriginClaim
	OriginGrant        = model.OriginGrant
	OriginCompensation = model.OriginCompensation

	SourceAftersalesCase = model.SourceAftersalesCase

	DefaultPageSize = read.DefaultPageSize
	MaxPageSize     = read.MaxPageSize

	MaxIssueBatch         = model.MaxIssueBatch
	MaxIssueRequestBuyers = model.MaxIssueRequestBuyers
	MaxTargetBuyers       = model.MaxTargetBuyers
	MaxOrderNoLen         = model.MaxOrderNoLen
	MaxOrderAmount        = model.MaxOrderAmount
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
	member      *membership.Service
	purge       *purge.Service
}

func New(d Deps) *Module {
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
		expiry:      expiry.New(expiry.Deps{DB: d.DB, Events: d.Events, NewID: d.NewID, Now: d.Now, BatchSize: d.ExpiryBatchSize}),
		expiryReady: d.Events != nil,
		member:      membership.New(membership.Deps{DB: d.DB, Buyers: d.Buyers, Now: d.Now}),
		purge:       purge.New(purge.Deps{DB: d.DB, Now: d.Now}),
	}
}

func (m *Module) CreateCampaign(ctx context.Context, in CreateCampaignInput) (Campaign, error) {
	if in.Issuer.StoreID > 0 {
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

func (m *Module) PublishCampaign(ctx context.Context, id uuid.UUID) error {
	return m.campaign.Publish(ctx, id)
}

func (m *Module) EndCampaign(ctx context.Context, in EndCampaignInput) (EndCampaignResult, error) {
	return m.campaign.End(ctx, in)
}

func (m *Module) SetSellerQuota(ctx context.Context, storeID int64, maxCount int32) error {
	return m.campaign.SetQuota(ctx, storeID, maxCount)
}

func (m *Module) Claim(ctx context.Context, campaignID uuid.UUID, buyerID int64) (ClaimResult, error) {
	return m.voucher.Claim(ctx, campaignID, buyerID)
}

func (m *Module) Issue(ctx context.Context, in IssueInput) (IssueResult, error) {
	return m.voucher.Issue(ctx, in)
}

func (m *Module) IssueCompensation(ctx context.Context, in CompensationInput) (CompensationResult, error) {
	return m.voucher.IssueCompensation(ctx, in)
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

func (m *Module) VoucherForCampaign(ctx context.Context, buyerID int64, campaignID uuid.UUID) (Voucher, error) {
	return m.voucher.ForCampaign(ctx, buyerID, campaignID)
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

func (m *Module) GetSellerCampaign(ctx context.Context, storeID int64, id uuid.UUID) (CampaignDetail, error) {
	return m.read.GetSellerCampaign(ctx, storeID, id)
}

func (m *Module) GetVoucher(ctx context.Context, buyerID int64, id uuid.UUID) (VoucherView, error) {
	return m.read.GetVoucher(ctx, buyerID, id)
}

func (m *Module) AddWorkers(workers *river.Workers) {
	if !m.expiryReady {
		panic("coupon：到期提醒需要 Deps.Events")
	}
	expiry.AddWorkers(workers, m.expiry)
}

func (m *Module) PeriodicJobs() []*river.PeriodicJob {
	if !m.expiryReady {
		panic("coupon：到期提醒需要 Deps.Events")
	}
	return expiry.PeriodicJobs()
}

func (m *Module) RunExpiryReminder(ctx context.Context) (int, error) { return m.expiry.Run(ctx) }

func (m *Module) RecordOrderCompleted(ctx context.Context, storeID, buyerID int64) (recorded bool, err error) {
	return m.member.Record(ctx, storeID, buyerID)
}

func (m *Module) OnBuyerDeleted(ctx context.Context, e buyer.BuyerDeleted) error {
	return m.purge.EraseBuyer(ctx, e.BuyerID)
}
