package model

import (
	"slices"
	"strings"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type OnboardingTaskID string

const (
	OnboardingProfile OnboardingTaskID = "PROFILE"

	OnboardingPlatformReview OnboardingTaskID = "PLATFORM_REVIEW"

	OnboardingPaymentAccount OnboardingTaskID = "PAYMENT_ACCOUNT"
	OnboardingShippingFee    OnboardingTaskID = "SHIPPING_FEE"
)

func OnboardingTaskIDValues() []OnboardingTaskID {
	return []OnboardingTaskID{OnboardingProfile, OnboardingPlatformReview, OnboardingPaymentAccount, OnboardingShippingFee}
}

type OnboardingTaskState string

const (
	OnboardingCompleted OnboardingTaskState = "COMPLETED"

	OnboardingActionRequired OnboardingTaskState = "ACTION_REQUIRED"

	OnboardingInProgress OnboardingTaskState = "IN_PROGRESS"

	OnboardingLocked OnboardingTaskState = "LOCKED"

	OnboardingUnknown OnboardingTaskState = "UNKNOWN"
)

func OnboardingTaskStateValues() []OnboardingTaskState {
	return []OnboardingTaskState{OnboardingCompleted, OnboardingActionRequired, OnboardingInProgress, OnboardingLocked, OnboardingUnknown}
}

type OnboardingAction string

const (
	OnboardingActionNone OnboardingAction = "NONE"

	OnboardingActionEditProfile OnboardingAction = "EDIT_PROFILE"

	OnboardingActionSubmitCertification OnboardingAction = "SUBMIT_CERTIFICATION"

	OnboardingActionStartPaymentOnboarding OnboardingAction = "START_PAYMENT_ONBOARDING"

	OnboardingActionContactSupport  OnboardingAction = "CONTACT_SUPPORT"
	OnboardingActionEditShippingFee OnboardingAction = "EDIT_SHIPPING_FEE"
)

func OnboardingActionValues() []OnboardingAction {
	return []OnboardingAction{
		OnboardingActionNone, OnboardingActionEditProfile, OnboardingActionSubmitCertification, OnboardingActionStartPaymentOnboarding,
		OnboardingActionContactSupport, OnboardingActionEditShippingFee,
	}
}

type OnboardingKYCRead struct {
	Err    error
	Found  bool
	Status KYCStatus
}

type OnboardingPaymentRead struct {
	Err    error
	Found  bool
	Status string

	Configured bool

	CreateFailed bool
}

type OnboardingShippingFeeRead struct {
	Err        error
	Configured bool
}

type OnboardingInput struct {
	Store       Store
	KYC         OnboardingKYCRead
	Payment     OnboardingPaymentRead
	ShippingFee OnboardingShippingFeeRead
}

type OnboardingTask struct {
	ID     OnboardingTaskID
	State  OnboardingTaskState
	Action OnboardingAction
	Title  uitext.Message
	Status uitext.Message
}

type Onboarding struct {
	Tasks    []OnboardingTask
	Complete bool
}

func OnboardingTasksOf(l uitext.Locale, in OnboardingInput) Onboarding {
	tasks := []OnboardingTask{
		profileTask(l, in.Store),
		platformReviewTask(l, in.Store.Conditions, in.KYC),
		paymentAccountTask(l, in.Store.Conditions, in.Payment),
		shippingFeeTask(l, in.ShippingFee),
	}
	for i := range tasks {
		if c, ok := capabilityOfAction(tasks[i].Action); ok && !in.Store.Can(c) {
			tasks[i].Action = OnboardingActionNone
		}
	}
	return Onboarding{Tasks: tasks, Complete: in.Store.Conditions.OnboardingComplete()}
}

func shippingFeeTask(l uitext.Locale, read OnboardingShippingFeeRead) OnboardingTask {
	t := OnboardingTask{ID: OnboardingShippingFee, Title: text.OnboardingTitleShippingFee(l)}
	if read.Err != nil {
		t.State, t.Action, t.Status = OnboardingUnknown, OnboardingActionNone, text.OnboardingShippingFeeUnknown(l)
		return t
	}
	if read.Configured {
		t.State, t.Action, t.Status = OnboardingCompleted, OnboardingActionNone, text.OnboardingShippingFeeCompleted(l)
		return t
	}
	t.State, t.Action, t.Status = OnboardingActionRequired, OnboardingActionEditShippingFee, text.OnboardingShippingFeeActionRequired(l)
	return t
}

func capabilityOfAction(a OnboardingAction) (Capability, bool) {
	switch a {
	case OnboardingActionNone, OnboardingActionContactSupport:
		return "", false
	case OnboardingActionStartPaymentOnboarding:
		return CapPayoutSetup, true
	case OnboardingActionEditProfile, OnboardingActionSubmitCertification, OnboardingActionEditShippingFee:
		return CapStorefrontWrite, true
	}
	return CapStorefrontWrite, true
}

func ClosedStorePaymentTask(l uitext.Locale, s Store, p OnboardingPaymentRead) OnboardingTask {
	return paymentAccountTask(l, s.Conditions, p)
}

type onboardingCover struct {
	tasks  []OnboardingTaskID
	notice bool
}

var requirementCovers = map[Requirement]onboardingCover{
	RequirementStoreName:          {tasks: []OnboardingTaskID{OnboardingProfile}},
	RequirementLogo:               {tasks: []OnboardingTaskID{OnboardingProfile}},
	RequirementAddress:            {tasks: []OnboardingTaskID{OnboardingProfile}},
	RequirementOnboardingComplete: {tasks: []OnboardingTaskID{OnboardingPlatformReview, OnboardingPaymentAccount}},
	RequirementActive:             {notice: true},
	RequirementNotSuspended:       {notice: true},
	RequirementNotClosing:         {notice: true},
}

func requirementsOf(id OnboardingTaskID) []Requirement {
	var out []Requirement
	for _, r := range Requirements() {
		if slices.Contains(requirementCovers[r].tasks, id) {
			out = append(out, r)
		}
	}
	return out
}

func profileTask(l uitext.Locale, s Store) OnboardingTask {
	t := OnboardingTask{ID: OnboardingProfile, Title: text.OnboardingTitleProfile(l)}
	var missing []string
	for _, r := range requirementsOf(OnboardingProfile) {
		if met(r, s) {
			continue
		}
		noun, _ := uitext.For(l).SellerSellerRequirement(string(r))
		missing = append(missing, noun.String())
	}
	if len(missing) == 0 {
		t.State, t.Action, t.Status = OnboardingCompleted, OnboardingActionNone, text.OnboardingProfileCompleted(l)
		return t
	}
	t.State, t.Action = OnboardingActionRequired, OnboardingActionEditProfile
	t.Status = text.OnboardingProfileMissing(l, text.OnboardingProfileMissingArgs{Items: strings.Join(missing, text.OnboardingProfileListSeparator(l).String())})
	return t
}

func platformReviewTask(l uitext.Locale, c Conditions, k OnboardingKYCRead) OnboardingTask {
	t := OnboardingTask{ID: OnboardingPlatformReview, Title: text.OnboardingTitlePlatformReview(l)}
	set := func(state OnboardingTaskState, action OnboardingAction, status uitext.Message) OnboardingTask {
		t.State, t.Action, t.Status = state, action, status
		return t
	}
	switch {
	case c.Derived && c.KYCApproved:
		return set(OnboardingCompleted, OnboardingActionNone, text.OnboardingPlatformReviewCompleted(l))
	case k.Err != nil:
		return set(OnboardingUnknown, OnboardingActionNone, text.OnboardingPlatformReviewUnknown(l))
	case !k.Found:
		return set(OnboardingActionRequired, OnboardingActionSubmitCertification, text.OnboardingPlatformReviewNotSubmitted(l))
	}
	switch k.Status {
	case KYCStatusSubmitted:
		return set(OnboardingInProgress, OnboardingActionNone, text.OnboardingPlatformReviewSubmitted(l))
	case KYCStatusRejected:
		return set(OnboardingActionRequired, OnboardingActionSubmitCertification, text.OnboardingPlatformReviewRejected(l))
	case KYCStatusCancelled:
		return set(OnboardingActionRequired, OnboardingActionSubmitCertification, text.OnboardingPlatformReviewCancelled(l))
	case KYCStatusDraft:
		return set(OnboardingActionRequired, OnboardingActionSubmitCertification, text.OnboardingPlatformReviewDraft(l))
	case KYCStatusApproved:
		return set(OnboardingInProgress, OnboardingActionNone, text.OnboardingPlatformReviewSubmitted(l))
	}
	return set(OnboardingActionRequired, OnboardingActionSubmitCertification, text.OnboardingPlatformReviewNotSubmitted(l))
}

func paymentAccountTask(l uitext.Locale, c Conditions, p OnboardingPaymentRead) OnboardingTask {
	t := OnboardingTask{ID: OnboardingPaymentAccount, Title: text.OnboardingTitlePaymentAccount(l)}
	set := func(state OnboardingTaskState, action OnboardingAction, status uitext.Message) OnboardingTask {
		t.State, t.Action, t.Status = state, action, status
		return t
	}
	switch {
	case c.Derived && c.TransfersActive:
		return set(OnboardingCompleted, OnboardingActionNone, text.OnboardingPaymentAccountCompleted(l))
	case !c.Derived || !c.KYCApproved:
		return set(OnboardingLocked, OnboardingActionNone, text.OnboardingPaymentAccountLocked(l))
	case p.Err != nil:
		return set(OnboardingUnknown, OnboardingActionNone, text.OnboardingPaymentAccountUnknown(l))
	case p.Found && p.CreateFailed:
		return set(OnboardingActionRequired, OnboardingActionContactSupport, text.OnboardingPaymentAccountCreateFailed(l))
	case !p.Configured:
		return set(OnboardingInProgress, OnboardingActionNone, text.OnboardingPaymentAccountNotAvailable(l))
	case !p.Found:
		return set(OnboardingInProgress, OnboardingActionNone, text.OnboardingPaymentAccountPreparing(l))
	}
	switch p.Status {
	case "ACTION_REQUIRED":
		return set(OnboardingActionRequired, OnboardingActionStartPaymentOnboarding, text.OnboardingPaymentAccountActionRequired(l))
	case "DISABLED":
		return set(OnboardingActionRequired, OnboardingActionContactSupport, text.OnboardingPaymentAccountDisabled(l))
	case "ENABLED":
		return set(OnboardingInProgress, OnboardingActionNone, text.OnboardingPaymentAccountSyncing(l))
	case "UNDER_REVIEW":
		return set(OnboardingInProgress, OnboardingActionNone, text.OnboardingPaymentAccountUnderReview(l))
	}
	return set(OnboardingInProgress, OnboardingActionNone, text.OnboardingPaymentAccountPreparing(l))
}
