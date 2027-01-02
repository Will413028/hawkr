package coupon

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/qualify"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (m *Module) AdminCreateCampaign(ctx context.Context, actor adminaudit.Actor, in CreateCampaignInput) (Campaign, error) {
	return m.admin.CreateCampaign(ctx, actor, in)
}

func (m *Module) AdminPublishCampaign(ctx context.Context, actor adminaudit.Actor, id ids.CampaignID) error {
	return m.admin.PublishCampaign(ctx, actor, id)
}

func (m *Module) AdminEndCampaign(ctx context.Context, actor adminaudit.Actor, in EndCampaignInput) (EndCampaignResult, error) {
	return m.admin.EndCampaign(ctx, actor, in)
}

func (m *Module) AdminIssue(ctx context.Context, actor adminaudit.Actor, in IssueInput) (IssueResult, error) {
	return m.admin.Issue(ctx, actor, in)
}

func (m *Module) AdminVoidVoucher(ctx context.Context, actor adminaudit.Actor, in VoidVoucherInput) error {
	return m.admin.VoidVoucher(ctx, actor, in)
}

func (m *Module) AdminSetSellerQuota(ctx context.Context, actor adminaudit.Actor, storeID ids.StoreID, maxCount int32) error {
	if storeID.IsZero() {
		return model.Invalid(ctx, "StoreID", model.InvalidStoreInvalid)
	}
	if _, err := qualify.RequireStoreExists(ctx, m.storeFacts, storeID); err != nil {
		return err
	}
	return m.admin.SetSellerQuota(ctx, actor, storeID, maxCount)
}

func (m *Module) AdminGetSellerQuota(ctx context.Context, storeID ids.StoreID) (int32, error) {
	return m.read.GetSellerQuota(ctx, storeID)
}

func (m *Module) AdminListCampaigns(ctx context.Context, in AdminListInput) (AdminCampaignPage, error) {
	return m.read.ListCampaigns(ctx, in)
}

func (m *Module) AdminGetCampaign(ctx context.Context, id ids.CampaignID) (CampaignDetail, error) {
	return m.read.GetCampaign(ctx, id)
}
