package model

import (
	"slices"
	"strings"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

// OnboardingTaskID 是開通任務的種類，值＝proto OnboardingTaskId 的值名去掉型別前綴。
type OnboardingTaskID string

const (
	// OnboardingProfile 商店資料：店名、logo 與鄉鎮市區代碼都有值。
	OnboardingProfile OnboardingTaskID = "PROFILE"
	// OnboardingPlatformReview 平台審核：KYC 申請核准。
	OnboardingPlatformReview OnboardingTaskID = "PLATFORM_REVIEW"
	// OnboardingPaymentAccount 收款帳戶：轉帳能力啟用（seller 自存的副本）。
	OnboardingPaymentAccount OnboardingTaskID = "PAYMENT_ACCOUNT"
	OnboardingShippingFee    OnboardingTaskID = "SHIPPING_FEE"
)

// OnboardingTaskIDValues 回傳全部任務種類，依顯示順序。
func OnboardingTaskIDValues() []OnboardingTaskID {
	return []OnboardingTaskID{OnboardingProfile, OnboardingPlatformReview, OnboardingPaymentAccount, OnboardingShippingFee}
}

// OnboardingTaskState 是開通任務的狀態（只供 client 分支），值＝proto OnboardingTaskState 的值名去掉型別前綴。
type OnboardingTaskState string

const (
	// OnboardingCompleted 已完成。
	OnboardingCompleted OnboardingTaskState = "COMPLETED"
	// OnboardingActionRequired 需要賣家動作。
	OnboardingActionRequired OnboardingTaskState = "ACTION_REQUIRED"
	// OnboardingInProgress 進行中，賣家沒有要做的事。
	OnboardingInProgress OnboardingTaskState = "IN_PROGRESS"
	// OnboardingLocked 前一項還沒完成，這一項尚未開放。
	OnboardingLocked OnboardingTaskState = "LOCKED"
	// OnboardingUnknown 這一項需要的來源讀取失敗。只有這一種情況會是 UNKNOWN。
	OnboardingUnknown OnboardingTaskState = "UNKNOWN"
)

// OnboardingTaskStateValues 回傳全部狀態。
func OnboardingTaskStateValues() []OnboardingTaskState {
	return []OnboardingTaskState{OnboardingCompleted, OnboardingActionRequired, OnboardingInProgress, OnboardingLocked, OnboardingUnknown}
}

// OnboardingAction 是開通任務的下一步，值＝proto OnboardingAction 的值名去掉型別前綴。client 對到自己的路由；按鈕文字在共用文案目錄。
type OnboardingAction string

const (
	// OnboardingActionNone 沒有賣家能做的事。
	OnboardingActionNone OnboardingAction = "NONE"
	// OnboardingActionEditProfile 補齊店名、logo 或所在地。
	OnboardingActionEditProfile OnboardingAction = "EDIT_PROFILE"
	// OnboardingActionSubmitCertification 送出或重新送出商家認證。
	OnboardingActionSubmitCertification OnboardingAction = "SUBMIT_CERTIFICATION"
	// OnboardingActionStartPaymentOnboarding 開始或繼續金流商的收款帳戶設定。
	OnboardingActionStartPaymentOnboarding OnboardingAction = "START_PAYMENT_ONBOARDING"
	// OnboardingActionContactSupport 聯絡客服。
	OnboardingActionContactSupport  OnboardingAction = "CONTACT_SUPPORT"
	OnboardingActionEditShippingFee OnboardingAction = "EDIT_SHIPPING_FEE"
)

// OnboardingActionValues 回傳全部下一步。
func OnboardingActionValues() []OnboardingAction {
	return []OnboardingAction{
		OnboardingActionNone, OnboardingActionEditProfile, OnboardingActionSubmitCertification, OnboardingActionStartPaymentOnboarding,
		OnboardingActionContactSupport, OnboardingActionEditShippingFee,
	}
}

// OnboardingKYCRead 是讀 KYC 申請的結果：Err 非 nil 是讀取失敗；沒有失敗時 Found 表示店家有申請（Status 是它的狀態）。
type OnboardingKYCRead struct {
	Err    error
	Found  bool
	Status KYCStatus
}

// OnboardingPaymentRead 是讀收款帳戶的結果：Err 非 nil 是讀取失敗；沒有失敗時 Found 表示有帳戶列（Status 是 payment 的狀態值：NOT_CREATED、
// UNDER_REVIEW、ACTION_REQUIRED、ENABLED、DISABLED）。
type OnboardingPaymentRead struct {
	Err    error
	Found  bool
	Status string
	// Configured 是這個環境有沒有設定收款開通：沒有時帳戶列不會被建立或更新，重新整理不會有結果，所以不論帳戶列是什麼狀態都沒有動作可做。
	Configured bool
	// CreateFailed 是帳戶列的建立重試用完（沒有外部帳戶、有 create_failed_at），等營運重試建立。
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

// OnboardingTask 是一個開通任務；Title 與 Status 是給賣家看的句子。
type OnboardingTask struct {
	ID     OnboardingTaskID
	State  OnboardingTaskState
	Action OnboardingAction
	Title  uitext.Message
	Status uitext.Message
}

// Onboarding 是開通任務清單與開通閘門。
type Onboarding struct {
	// Tasks 是必要任務，依 OnboardingTaskIDValues 的順序。
	Tasks []OnboardingTask
	// Complete 是開通閘門 ONBOARDING_COMPLETE（與 CapabilitiesOf 的 CapPublicListing 與 CapShippingSetup 缺不缺這一項同一個值）。
	Complete bool
}

func OnboardingTasksOf(l uitext.Locale, in OnboardingInput) Onboarding {
	tasks := []OnboardingTask{
		profileTask(l, in.Store),
		platformReviewTask(l, in.Store.Conditions, in.KYC),
		paymentAccountTask(l, in.Store.Conditions, in.Payment),
		shippingFeeTask(l, in.ShippingFee),
	}
	if !in.Store.Can(CapStorefrontWrite) {
		for i := range tasks {
			if actionNeedsStorefrontWrite(tasks[i].Action) {
				tasks[i].Action = OnboardingActionNone
			}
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

func actionNeedsStorefrontWrite(a OnboardingAction) bool {
	return a != OnboardingActionNone && a != OnboardingActionContactSupport
}

type onboardingCover struct {
	tasks  []OnboardingTaskID
	notice bool
}

var requirementCovers = map[Requirement]onboardingCover{
	RequirementStoreName:          {tasks: []OnboardingTaskID{OnboardingProfile}},
	RequirementLogo:               {tasks: []OnboardingTaskID{OnboardingProfile}},
	RequirementTownCode:           {tasks: []OnboardingTaskID{OnboardingProfile}},
	RequirementOnboardingComplete: {tasks: []OnboardingTaskID{OnboardingPlatformReview, OnboardingPaymentAccount}},
	RequirementActive:             {notice: true},
	RequirementNotSuspended:       {notice: true},
	RequirementNotPendingDeletion: {notice: true},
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
		missing = append(missing, noun)
	}
	if len(missing) == 0 {
		t.State, t.Action, t.Status = OnboardingCompleted, OnboardingActionNone, text.OnboardingProfileCompleted(l)
		return t
	}
	t.State, t.Action = OnboardingActionRequired, OnboardingActionEditProfile
	t.Status = text.OnboardingProfileMissing(l, text.OnboardingProfileMissingArgs{Items: strings.Join(missing, text.OnboardingProfileListSeparator(l).Text)})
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
