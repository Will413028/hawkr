package seller

import (
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type StoreAction = model.StoreAction

const (
	StoreActionCreateMeasure = model.StoreActionCreateMeasure
	StoreActionDelegate      = model.StoreActionDelegate
	StoreActionApproveKYC    = model.StoreActionApproveKYC
	StoreActionRejectKYC     = model.StoreActionRejectKYC
	StoreActionRequeryKYC    = model.StoreActionRequeryKYC
)

type StoreActionUnavailableReason = model.StoreActionUnavailableReason

func StoreActionUnavailableReasonValues() []StoreActionUnavailableReason {
	return model.StoreActionUnavailableReasonValues()
}

func StoreActionValues() []StoreAction { return model.StoreActionValues() }

func StoreActionUnavailableText(r StoreActionUnavailableReason, a StoreAction) uitext.Message {
	return model.StoreActionUnavailableText(r, a)
}

const (
	StoreReasonKYCNotSubmitted      = model.StoreReasonKYCNotSubmitted
	StoreReasonKYCNotBusiness       = model.StoreReasonKYCNotBusiness
	StoreReasonStoreClosed          = model.StoreReasonStoreClosed
	StoreReasonStorePendingDeletion = model.StoreReasonStorePendingDeletion
	StoreReasonAccountSuspended     = model.StoreReasonAccountSuspended
)
