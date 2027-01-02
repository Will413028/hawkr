package campaign

import (
	"context"
	"errors"
	"math"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/rows"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/money"
)

type Deps struct {
	DB    *db.DB
	NewID func() uuid.UUID
	Now   func() time.Time
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

type CreateInput struct {
	model.CampaignSpec
	TargetType model.TargetType
	StoreID    ids.StoreID
	Currency   string

	TotalLimit int32
	Issuer     model.Issuer

	TargetBuyers []ids.BuyerID
}

func validateCreateInput(ctx context.Context, in CreateInput) (string, []ids.BuyerID, bool, error) {
	title, err := in.Validate(ctx)
	if err != nil {
		return "", nil, false, err
	}
	if !in.Issuer.Valid() {
		return "", nil, false, model.Invalid(ctx, "Issuer", model.InvalidIssuerInvalid)
	}
	if in.TotalLimit < 0 {
		return "", nil, false, model.Invalid(ctx, "TotalLimit", model.InvalidTotalLimitNegative)
	}
	if len(in.TargetBuyers) > model.MaxTargetBuyers {
		return "", nil, false, model.Invalid(ctx, "StoreID", model.InvalidStoreOrTargetInvalid)
	}
	seller := !in.Issuer.StoreID.IsZero()
	if !seller && !in.StoreID.IsZero() {
		return "", nil, false, model.Invalid(ctx, "StoreID", model.InvalidStoreOrTargetInvalid)
	}
	switch in.TargetType {
	case model.TargetAll, model.TargetDesignated:
	case model.TargetMember:
		if !seller {
			return "", nil, false, model.Invalid(ctx, "TargetType", model.InvalidAdminMemberTarget)
		}
	default:
		return "", nil, false, model.Invalid(ctx, "TargetType", model.InvalidTargetTypeInvalid)
	}
	if in.TargetType != model.TargetDesignated && len(in.TargetBuyers) > 0 {
		return "", nil, false, model.Invalid(ctx, "TargetBuyers", model.InvalidTargetListOnlyDesignated)
	}
	buyers, err := model.PositiveUnique(ctx, "TargetBuyers", in.TargetBuyers)
	if err != nil {
		return "", nil, false, err
	}
	if seller && in.TargetType == model.TargetDesignated && len(buyers) == 0 {
		return "", nil, false, model.Invalid(ctx, "TargetBuyers", model.InvalidDesignatedNeedsBuyers)
	}
	if seller && !in.StoreID.IsZero() && in.StoreID != in.Issuer.StoreID {
		return "", nil, false, model.Invalid(ctx, "StoreID", model.InvalidOwnStoreOnly)
	}
	if !money.Accepted(in.Currency) {
		return "", nil, false, model.Invalid(ctx, "Currency", model.InvalidCurrencyUnsupported)
	}
	return title, buyers, seller, nil
}

func (s *Service) Create(ctx context.Context, in CreateInput) (model.Campaign, error) {
	title, buyers, seller, err := validateCreateInput(ctx, in)
	if err != nil {
		return model.Campaign{}, err
	}

	now := s.d.Now()
	if !in.EndAt.After(now) {
		return model.Campaign{}, model.Invalid(ctx, "EndAt", model.InvalidEndInPast)
	}
	p := store.InsertCampaignParams{
		ID: ids.New[ids.CampaignID](s.d.NewID), Title: title, DiscountType: string(in.DiscountType), ThresholdAmount: in.ThresholdAmount, Currency: in.Currency,
		TargetType: string(in.TargetType), StartAt: in.StartAt, EndAt: in.EndAt, Status: string(model.StatusDraft), Now: now,
	}
	if in.DiscountType == model.DiscountCash {
		p.DiscountAmount = &in.DiscountAmount
	} else {
		p.DiscountPercent = &in.DiscountPercent
		p.MaxDiscountAmount = &in.MaxDiscountAmount
	}
	if in.TotalLimit > 0 {
		p.TotalLimit = &in.TotalLimit
	}
	if seller {
		p.IssuerType = "SELLER"
		p.IssuerStoreID = &in.Issuer.StoreID
		p.StoreID = &in.Issuer.StoreID
		p.Status = string(model.StatusActive)
	} else {
		p.IssuerType = "ADMIN"
		p.IssuerAdminID = &in.Issuer.AdminID
		if !in.StoreID.IsZero() {
			p.StoreID = &in.StoreID
		}
	}
	var out model.Campaign
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		if seller {
			if err := s.checkQuota(ctx, q, in.Issuer.StoreID, now); err != nil {
				return err
			}
		}
		if err := q.InsertCampaign(ctx, p); err != nil {
			return err
		}
		if len(buyers) > 0 {
			if _, err := q.InsertTargetAccounts(ctx, store.InsertTargetAccountsParams{CampaignID: p.ID, BuyerIds: ids.UUIDs(buyers), Now: now}); err != nil {
				return err
			}
		}
		row, err := q.GetCampaign(ctx, p.ID)
		if err != nil {
			return err
		}
		out = rows.Campaign(row)
		return nil
	})
	return out, err
}

