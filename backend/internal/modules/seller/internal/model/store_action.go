package model

import (
	"fmt"
	"slices"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type StoreAction string

const (
	StoreActionCreateMeasure StoreAction = "CREATE_MEASURE"

	StoreActionDelegate StoreAction = "DELEGATE"

	StoreActionApproveKYC StoreAction = "APPROVE_KYC"

	StoreActionRejectKYC StoreAction = "REJECT_KYC"

	StoreActionRequeryKYC StoreAction = "REQUERY_KYC"
)

func StoreActionValues() []StoreAction {
	return []StoreAction{
		StoreActionCreateMeasure, StoreActionDelegate, StoreActionApproveKYC, StoreActionRejectKYC, StoreActionRequeryKYC,
	}
}

type StoreActionUnavailableReason string

const (
	StoreReasonKYCNotSubmitted StoreActionUnavailableReason = "KYC_NOT_SUBMITTED"

	StoreReasonKYCNotBusiness StoreActionUnavailableReason = "KYC_NOT_BUSINESS"

	StoreReasonStoreClosed StoreActionUnavailableReason = "STORE_CLOSED"

	StoreReasonStorePendingDeletion StoreActionUnavailableReason = "STORE_PENDING_DELETION"

	StoreReasonAccountSuspended StoreActionUnavailableReason = "ACCOUNT_SUSPENDED"
)

func StoreActionUnavailableReasonValues() []StoreActionUnavailableReason {
	return []StoreActionUnavailableReason{
		StoreReasonKYCNotSubmitted, StoreReasonKYCNotBusiness, StoreReasonStoreClosed,
		StoreReasonStorePendingDeletion, StoreReasonAccountSuspended,
	}
}

type KYCApplicationState struct {
	Status     KYCStatus
	SellerType KYCSellerType
}

type storeActionFacts struct {
	Store Store
	KYC   KYCApplicationState
}

type storeActionRule struct {
	Reason  StoreActionUnavailableReason
	Applies func(storeActionFacts) bool
	Text    func() uitext.Message
}

var (
	whenStoreClosed = func(f storeActionFacts) bool { return f.Store.Status == Closed }
	whenPending     = func(f storeActionFacts) bool { return f.Store.Status == PendingDeletion }
	whenSuspended   = func(f storeActionFacts) bool { return f.Store.Suspended() }
	whenKYCNotSub   = func(f storeActionFacts) bool { return f.KYC.Status != KYCStatusSubmitted }
)

func missesDelegating(r Requirement) func(storeActionFacts) bool {
	return func(f storeActionFacts) bool { return slices.Contains(missingFor(CapStorefrontWrite, f.Store), r) }
}

var storeActionRules = map[StoreAction][]storeActionRule{
	StoreActionCreateMeasure: {
		{StoreReasonStoreClosed, func(f storeActionFacts) bool {
			return !(TerminationTarget{Closed: f.Store.Status == Closed}).AllowsMeasure()
		}, text.StoreActionUnavailableStoreClosedCreateMeasure},
	},
	StoreActionDelegate: {
		{StoreReasonStoreClosed, missesDelegating(RequirementActive), text.StoreActionUnavailableStoreClosedDelegate},
		{StoreReasonStorePendingDeletion, missesDelegating(RequirementNotPendingDeletion), text.StoreActionUnavailableStorePendingDeletionDelegate},
		{StoreReasonAccountSuspended, missesDelegating(RequirementNotSuspended), text.StoreActionUnavailableAccountSuspendedDelegate},
	},
	StoreActionApproveKYC: {
		{StoreReasonKYCNotSubmitted, whenKYCNotSub, text.StoreActionUnavailableKycNotSubmittedReviewKyc},
		{StoreReasonStoreClosed, whenStoreClosed, text.StoreActionUnavailableStoreClosedReviewKyc},
		{StoreReasonStorePendingDeletion, whenPending, text.StoreActionUnavailableStorePendingDeletionReviewKyc},
		{StoreReasonAccountSuspended, whenSuspended, text.StoreActionUnavailableAccountSuspendedApproveKyc},
	},
	StoreActionRejectKYC: {
		{StoreReasonKYCNotSubmitted, whenKYCNotSub, text.StoreActionUnavailableKycNotSubmittedReviewKyc},
		{StoreReasonStoreClosed, whenStoreClosed, text.StoreActionUnavailableStoreClosedReviewKyc},
		{StoreReasonStorePendingDeletion, whenPending, text.StoreActionUnavailableStorePendingDeletionReviewKyc},
	},
	StoreActionRequeryKYC: {
		{StoreReasonKYCNotSubmitted, whenKYCNotSub, text.StoreActionUnavailableKycNotSubmittedRequeryKyc},
		{StoreReasonKYCNotBusiness, func(f storeActionFacts) bool { return f.KYC.SellerType != KYCCompany }, text.StoreActionUnavailableKycNotBusinessRequeryKyc},
		{StoreReasonStoreClosed, whenStoreClosed, text.StoreActionUnavailableStoreClosedReviewKyc},
		{StoreReasonStorePendingDeletion, whenPending, text.StoreActionUnavailableStorePendingDeletionReviewKyc},
	},
}

func unavailableReasons(a StoreAction, f storeActionFacts) []StoreActionUnavailableReason {
	var out []StoreActionUnavailableReason
	for _, rule := range storeActionRules[a] {
		if rule.Applies(f) {
			out = append(out, rule.Reason)
		}
	}
	return out
}

func (s Store) ActionUnavailableReasons(a StoreAction) []StoreActionUnavailableReason {
	if a != StoreActionCreateMeasure && a != StoreActionDelegate {
		return nil
	}
	return unavailableReasons(a, storeActionFacts{Store: s})
}

func KYCActionUnavailableReasons(s Store, app KYCApplicationState, a StoreAction) []StoreActionUnavailableReason {
	switch a {
	case StoreActionApproveKYC, StoreActionRejectKYC, StoreActionRequeryKYC:
		return unavailableReasons(a, storeActionFacts{Store: s, KYC: app})
	case StoreActionCreateMeasure, StoreActionDelegate:
		return nil
	}
	return nil
}

func StoreActionUnavailableText(r StoreActionUnavailableReason, a StoreAction) uitext.Message {
	for _, rule := range storeActionRules[a] {
		if rule.Reason == r {
			return rule.Text()
		}
	}
	return uitext.Message{}
}

func ErrStoreActionUnavailable(reasons []StoreActionUnavailableReason, a StoreAction) error {
	if len(reasons) == 0 {
		return fmt.Errorf("seller: %s 沒有不能做的原因，不該回 failed_precondition", a)
	}
	msg := StoreActionUnavailableText(reasons[0], a).Text
	if msg == "" {
		return fmt.Errorf("seller: %s 的原因 %s 沒有句子", a, reasons[0])
	}
	return apperr.FailedPrecondition("%s", msg)
}
