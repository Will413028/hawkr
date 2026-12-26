package httpapi

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

type appSanctions interface {
	AccountMeasures(context.Context, moderation.AccountMeasureListInput) (moderation.MeasurePage, error)
	AccountMeasure(ctx context.Context, accountID int64, measureID uuid.UUID) (moderation.Measure, error)
	SubmitAppeal(context.Context, moderation.SubmitAppealInput) (moderation.Measure, error)
	RequestRemediation(context.Context, moderation.RequestRemediationInput) (moderation.Measure, error)
	AccountInquiries(context.Context, moderation.AccountInquiryListInput) (moderation.SellerInquiryPage, error)
	AccountInquiry(ctx context.Context, accountID int64, inquiryID uuid.UUID) (moderation.SellerInquiry, error)
	ReplyToInquiry(context.Context, moderation.ReplyToInquiryInput) (moderation.SellerInquiry, error)
}

type sellerAppModule struct {
	*seller.Module
	appSanctions
}

type adminSanctions interface {
	StoreWithActiveMeasures(ctx context.Context, storeID int64) (moderation.StoreMeasures, error)
}

type sellerAdminModule struct {
	*seller.Module
	adminSanctions
}

type storeReports interface {
	BuyerReports(ctx context.Context, in moderation.BuyerReportListInput) (moderation.StoreReportPage, error)
}

type moderationStores struct {
	*seller.Module
	storeReports
}
