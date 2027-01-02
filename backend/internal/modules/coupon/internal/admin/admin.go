package admin

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/campaign"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/voucher"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const (
	auditCampaign    = "coupon_campaign"
	auditVoucher     = "coupon_voucher"
	auditSellerQuota = "coupon_seller_quota"
)

type Audit interface {
	Record(ctx context.Context, e adminaudit.Entry) error
}

type Buyers interface {
	Existing(ctx context.Context, ids []ids.BuyerID) ([]ids.BuyerID, error)
}

type Deps struct {
	DB       *db.DB
	Audit    Audit
	Campaign *campaign.Service
	Voucher  *voucher.Service
	Buyers   Buyers
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) record(ctx context.Context, actor adminaudit.Actor, targetType, targetID string, detail map[string]any) error {
	return s.d.Audit.Record(ctx, adminaudit.Entry{Actor: actor, TargetType: targetType, TargetID: targetID, Detail: detail})
}

func uniqueBuyers(ctx context.Context, field string, raw []ids.BuyerID, limit int) (out []ids.BuyerID, index []int, err error) {
	if len(raw) > limit {
		return nil, nil, model.Invalid(ctx, field, model.InvalidBuyerCountInvalid)
	}
	seen := make(map[ids.BuyerID]struct{}, len(raw))
	out, index = make([]ids.BuyerID, 0, len(raw)), make([]int, 0, len(raw))
	for i, id := range raw {
		if id.IsZero() {
			return nil, nil, model.Invalid(ctx, apperr.IndexedField(field, i), model.InvalidIDPositive)
		}
		if _, dup := seen[id]; !dup {
			seen[id] = struct{}{}
			out, index = append(out, id), append(index, i)
		}
	}
	return out, index, nil
}

func (s *Service) requireBuyers(ctx context.Context, field string, buyerIDs []ids.BuyerID, index []int) error {
	if len(buyerIDs) == 0 {
		return nil
	}
	existing, err := s.d.Buyers.Existing(ctx, buyerIDs)
	if err != nil {
		return err
	}
	have := make(map[ids.BuyerID]struct{}, len(existing))
	for _, id := range existing {
		have[id] = struct{}{}
	}
	for i, id := range buyerIDs {
		if _, ok := have[id]; !ok {
			return model.Invalid(ctx, apperr.IndexedField(field, index[i]), model.InvalidBuyerNotFound)
		}
	}
	return nil
}

func (s *Service) CreateCampaign(ctx context.Context, actor adminaudit.Actor, in campaign.CreateInput) (model.Campaign, error) {
	in.Issuer = model.Issuer{AdminID: actor.AdminID}
	if !in.StoreID.IsZero() {
		return model.Campaign{}, model.Invalid(ctx, "StoreID", model.InvalidStoreOrTargetInvalid)
	}
	if in.TargetType == model.TargetDesignated && len(in.TargetBuyers) > 0 && len(in.TargetBuyers) <= model.MaxTargetBuyers {
		ids, index, err := uniqueBuyers(ctx, "TargetBuyers", in.TargetBuyers, model.MaxTargetBuyers)
		if err != nil {
			return model.Campaign{}, err
		}
		if err := s.requireBuyers(ctx, "TargetBuyers", ids, index); err != nil {
			return model.Campaign{}, err
		}
	}
	var out model.Campaign
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		c, err := s.d.Campaign.Create(ctx, in)
		if err != nil {
			return err
		}
		out = c
		return s.record(ctx, actor, auditCampaign, c.ID.String(), map[string]any{
			"title": c.Title, "target_type": string(c.TargetType), "total_limit": c.TotalLimit,
		})
	})
	return out, err
}

func (s *Service) PublishCampaign(ctx context.Context, actor adminaudit.Actor, id uuid.UUID) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if err := s.d.Campaign.PublishPlatform(ctx, id); err != nil {
			return err
		}
		return s.record(ctx, actor, auditCampaign, id.String(), nil)
	})
}

func (s *Service) EndCampaign(ctx context.Context, actor adminaudit.Actor, in campaign.EndInput) (campaign.EndResult, error) {
	reason, err := model.NormalizeReason(ctx, in.Reason)
	if err != nil {
		return campaign.EndResult{}, err
	}
	in.AdminID, in.StoreID, in.PlatformOnly, in.Reason = actor.AdminID, ids.StoreID{}, true, reason
	var out campaign.EndResult
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		res, err := s.d.Campaign.End(ctx, in)
		if err != nil {
			return err
		}
		out = res
		return s.record(ctx, actor, auditCampaign, in.CampaignID.String(), map[string]any{"voided_vouchers": res.Voided, "reason": reason})
	})
	return out, err
}

func (s *Service) Issue(ctx context.Context, actor adminaudit.Actor, in voucher.IssueInput) (voucher.IssueResult, error) {
	in.AdminID = actor.AdminID
	buyers, index, err := uniqueBuyers(ctx, "BuyerIDs", in.BuyerIDs, model.MaxIssueRequestBuyers)
	if err != nil {
		return voucher.IssueResult{}, err
	}
	if len(buyers) == 0 || len(buyers) > model.MaxIssueBatch {
		return voucher.IssueResult{}, model.Invalid(ctx, "BuyerIDs", model.InvalidBuyerCountInvalid)
	}
	if err := s.requireBuyers(ctx, "BuyerIDs", buyers, index); err != nil {
		return voucher.IssueResult{}, err
	}
	in.BuyerIDs = buyers
	var out voucher.IssueResult
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		res, err := s.d.Voucher.Issue(ctx, in)
		if err != nil {
			return err
		}
		out = res
		return s.record(ctx, actor, auditCampaign, in.CampaignID.String(), map[string]any{
			"granted_buyers": len(in.BuyerIDs), "issued": res.Issued, "already_held": res.AlreadyHeld,
		})
	})
	return out, err
}

func (s *Service) VoidVoucher(ctx context.Context, actor adminaudit.Actor, in voucher.VoidInput) error {
	in.AdminID = actor.AdminID
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if err := s.d.Voucher.Void(ctx, in); err != nil {
			return err
		}
		return s.record(ctx, actor, auditVoucher, in.VoucherID.String(), map[string]any{"reason": in.Reason})
	})
}

func (s *Service) SetSellerQuota(ctx context.Context, actor adminaudit.Actor, storeID ids.StoreID, maxCount int32) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if err := s.d.Campaign.SetQuota(ctx, storeID, maxCount); err != nil {
			return err
		}
		return s.record(ctx, actor, auditSellerQuota, storeID.String(), map[string]any{"max_count": maxCount})
	})
}