func (s *Service) checkQuota(ctx context.Context, q *store.Queries, storeID ids.StoreID, now time.Time) error {
	if err := q.InsertQuotaIfAbsent(ctx, store.InsertQuotaIfAbsentParams{StoreID: storeID, Now: now}); err != nil {
		return err
	}
	maxCount, err := q.LockQuota(ctx, storeID)
	if err != nil {
		return err
	}
	active, err := q.CountActiveSellerCampaigns(ctx, store.CountActiveSellerCampaignsParams{StoreID: &storeID, Now: now})
	if err != nil {
		return err
	}
	if active >= int64(maxCount) {
		return model.Precondition(ctx, model.ReasonQuotaExceeded)
	}
	return nil
}

func (s *Service) SetQuota(ctx context.Context, storeID ids.StoreID, maxCount int32) error {
	if storeID.IsZero() {
		return model.Invalid(ctx, "StoreID", model.InvalidStoreInvalid)
	}
	if maxCount < 0 {
		return model.Invalid(ctx, "MaxCount", model.InvalidQuotaInvalid)
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		return s.q(ctx).UpsertQuota(ctx, store.UpsertQuotaParams{StoreID: storeID, MaxCampaignCount: maxCount, Now: s.d.Now()})
	})
}

func (s *Service) Publish(ctx context.Context, id ids.CampaignID) error {
	return s.publish(ctx, id, false)
}

func (s *Service) PublishPlatform(ctx context.Context, id ids.CampaignID) error {
	return s.publish(ctx, id, true)
}

func (s *Service) publish(ctx context.Context, id ids.CampaignID, platformOnly bool) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		now := s.d.Now()
		if platformOnly {
			row, err := q.GetCampaign(ctx, id)
			if errors.Is(err, pgx.ErrNoRows) {
				return model.NotFound(ctx, model.ReasonCampaignNotFound)
			}
			if err != nil {
				return err
			}
			if row.IssuerStoreID != nil {
				return model.NotFound(ctx, model.ReasonCampaignNotFound)
			}
		}
		n, err := q.PublishCampaign(ctx, store.PublishCampaignParams{ID: id, Now: now})
		if err != nil {
			return err
		}
		if n == 1 {
			return nil
		}
		row, err := q.GetCampaign(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return model.NotFound(ctx, model.ReasonCampaignNotFound)
		}
		if err != nil {
			return err
		}
		if model.CampaignStatus(row.Status) == model.StatusDraft && !row.EndAt.After(now) {
			return model.Precondition(ctx, model.ReasonOutsideWindow)
		}
		return model.Precondition(ctx, model.ReasonInvalidStatus)
	})
}

type EndInput struct {
	CampaignID ids.CampaignID

	StoreID ids.StoreID

	AdminID ids.AdminID
	Reason  string

	PlatformOnly bool
}

type EndResult struct {
	Voided int64
}

func (s *Service) End(ctx context.Context, in EndInput) (EndResult, error) {
	reason, err := model.NormalizeReason(ctx, in.Reason)
	if err != nil {
		return EndResult{}, err
	}
	var res EndResult
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		res = EndResult{}
		q := s.q(ctx)
		row, err := q.GetCampaignForUpdate(ctx, in.CampaignID)
		if errors.Is(err, pgx.ErrNoRows) {
			return model.NotFound(ctx, model.ReasonCampaignNotFound)
		}
		if err != nil {
			return err
		}
		if !in.StoreID.IsZero() && (row.IssuerStoreID == nil || *row.IssuerStoreID != in.StoreID) {
			return model.NotFound(ctx, model.ReasonCampaignNotFound)
		}
		if in.PlatformOnly && row.IssuerStoreID != nil {
			return model.NotFound(ctx, model.ReasonCampaignNotFound)
		}
		if model.CampaignStatus(row.Status) == model.StatusEnded {
			return nil
		}
		if model.CampaignStatus(row.Status) != model.StatusActive {
			return model.Precondition(ctx, model.ReasonInvalidStatus)
		}
		now := s.d.Now()
		if n, err := q.EndCampaign(ctx, store.EndCampaignParams{ID: in.CampaignID, Now: rows.TimePtr(now)}); err != nil {
			return err
		} else if n != 1 {
			return errors.New("coupon：結束活動沒有更新任何列")
		}
		res.Voided, err = q.VoidAvailableVouchers(ctx, store.VoidAvailableVouchersParams{CampaignID: in.CampaignID, Now: rows.TimePtr(now)})
		if err != nil {
			return err
		}
		voided := int32(min(res.Voided, math.MaxInt32)) //nolint:gosec // 夾在 int32 範圍內
		log := store.InsertLogParams{CampaignID: in.CampaignID, Action: "END_CAMPAIGN", VoidedCount: &voided, Now: now}
		if !in.AdminID.IsZero() {
			log.OperatorAdminID = &in.AdminID
		}
		if !in.StoreID.IsZero() {
			log.OperatorStoreID = &in.StoreID
		}
		if reason != "" {
			log.Reason = &reason
		}
		return q.InsertLog(ctx, log)
	})
	return res, err
}
