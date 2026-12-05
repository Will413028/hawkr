// Package coupon 是 coupon 模組的公開 API：優惠券活動與買家持有的券（領券、指定發放、補償、鎖定、核銷、釋放、作廢、提前結束）。
//
// 職責、擁有的資料與不變量見同目錄的 AGENTS.md。
package coupon

import (
	"context"
	"embed"
	"errors"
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
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

//go:embed db/migrations/*.sql db/migrations/atlas.sum
var migrationFiles embed.FS

// Migrations 回傳本模組的 migration，給 internal/app 登記。
func Migrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "db/migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

// Deps 是模組需要的外部依賴，全部在組裝點提供。
type Deps struct {
	DB             *db.DB
	Stores         Stores
	Buyers         Buyers
	StoreDirectory StoreDirectory
	// Events 是 VoucherExpiring 的發布點；只有到期提醒需要，沒給時 AddWorkers 與 PeriodicJobs 會 panic。
	Events *events.Bus
	// ExpiryBatchSize 是到期提醒每批的券數；0 用預設值。
	ExpiryBatchSize int32
	// NewID 產生活動與券的主鍵，組裝點給 uuid.NewV7（ADR 2026-09-25-row-identity-by-data-kind）。
	NewID func() uuid.UUID
	// Now 是目前時間；測試注入固定值。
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
	StoreState     = admin.StoreState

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

	SourceAftersalesCase    = model.SourceAftersalesCase
	SourceAdminCompensation = model.SourceAdminCompensation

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

// ReasonOf 回傳 err 帶的 coupon 業務原因；沒有時是空字串。
func ReasonOf(err error) Reason { return model.ReasonOf(err) }

// Module 是 coupon 模組。
type Module struct {
	admin       *admin.Service
	campaign    *campaign.Service
	voucher     *voucher.Service
	read        *read.Service
	expiry      *expiry.Service
	expiryReady bool
	member      *membership.Service
	purge       *purge.Service
	directory   StoreDirectory
}

// New 建立模組。
func New(d Deps) *Module {
	if d.DB == nil || d.Stores == nil || d.Buyers == nil || d.StoreDirectory == nil || d.NewID == nil || d.Now == nil {
		panic("coupon：DB、Stores、Buyers、StoreDirectory、NewID 與 Now 是必要的")
	}
	q := qualify.New(qualify.Deps{DB: d.DB, Stores: d.Stores})
	camp := campaign.New(campaign.Deps{DB: d.DB, NewID: d.NewID, Now: d.Now})
	vouch := voucher.New(voucher.Deps{
		DB: d.DB, Qualify: q, Buyers: d.Buyers,
		RequireFirstExposure: func(ctx context.Context, storeID int64) (*seller.StoreCard, error) {
			return checkPublicCard(ctx, d.StoreDirectory, storeID)
		},
		NewID: d.NewID, Now: d.Now,
	})
	return &Module{
		admin:     admin.New(admin.Deps{DB: d.DB, Audit: adminaudit.New(d.DB, d.Now), Campaign: camp, Voucher: vouch, Buyers: d.Buyers, Directory: d.StoreDirectory}),
		campaign:  camp,
		voucher:   vouch,
		directory: d.StoreDirectory,
		read: read.New(read.Deps{DB: d.DB, Qualify: q, StoreExists: func(ctx context.Context, storeID int64) (bool, error) {
			state, err := d.StoreDirectory.StoreState(ctx, storeID)
			return state.Exists, err
		}, Now: d.Now}),
		expiry:      expiry.New(expiry.Deps{DB: d.DB, Events: d.Events, NewID: d.NewID, Now: d.Now, BatchSize: d.ExpiryBatchSize}),
		expiryReady: d.Events != nil,
		member:      membership.New(membership.Deps{DB: d.DB, Buyers: d.Buyers, Now: d.Now}),
		purge:       purge.New(purge.Deps{DB: d.DB, Now: d.Now}),
	}
}

// CreateCampaign 建立活動：賣家的直接 ACTIVE 並檢查配額，admin 的是 DRAFT。
func (m *Module) CreateCampaign(ctx context.Context, in CreateCampaignInput) (Campaign, error) {
	c, _, err := m.CreateCampaignWithStoreState(ctx, in)
	return c, err
}

func (m *Module) CreateCampaignWithStoreState(ctx context.Context, in CreateCampaignInput) (Campaign, StoreState, error) {
	var state StoreState
	if in.Issuer.StoreID > 0 {
		var err error
		state, err = m.directory.StoreState(ctx, in.Issuer.StoreID)
		if err != nil {
			return Campaign{}, StoreState{}, err
		}
		if !state.Exists {
			return Campaign{}, StoreState{}, model.NotFound(ctx, model.ReasonStoreNotFound)
		}
		if state.Closed {
			return Campaign{}, StoreState{}, model.Invalid(ctx, "StoreID", model.InvalidStoreClosed)
		}
		if err := model.RequireFirstExposure(ctx, state.FirstExposed); err != nil {
			return Campaign{}, StoreState{}, err
		}
		if state.Card == nil {
			return Campaign{}, StoreState{}, errors.New("coupon：已公開店家缺少 StoreCard")
		}
	}
	c, err := m.campaign.Create(ctx, in)
	return c, state, err
}

func checkPublicCard(ctx context.Context, directory StoreDirectory, storeID int64) (*seller.StoreCard, error) {
	state, err := directory.StoreState(ctx, storeID)
	if err != nil {
		return nil, err
	}
	if !state.Exists {
		return nil, model.NotFound(ctx, model.ReasonStoreNotFound)
	}
	if err := model.RequireFirstExposure(ctx, state.FirstExposed); err != nil {
		return nil, err
	}
	if state.Card == nil {
		return nil, errors.New("coupon：已公開店家缺少 StoreCard")
	}
	return state.Card, nil
}

// PublishCampaign 把 DRAFT 的活動發布成 ACTIVE。
func (m *Module) PublishCampaign(ctx context.Context, id uuid.UUID) error {
	return m.campaign.Publish(ctx, id)
}

// EndCampaign 提前結束活動：擋新的領取與鎖定、作廢 AVAILABLE 的券，LOCKED 的照常核銷或釋放。
func (m *Module) EndCampaign(ctx context.Context, in EndCampaignInput) (EndCampaignResult, error) {
	return m.campaign.End(ctx, in)
}

// SetSellerQuota 設定店家同時進行的活動數上限。
func (m *Module) SetSellerQuota(ctx context.Context, storeID int64, maxCount int32) error {
	return m.campaign.SetQuota(ctx, storeID, maxCount)
}

// Claim 讓買家領取活動的券；已領過回既有的那張。
func (m *Module) Claim(ctx context.Context, campaignID uuid.UUID, buyerID int64) (ClaimResult, error) {
	return m.voucher.Claim(ctx, campaignID, buyerID)
}

// Issue 對 DESIGNATED 活動指定發放。
func (m *Module) Issue(ctx context.Context, in IssueInput) (IssueResult, error) {
	return m.voucher.Issue(ctx, in)
}

// IssueCompensation 建立補償券；(SourceType, SourceID) 冪等。
func (m *Module) IssueCompensation(ctx context.Context, in CompensationInput) (CompensationResult, error) {
	return m.voucher.IssueCompensation(ctx, in)
}

// Quote 驗券但不鎖，回傳折抵金額；與 Lock 同一組檢查。
func (m *Module) Quote(ctx context.Context, in LockInput) (LockResult, error) {
	return m.voucher.Quote(ctx, in)
}

// Lock 把一張券鎖給一筆訂單；同一筆訂單重送冪等，別的訂單失敗。
func (m *Module) Lock(ctx context.Context, in LockInput) (LockResult, error) {
	return m.voucher.Lock(ctx, in)
}

// Redeem 核銷持有這筆訂單的券；重送冪等。
func (m *Module) Redeem(ctx context.Context, orderNo string) (RedeemResult, error) {
	return m.voucher.Redeem(ctx, orderNo)
}

// Release 釋放持有這筆訂單的券；重送冪等。
func (m *Module) Release(ctx context.Context, orderNo string) (ReleaseResult, error) {
	return m.voucher.Release(ctx, orderNo)
}

// VoucherForCampaign 回傳買家在這個活動持有的券；沒有回 NotFound（ReasonVoucherNotFound）。
func (m *Module) VoucherForCampaign(ctx context.Context, buyerID int64, campaignID uuid.UUID) (Voucher, error) {
	return m.voucher.ForCampaign(ctx, buyerID, campaignID)
}

// VoidVoucher 作廢單張券（admin）。
func (m *Module) VoidVoucher(ctx context.Context, in VoidVoucherInput) error {
	return m.voucher.Void(ctx, in)
}

// ListVouchers 列出買家的券（新到舊）。帶 Checkout 時只回 AVAILABLE 而且現在能用的券，並算預估折抵（與 Lock 同一組檢查）。
func (m *Module) ListVouchers(ctx context.Context, in VoucherListInput) (VoucherPage, error) {
	return m.read.ListVouchers(ctx, in)
}

// ListClaimable 列出買家現在領得到的活動（與 Claim 同一個資格判定）。
func (m *Module) ListClaimable(ctx context.Context, in ClaimableInput) (CampaignPage, error) {
	return m.read.ListClaimable(ctx, in)
}

// ListSellerCampaigns 列出店家自己發的活動，附店家的配額與同時進行中的活動數。
func (m *Module) ListSellerCampaigns(ctx context.Context, in SellerListInput) (SellerCampaignPage, error) {
	return m.read.ListSellerCampaigns(ctx, in)
}

// GetSellerCampaign 讀店家自己的活動明細；不存在與不是這家店的回同一個 NotFound。
func (m *Module) GetSellerCampaign(ctx context.Context, storeID int64, id uuid.UUID) (CampaignDetail, error) {
	return m.read.GetSellerCampaign(ctx, storeID, id)
}

// GetVoucher 讀買家自己的一張券與它的活動；不存在與不是這位買家的回同一個 NotFound。
func (m *Module) GetVoucher(ctx context.Context, buyerID int64, id uuid.UUID) (VoucherView, error) {
	return m.read.GetVoucher(ctx, buyerID, id)
}

// AddWorkers 登記到期提醒的 River worker；沒給 Deps.Events 時 panic。
func (m *Module) AddWorkers(workers *river.Workers) {
	if !m.expiryReady {
		panic("coupon：到期提醒需要 Deps.Events")
	}
	expiry.AddWorkers(workers, m.expiry)
}

// PeriodicJobs 回傳到期提醒的排程（啟動即跑、每小時）；沒給 Deps.Events 時 panic。
func (m *Module) PeriodicJobs() []*river.PeriodicJob {
	if !m.expiryReady {
		panic("coupon：到期提醒需要 Deps.Events")
	}
	return expiry.PeriodicJobs()
}

// RunExpiryReminder 立即處理一次到期提醒並回傳發布的事件數；沒給 Deps.Events 時回錯誤。job 呼叫的是同一個方法。
func (m *Module) RunExpiryReminder(ctx context.Context) (int, error) { return m.expiry.Run(ctx) }

// RecordOrderCompleted 記下買家在該店有完成的訂單（MEMBER 資格的消費紀錄投影，只給 legacy/couponconsumer）。recorded 為 false 表示重放。
func (m *Module) RecordOrderCompleted(ctx context.Context, storeID, buyerID int64) (recorded bool, err error) {
	return m.member.Record(ctx, storeID, buyerID)
}

// OnBuyerDeleted 是買家關閉時同 transaction 的訂閱者（單體規則 4 的原子狀態變更，D8）：作廢該買家 AVAILABLE 的券、刪除指定名單與消費紀錄投影。
// 冪等；只動 coupon 自己的列。鎖的順序 identity → buyer → seller → coupon：accountdeletion 在派發事件之前先鎖完買家與店家。
func (m *Module) OnBuyerDeleted(ctx context.Context, e buyer.BuyerDeleted) error {
	return m.purge.EraseBuyer(ctx, e.BuyerID)
}
