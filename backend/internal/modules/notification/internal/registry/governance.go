package registry

import (
	"context"
	"fmt"
	"strconv"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

var governanceTypes = []Entry{
	storeSuspended, storeContentTakenDown,
	storeMeasureIssued, storeMeasureRevised, storeMeasureEnded, storeMeasureRevoked, storeMeasureRequestDecided,
	kycApproved, kycRejected, storeCaseInquiry,
	storeDeletionRequested, storeClosed, storeResumed, buyerDeletionRequested, delegationSessionEnded,
	payoutAccountActivated, payoutAccountDeadline, rfqInvited,
	contentHidden, contentHideLifted,
	reportReceived, storeReportReceived, reportResolved, storeReportResolved,
	reportInsufficient, storeReportInsufficient, moderationCaseClosedBuyers, moderationCaseClosedStores,
}

const (
	MeasureKindWarning     = "WARNING"
	MeasureKindTermination = "TERMINATION"
	MeasureKindSuspension  = "SUSPENSION"
	MeasureKindTakedown    = "CONTENT_TAKEDOWN"
)

const (
	RequestKindAppeal      = "APPEAL"
	RequestKindRemediation = "REMEDIATION"
)

const (
	RequestOutcomeAccepted = "ACCEPTED"
	RequestOutcomeRejected = "REJECTED"
)

const (
	InquiryKindRecords     = "RECORDS"
	InquiryKindExplanation = "EXPLANATION"
)

const (
	DeadlineTierSevenDays = "SEVEN_DAYS"
	DeadlineTierOneDay    = "ONE_DAY"
)

const (
	ContentSourceSocial  = "SOCIAL"
	ContentSourceReview  = "REVIEW"
	ContentSourceMessage = "MESSAGE"
)

const (
	ReportOutcomeActionTaken  = "ACTION_TAKEN"
	ReportOutcomeNoViolation  = "NO_VIOLATION"
	ReportOutcomeInsufficient = "INSUFFICIENT"
	ReportOutcomeDuplicate    = "DUPLICATE"
	ReportOutcomeAbusive      = "ABUSIVE"

	ModerationOutcomeViolation   = "VIOLATION"
	ModerationOutcomeNoViolation = "NO_VIOLATION"
)

func badParams(format string, a ...any) error {
	return fmt.Errorf("%w："+format, append([]any{ErrBadParams}, a...)...)
}

func messageTime(l uitext.Locale, t time.Time) string { return uitext.FormatDateTime(l, t) }

func withStore[P any](d Definition[P], channels []model.Channel) Definition[P] {
	d.Audiences = []model.Audience{model.AudienceStore}
	d.Category = model.CategoryAccount
	d.Presentation = model.PresentationAccount
	d.Channels = channels
	return d
}

var (
	inboxPushEmail = []model.Channel{model.ChannelInbox, model.ChannelPush, model.ChannelEmail}
	inboxPush      = []model.Channel{model.ChannelInbox, model.ChannelPush}
	emailOnly      = []model.Channel{model.ChannelEmail}
)

func measurePath(id ids.MeasureID) string { return "/seller/measures/" + id.String() }

const (
	sellerSuspendedPath  = "/seller-center/suspended"
	sellerDelegationPath = "/seller-center/delegation-activity"
	sellerOnboardingPath = "/seller/onboarding"
	sellerEarningsPath   = "/seller-center/earnings"
	sellerRfqsPath       = "/seller-center/rfqs"
)

var (
	exampleMeasureID         = ids.MustParse[ids.MeasureID]("0190a000-0000-7000-8000-000000000002")
	exampleRequestID         = uuid.MustParse("0190a000-0000-7000-8000-000000000003")
	exampleInquiryID         = ids.MustParse[ids.CaseInquiryID]("0190a000-0000-7000-8000-000000000003")
	exampleMeasureRequestID  = ids.MustParse[ids.MeasureRequestID]("0190a000-0000-7000-8000-000000000003")
	exampleReportID          = ids.MustParse[ids.ReportID]("0190a000-0000-7000-8000-000000000004")
	exampleCaseID            = ids.MustParse[ids.CaseID]("0190a000-0000-7000-8000-000000000005")
	exampleGovernanceEventID = uuid.MustParse("0190a000-0000-7000-8000-000000000007")
	exampleDueAt             = exampleAt.Add(72 * time.Hour)
)

func storeExpand[P any](storeID func(P) ids.StoreID) func(ctx context.Context, r Resolver, p P) (*Expansion, error) {
	return func(ctx context.Context, r Resolver, p P) (*Expansion, error) {
		return StoreRecipient(ctx, r, storeID(p))
	}
}

func buyerExpand[P any](buyerID func(P) ids.BuyerID) func(ctx context.Context, r Resolver, p P) (*Expansion, error) {
	return func(ctx context.Context, r Resolver, p P) (*Expansion, error) {
		return BuyerRecipient(ctx, r, buyerID(p))
	}
}

type StoreSuspendedParams struct {
	StoreID    ids.StoreID   `json:"store_id"`
	MeasureID  ids.MeasureID `json:"measure_id"`
	OccurredAt time.Time     `json:"occurred_at"`

	AppealDeadline *time.Time `json:"appeal_deadline"`
}

const (
	StoreSuspensionContinues = "CONTINUES"
	StoreSuspensionLifted    = "LIFTED"
)

func withStoreSuspension(l uitext.Locale, c Content, suspension string, at time.Time) (Content, error) {
	switch suspension {
	case "":
		return c, nil
	case StoreSuspensionContinues:
		c.Fragments = append(c.Fragments, c.Body)
		c.Body = text.StoreSuspensionWithOtherActive(l, text.StoreSuspensionWithOtherActiveArgs{Body: c.Body.String()})
	case StoreSuspensionLifted:
		c.Fragments = append(c.Fragments, c.Body)
		c.Body = text.StoreSuspensionWithLifted(l, text.StoreSuspensionWithLiftedArgs{Body: c.Body.String(), Time: messageTime(l, at)})
	default:
		return Content{}, fmt.Errorf("停權狀態 %q 沒有文案", suspension)
	}
	return c, nil
}

var storeSuspended = Define(withStore(Definition[StoreSuspendedParams]{
	Name:              "store_suspended",
	StateHint:         model.StateHintSellerStatus,
	IdempotencySource: "moderation.MeasureCreated 或 moderation.TerminationTookEffect 的 MeasureID",
	IdempotencyKey:    func(p StoreSuspendedParams) string { return p.MeasureID.String() },
	OccurredAt:        func(p StoreSuspendedParams) time.Time { return p.OccurredAt },
	Expand:            storeExpand(func(p StoreSuspendedParams) ids.StoreID { return p.StoreID }),
	Text: func(l uitext.Locale, p StoreSuspendedParams) (Content, error) {
		return withAppealDeadline(l, Content{Title: text.StoreSuspendedTitle(l), Body: text.StoreSuspendedBody(l, text.StoreSuspendedBodyArgs{Time: messageTime(l, p.OccurredAt)})}, p.AppealDeadline), nil
	},
	DeepLink: func(p StoreSuspendedParams) string { return measurePath(p.MeasureID) },
	Example:  StoreSuspendedParams{StoreID: exampleStoreID, MeasureID: exampleMeasureID, OccurredAt: exampleAt},
}, inboxPushEmail))

type StoreContentTakenDownParams struct {
	StoreID    ids.StoreID   `json:"store_id"`
	MeasureID  ids.MeasureID `json:"measure_id"`
	ItemCount  int           `json:"item_count"`
	OccurredAt time.Time     `json:"occurred_at"`

	AppealDeadline *time.Time `json:"appeal_deadline"`
}

var storeContentTakenDown = Define(withStore(Definition[StoreContentTakenDownParams]{
	Name:              "store_content_taken_down",
	StateHint:         model.StateHintSellerStatus,
	IdempotencySource: "moderation.MeasureCreated.MeasureID",
	IdempotencyKey:    func(p StoreContentTakenDownParams) string { return p.MeasureID.String() },
	OccurredAt:        func(p StoreContentTakenDownParams) time.Time { return p.OccurredAt },
	Expand:            storeExpand(func(p StoreContentTakenDownParams) ids.StoreID { return p.StoreID }),
	Text: func(l uitext.Locale, p StoreContentTakenDownParams) (Content, error) {
		return withAppealDeadline(l, Content{
			Title: text.StoreContentTakenDownTitle(l),
			Body:  text.StoreContentTakenDownBody(l, text.StoreContentTakenDownBodyArgs{Count: p.ItemCount, Time: messageTime(l, p.OccurredAt)}),
		}, p.AppealDeadline), nil
	},
	DeepLink: func(p StoreContentTakenDownParams) string { return measurePath(p.MeasureID) },
	Example:  StoreContentTakenDownParams{StoreID: exampleStoreID, MeasureID: exampleMeasureID, ItemCount: 2, OccurredAt: exampleAt},
}, inboxPushEmail))

type StoreMeasureIssuedParams struct {
	StoreID    ids.StoreID   `json:"store_id"`
	MeasureID  ids.MeasureID `json:"measure_id"`
	Kind       string        `json:"kind"`
	OccurredAt time.Time     `json:"occurred_at"`

	StartsAt       *time.Time `json:"starts_at"`
	AppealDeadline *time.Time `json:"appeal_deadline"`
}

var storeMeasureIssued = Define(withStore(Definition[StoreMeasureIssuedParams]{
	Name:              "store_measure_issued",
	StateHint:         model.StateHintSellerStatus,
	IdempotencySource: "moderation.MeasureCreated.MeasureID",
	IdempotencyKey:    func(p StoreMeasureIssuedParams) string { return p.MeasureID.String() },
	OccurredAt:        func(p StoreMeasureIssuedParams) time.Time { return p.OccurredAt },
	Expand: func(ctx context.Context, r Resolver, p StoreMeasureIssuedParams) (*Expansion, error) {
		if p.Kind != MeasureKindWarning && p.Kind != MeasureKindTermination {
			return nil, badParams("措施種類 %q 不是 WARNING 或 TERMINATION", p.Kind)
		}
		return StoreRecipient(ctx, r, p.StoreID)
	},
	Text: func(l uitext.Locale, p StoreMeasureIssuedParams) (Content, error) {
		t := messageTime(l, p.OccurredAt)
		var out Content
		switch p.Kind {
		case MeasureKindWarning:
			out = Content{Title: text.StoreMeasureIssuedWarningTitle(l), Body: text.StoreMeasureIssuedWarningBody(l, text.StoreMeasureIssuedWarningBodyArgs{Time: t})}
		case MeasureKindTermination:
			out = Content{Title: text.StoreMeasureIssuedTerminationTitle(l), Body: text.StoreMeasureIssuedTerminationBody(l, text.StoreMeasureIssuedTerminationBodyArgs{Time: t})}
		default:
			return Content{}, fmt.Errorf("措施種類 %q 沒有文案", p.Kind)
		}
		if p.Kind == MeasureKindTermination && p.StartsAt != nil && p.StartsAt.After(p.OccurredAt) {
			out.Fragments = append(out.Fragments, out.Body)
			out.Body = text.StoreMeasureIssuedWithEffectiveDate(l, text.StoreMeasureIssuedWithEffectiveDateArgs{Body: out.Body.String(), Date: messageTime(l, *p.StartsAt)})
		}
		return withAppealDeadline(l, out, p.AppealDeadline), nil
	},
	DeepLink: func(p StoreMeasureIssuedParams) string { return measurePath(p.MeasureID) },
	Example:  StoreMeasureIssuedParams{StoreID: exampleStoreID, MeasureID: exampleMeasureID, Kind: MeasureKindWarning, OccurredAt: exampleAt},
}, inboxPushEmail))

type StoreMeasureRevisedParams struct {
	StoreID    ids.StoreID   `json:"store_id"`
	MeasureID  ids.MeasureID `json:"measure_id"`
	Revision   int32         `json:"revision"`
	OccurredAt time.Time     `json:"occurred_at"`
}

var storeMeasureRevised = Define(withStore(Definition[StoreMeasureRevisedParams]{
	Name:              "store_measure_revised",
	StateHint:         model.StateHintSellerStatus,
	IdempotencySource: "moderation.MeasureRevised.MeasureID 與 Revision",
	IdempotencyKey: func(p StoreMeasureRevisedParams) string {
		return p.MeasureID.String() + "/" + strconv.FormatInt(int64(p.Revision), 10)
	},
	OccurredAt: func(p StoreMeasureRevisedParams) time.Time { return p.OccurredAt },
	Expand:     storeExpand(func(p StoreMeasureRevisedParams) ids.StoreID { return p.StoreID }),
	Text: func(l uitext.Locale, p StoreMeasureRevisedParams) (Content, error) {
		return Content{
			Title: text.StoreMeasureRevisedTitle(l),
			Body:  text.StoreMeasureRevisedBody(l, text.StoreMeasureRevisedBodyArgs{Time: messageTime(l, p.OccurredAt), Revision: int(p.Revision)}),
		}, nil
	},
	DeepLink: func(p StoreMeasureRevisedParams) string { return measurePath(p.MeasureID) },
	Example:  StoreMeasureRevisedParams{StoreID: exampleStoreID, MeasureID: exampleMeasureID, Revision: 2, OccurredAt: exampleAt},
}, inboxPush))

type StoreMeasureStateParams struct {
	StoreID    ids.StoreID   `json:"store_id"`
	MeasureID  ids.MeasureID `json:"measure_id"`
	OccurredAt time.Time     `json:"occurred_at"`

	StoreSuspension string `json:"store_suspension,omitempty"`
}

func measureStateText(l uitext.Locale, p StoreMeasureStateParams, own Content) (Content, error) {
	if p.StoreSuspension == StoreSuspensionLifted {
		return Content{Title: text.StoreUnsuspendedTitle(l), Body: text.StoreUnsuspendedBody(l, text.StoreUnsuspendedBodyArgs{Time: messageTime(l, p.OccurredAt)})}, nil
	}
	return withStoreSuspension(l, own, p.StoreSuspension, p.OccurredAt)
}

var storeMeasureEnded = Define(withStore(Definition[StoreMeasureStateParams]{
	Name:              "store_measure_ended",
	StateHint:         model.StateHintSellerStatus,
	IdempotencySource: "moderation.MeasureEnded.MeasureID",
	IdempotencyKey:    func(p StoreMeasureStateParams) string { return p.MeasureID.String() },
	OccurredAt:        func(p StoreMeasureStateParams) time.Time { return p.OccurredAt },
	Expand:            storeExpand(func(p StoreMeasureStateParams) ids.StoreID { return p.StoreID }),
	Text: func(l uitext.Locale, p StoreMeasureStateParams) (Content, error) {
		return measureStateText(l, p, Content{Title: text.StoreMeasureEndedTitle(l), Body: text.StoreMeasureEndedBody(l, text.StoreMeasureEndedBodyArgs{Time: messageTime(l, p.OccurredAt)})})
	},
	DeepLink: func(p StoreMeasureStateParams) string { return measurePath(p.MeasureID) },
	Example:  StoreMeasureStateParams{StoreID: exampleStoreID, MeasureID: exampleMeasureID, OccurredAt: exampleAt},
}, inboxPushEmail))

var storeMeasureRevoked = Define(withStore(Definition[StoreMeasureStateParams]{
	Name:              "store_measure_revoked",
	StateHint:         model.StateHintSellerStatus,
	IdempotencySource: "moderation.MeasureRevoked.MeasureID",
	IdempotencyKey:    func(p StoreMeasureStateParams) string { return p.MeasureID.String() },
	OccurredAt:        func(p StoreMeasureStateParams) time.Time { return p.OccurredAt },
	Expand:            storeExpand(func(p StoreMeasureStateParams) ids.StoreID { return p.StoreID }),
	Text: func(l uitext.Locale, p StoreMeasureStateParams) (Content, error) {
		return measureStateText(l, p, Content{Title: text.StoreMeasureRevokedTitle(l), Body: text.StoreMeasureRevokedBody(l, text.StoreMeasureRevokedBodyArgs{Time: messageTime(l, p.OccurredAt)})})
	},
	DeepLink: func(p StoreMeasureStateParams) string { return measurePath(p.MeasureID) },
	Example:  StoreMeasureStateParams{StoreID: exampleStoreID, MeasureID: exampleMeasureID, OccurredAt: exampleAt},
}, inboxPushEmail))

type StoreMeasureRequestDecidedParams struct {
	StoreID     ids.StoreID          `json:"store_id"`
	MeasureID   ids.MeasureID        `json:"measure_id"`
	RequestID   ids.MeasureRequestID `json:"request_id"`
	RequestKind string               `json:"request_kind"`
	Outcome     string               `json:"outcome"`
	OccurredAt  time.Time            `json:"occurred_at"`

	StoreSuspension string `json:"store_suspension,omitempty"`
}

func requestDecidedWithSuspensionText(l uitext.Locale, p StoreMeasureRequestDecidedParams) (Content, error) {
	c, err := requestDecidedText(l, p)
	if err != nil {
		return Content{}, err
	}
	return withStoreSuspension(l, c, p.StoreSuspension, p.OccurredAt)
}

func requestDecidedText(l uitext.Locale, p StoreMeasureRequestDecidedParams) (Content, error) {
	t := messageTime(l, p.OccurredAt)
	switch {
	case p.RequestKind == RequestKindAppeal && p.Outcome == RequestOutcomeAccepted:
		return Content{
			Title: text.StoreMeasureRequestDecidedAppealAcceptedTitle(l),
			Body:  text.StoreMeasureRequestDecidedAppealAcceptedBody(l, text.StoreMeasureRequestDecidedAppealAcceptedBodyArgs{Time: t}),
		}, nil
	case p.RequestKind == RequestKindAppeal && p.Outcome == RequestOutcomeRejected:
		return Content{
			Title: text.StoreMeasureRequestDecidedAppealRejectedTitle(l),
			Body:  text.StoreMeasureRequestDecidedAppealRejectedBody(l, text.StoreMeasureRequestDecidedAppealRejectedBodyArgs{Time: t}),
		}, nil
	case p.RequestKind == RequestKindRemediation && p.Outcome == RequestOutcomeAccepted:
		return Content{
			Title: text.StoreMeasureRequestDecidedRemediationAcceptedTitle(l),
			Body:  text.StoreMeasureRequestDecidedRemediationAcceptedBody(l, text.StoreMeasureRequestDecidedRemediationAcceptedBodyArgs{Time: t}),
		}, nil
	case p.RequestKind == RequestKindRemediation && p.Outcome == RequestOutcomeRejected:
		return Content{
			Title: text.StoreMeasureRequestDecidedRemediationRejectedTitle(l),
			Body:  text.StoreMeasureRequestDecidedRemediationRejectedBody(l, text.StoreMeasureRequestDecidedRemediationRejectedBodyArgs{Time: t}),
		}, nil
	}
	return Content{}, fmt.Errorf("請求種類 %q、裁定 %q 沒有文案", p.RequestKind, p.Outcome)
}

var storeMeasureRequestDecided = Define(withStore(Definition[StoreMeasureRequestDecidedParams]{
	Name:              "store_measure_request_decided",
	StateHint:         model.StateHintSellerStatus,
	IdempotencySource: "moderation.MeasureRequestDecided.RequestID",
	IdempotencyKey:    func(p StoreMeasureRequestDecidedParams) string { return p.RequestID.String() },
	OccurredAt:        func(p StoreMeasureRequestDecidedParams) time.Time { return p.OccurredAt },
	Expand: func(ctx context.Context, r Resolver, p StoreMeasureRequestDecidedParams) (*Expansion, error) {
		if p.RequestKind != RequestKindAppeal && p.RequestKind != RequestKindRemediation {
			return nil, badParams("請求種類 %q 不是 APPEAL 或 REMEDIATION", p.RequestKind)
		}
		if p.Outcome != RequestOutcomeAccepted && p.Outcome != RequestOutcomeRejected {
			return nil, badParams("裁定 %q 不是 ACCEPTED 或 REJECTED", p.Outcome)
		}
		return StoreRecipient(ctx, r, p.StoreID)
	},
	Text:     requestDecidedWithSuspensionText,
	DeepLink: func(p StoreMeasureRequestDecidedParams) string { return measurePath(p.MeasureID) },
	Example:  StoreMeasureRequestDecidedParams{StoreID: exampleStoreID, MeasureID: exampleMeasureID, RequestID: exampleMeasureRequestID, RequestKind: RequestKindAppeal, Outcome: RequestOutcomeRejected, OccurredAt: exampleAt},
}, inboxPushEmail))

type KYCDecisionParams struct {
	StoreID       ids.StoreID `json:"store_id"`
	ApplicationID uuid.UUID   `json:"application_id"`
	OccurredAt    time.Time   `json:"occurred_at"`
}

var kycApproved = Define(withStore(Definition[KYCDecisionParams]{
	Name:              "kyc_approved",
	StateHint:         model.StateHintSellerStatus,
	IdempotencySource: "seller.KYCApproved.ApplicationID",
	IdempotencyKey:    func(p KYCDecisionParams) string { return p.ApplicationID.String() },
	OccurredAt:        func(p KYCDecisionParams) time.Time { return p.OccurredAt },
	Expand:            storeExpand(func(p KYCDecisionParams) ids.StoreID { return p.StoreID }),
	Text: func(l uitext.Locale, p KYCDecisionParams) (Content, error) {
		return Content{Title: text.KycApprovedTitle(l), Body: text.KycApprovedBody(l, text.KycApprovedBodyArgs{Time: messageTime(l, p.OccurredAt)})}, nil
	},
	DeepLink: func(KYCDecisionParams) string { return sellerOnboardingPath },
	Example:  KYCDecisionParams{StoreID: exampleStoreID, ApplicationID: exampleGovernanceEventID, OccurredAt: exampleAt},
}, inboxPushEmail))

var kycRejected = Define(withStore(Definition[KYCDecisionParams]{
	Name:              "kyc_rejected",
	StateHint:         model.StateHintSellerStatus,
	IdempotencySource: "seller.KYCRejected.ApplicationID",
	IdempotencyKey:    func(p KYCDecisionParams) string { return p.ApplicationID.String() },
	OccurredAt:        func(p KYCDecisionParams) time.Time { return p.OccurredAt },
	Expand:            storeExpand(func(p KYCDecisionParams) ids.StoreID { return p.StoreID }),
	Text: func(l uitext.Locale, p KYCDecisionParams) (Content, error) {
		return Content{Title: text.KycRejectedTitle(l), Body: text.KycRejectedBody(l, text.KycRejectedBodyArgs{Time: messageTime(l, p.OccurredAt)})}, nil
	},
	DeepLink: func(KYCDecisionParams) string { return sellerOnboardingPath },
	Example:  KYCDecisionParams{StoreID: exampleStoreID, ApplicationID: exampleGovernanceEventID, OccurredAt: exampleAt},
}, inboxPushEmail))

type StoreCaseInquiryParams struct {
	StoreID    ids.StoreID       `json:"store_id"`
	InquiryID  ids.CaseInquiryID `json:"inquiry_id"`
	Kind       string            `json:"kind"`
	DueAt      time.Time         `json:"due_at"`
	OccurredAt time.Time         `json:"occurred_at"`
}

var storeCaseInquiry = Define(withStore(Definition[StoreCaseInquiryParams]{
	Name:              "store_case_inquiry",
	IdempotencySource: "moderation.CaseInquiryCreated.InquiryID",
	IdempotencyKey:    func(p StoreCaseInquiryParams) string { return p.InquiryID.String() },
	OccurredAt:        func(p StoreCaseInquiryParams) time.Time { return p.OccurredAt },
	Expand: func(ctx context.Context, r Resolver, p StoreCaseInquiryParams) (*Expansion, error) {
		if p.Kind != InquiryKindRecords && p.Kind != InquiryKindExplanation {
			return nil, badParams("詢問種類 %q 不是 RECORDS 或 EXPLANATION", p.Kind)
		}
		return StoreRecipient(ctx, r, p.StoreID)
	},
	Text: func(l uitext.Locale, p StoreCaseInquiryParams) (Content, error) {
		due := messageTime(l, p.DueAt)
		switch p.Kind {
		case InquiryKindRecords:
			return Content{Title: text.StoreCaseInquiryTitle(l), Body: text.StoreCaseInquiryRecordsBody(l, text.StoreCaseInquiryRecordsBodyArgs{Due: due})}, nil
		case InquiryKindExplanation:
			return Content{Title: text.StoreCaseInquiryTitle(l), Body: text.StoreCaseInquiryExplanationBody(l, text.StoreCaseInquiryExplanationBodyArgs{Due: due})}, nil
		}
		return Content{}, fmt.Errorf("詢問種類 %q 沒有文案", p.Kind)
	},
	DeepLink: func(p StoreCaseInquiryParams) string { return "/seller/inquiries/" + p.InquiryID.String() },
	Example:  StoreCaseInquiryParams{StoreID: exampleStoreID, InquiryID: exampleInquiryID, Kind: InquiryKindRecords, DueAt: exampleDueAt, OccurredAt: exampleAt},
}, inboxPushEmail))

type StoreDeletionRequestedParams struct {
	StoreID    ids.StoreID `json:"store_id"`
	EventID    uuid.UUID   `json:"event_id"`
	OccurredAt time.Time   `json:"occurred_at"`
}

var storeDeletionRequested = Define(withStore(Definition[StoreDeletionRequestedParams]{
	Name:              "store_deletion_requested",
	IdempotencySource: "offboarding.StoreDeletionPending.EventID",
	IdempotencyKey:    func(p StoreDeletionRequestedParams) string { return p.EventID.String() },
	OccurredAt:        func(p StoreDeletionRequestedParams) time.Time { return p.OccurredAt },
	Expand:            storeExpand(func(p StoreDeletionRequestedParams) ids.StoreID { return p.StoreID }),
	Text: func(l uitext.Locale, p StoreDeletionRequestedParams) (Content, error) {
		return Content{Title: text.StoreDeletionRequestedTitle(l), Body: text.StoreDeletionRequestedBody(l, text.StoreDeletionRequestedBodyArgs{Time: messageTime(l, p.OccurredAt)})}, nil
	},
	Example: StoreDeletionRequestedParams{StoreID: exampleStoreID, EventID: exampleGovernanceEventID, OccurredAt: exampleAt},
}, emailOnly))

type StoreClosedParams struct {
	AccountID  ids.AccountID `json:"account_id"`
	StoreID    ids.StoreID   `json:"store_id"`
	EventID    uuid.UUID     `json:"event_id"`
	OccurredAt time.Time     `json:"occurred_at"`
}

var storeClosed = Define(withStore(Definition[StoreClosedParams]{
	Name:              "store_closed",
	IdempotencySource: "seller.StoreClosed.EventID",
	IdempotencyKey:    func(p StoreClosedParams) string { return p.EventID.String() },
	OccurredAt:        func(p StoreClosedParams) time.Time { return p.OccurredAt },
	Recipient:         func(p StoreClosedParams) Recipient { return Recipient{AccountID: p.AccountID, StoreID: p.StoreID} },
	Text: func(l uitext.Locale, p StoreClosedParams) (Content, error) {
		return Content{Title: text.StoreClosedTitle(l), Body: text.StoreClosedBody(l, text.StoreClosedBodyArgs{Time: messageTime(l, p.OccurredAt)})}, nil
	},
	DeepLink: func(StoreClosedParams) string { return sellerEarningsPath },
	Example:  StoreClosedParams{AccountID: exampleAccountID, StoreID: exampleStoreID, EventID: exampleGovernanceEventID, OccurredAt: exampleAt},
}, inboxPushEmail))

type StoreResumedParams struct {
	StoreID    ids.StoreID `json:"store_id"`
	EventID    uuid.UUID   `json:"event_id"`
	OccurredAt time.Time   `json:"occurred_at"`
}

var storeResumed = Define(withStore(Definition[StoreResumedParams]{
	Name:              "store_resumed",
	IdempotencySource: "seller.StoreResumed.EventID 或 seller.StoreReopened.EventID",
	IdempotencyKey:    func(p StoreResumedParams) string { return p.EventID.String() },
	OccurredAt:        func(p StoreResumedParams) time.Time { return p.OccurredAt },
	Expand: func(ctx context.Context, r Resolver, p StoreResumedParams) (*Expansion, error) {
		suspended, err := r.StoreSuspended(ctx, p.StoreID)
		if err != nil || suspended {
			return nil, err
		}
		return StoreRecipient(ctx, r, p.StoreID)
	},
	Text: func(l uitext.Locale, p StoreResumedParams) (Content, error) {
		return Content{Title: text.StoreResumedTitle(l), Body: text.StoreResumedBody(l, text.StoreResumedBodyArgs{Time: messageTime(l, p.OccurredAt)})}, nil
	},
	DeepLink: func(StoreResumedParams) string { return sellerSuspendedPath },
	Example:  StoreResumedParams{StoreID: exampleStoreID, EventID: exampleGovernanceEventID, OccurredAt: exampleAt},
}, inboxPushEmail))

type BuyerDeletionRequestedParams struct {
	BuyerID    ids.BuyerID `json:"buyer_id"`
	EventID    uuid.UUID   `json:"event_id"`
	OccurredAt time.Time   `json:"occurred_at"`
}

var buyerDeletionRequested = Define(Definition[BuyerDeletionRequestedParams]{
	Name:              "buyer_deletion_requested",
	Audiences:         []model.Audience{model.AudienceBuyer},
	Category:          model.CategoryAccount,
	Presentation:      model.PresentationAccount,
	Channels:          emailOnly,
	IdempotencySource: "buyer.BuyerDeletionRequested.EventID",
	IdempotencyKey:    func(p BuyerDeletionRequestedParams) string { return p.EventID.String() },
	OccurredAt:        func(p BuyerDeletionRequestedParams) time.Time { return p.OccurredAt },
	Expand:            buyerExpand(func(p BuyerDeletionRequestedParams) ids.BuyerID { return p.BuyerID }),
	Text: func(l uitext.Locale, p BuyerDeletionRequestedParams) (Content, error) {
		return Content{Title: text.BuyerDeletionRequestedTitle(l), Body: text.BuyerDeletionRequestedBody(l, text.BuyerDeletionRequestedBodyArgs{Time: messageTime(l, p.OccurredAt)})}, nil
	},
	Example: BuyerDeletionRequestedParams{BuyerID: exampleBuyerID, EventID: exampleGovernanceEventID, OccurredAt: exampleAt},
})

type PayoutAccountActivatedParams struct {
	StoreID    ids.StoreID `json:"store_id"`
	OccurredAt time.Time   `json:"occurred_at"`
}

var payoutAccountActivated = Define(Definition[PayoutAccountActivatedParams]{
	Name:              "payout_account_activated",
	Audiences:         []model.Audience{model.AudienceStore},
	Category:          model.CategoryPayout,
	Presentation:      model.PresentationPayout,
	StateHint:         model.StateHintSellerStatus,
	Channels:          inboxPushEmail,
	IdempotencySource: "payment.PayoutAccountChanged.StoreID（只在第一次啟用發布一次）",
	IdempotencyKey:    func(p PayoutAccountActivatedParams) string { return p.StoreID.String() },
	OccurredAt:        func(p PayoutAccountActivatedParams) time.Time { return p.OccurredAt },
	Expand:            storeExpand(func(p PayoutAccountActivatedParams) ids.StoreID { return p.StoreID }),
	Text: func(l uitext.Locale, p PayoutAccountActivatedParams) (Content, error) {
		return Content{Title: text.PayoutAccountActivatedTitle(l), Body: text.PayoutAccountActivatedBody(l, text.PayoutAccountActivatedBodyArgs{Time: messageTime(l, p.OccurredAt)})}, nil
	},
	DeepLink: func(PayoutAccountActivatedParams) string { return sellerEarningsPath },
	Example:  PayoutAccountActivatedParams{StoreID: exampleStoreID, OccurredAt: exampleAt},
})

type PayoutAccountDeadlineParams struct {
	StoreID    ids.StoreID `json:"store_id"`
	Deadline   time.Time   `json:"deadline"`
	Tier       string      `json:"tier"`
	OccurredAt time.Time   `json:"occurred_at"`
}

var payoutAccountDeadline = Define(Definition[PayoutAccountDeadlineParams]{
	Name:              "payout_account_deadline",
	Audiences:         []model.Audience{model.AudienceStore},
	Category:          model.CategoryPayout,
	Presentation:      model.PresentationPayout,
	Channels:          inboxPushEmail,
	IdempotencySource: "payment.PayoutDeadlineApproaching 的 StoreID、Deadline 與 Tier",
	IdempotencyKey: func(p PayoutAccountDeadlineParams) string {
		return p.StoreID.String() + "/" + strconv.FormatInt(p.Deadline.Unix(), 10) + "/" + p.Tier
	},
	OccurredAt: func(p PayoutAccountDeadlineParams) time.Time { return p.OccurredAt },
	Expand: func(ctx context.Context, r Resolver, p PayoutAccountDeadlineParams) (*Expansion, error) {
		if p.Tier != DeadlineTierSevenDays && p.Tier != DeadlineTierOneDay {
			return nil, badParams("補件期限檔位 %q 不是 SEVEN_DAYS 或 ONE_DAY", p.Tier)
		}
		return StoreRecipient(ctx, r, p.StoreID)
	},
	Text: func(l uitext.Locale, p PayoutAccountDeadlineParams) (Content, error) {
		deadline := messageTime(l, p.Deadline)
		switch p.Tier {
		case DeadlineTierSevenDays:
			return Content{
				Title: text.PayoutAccountDeadlineSevenDaysTitle(l),
				Body:  text.PayoutAccountDeadlineSevenDaysBody(l, text.PayoutAccountDeadlineSevenDaysBodyArgs{Deadline: deadline}),
			}, nil
		case DeadlineTierOneDay:
			return Content{
				Title: text.PayoutAccountDeadlineOneDayTitle(l),
				Body:  text.PayoutAccountDeadlineOneDayBody(l, text.PayoutAccountDeadlineOneDayBodyArgs{Deadline: deadline}),
			}, nil
		}
		return Content{}, fmt.Errorf("補件期限檔位 %q 沒有文案", p.Tier)
	},
	DeepLink: func(PayoutAccountDeadlineParams) string { return sellerEarningsPath },
	Example:  PayoutAccountDeadlineParams{StoreID: exampleStoreID, Deadline: exampleDueAt, Tier: DeadlineTierSevenDays, OccurredAt: exampleAt},
})

type RfqInvitedParams struct {
	StoreID       ids.StoreID             `json:"store_id"`
	PublicationID ids.RfqPublicationID    `json:"publication_id"`
	InviteID      ids.PublicationInviteID `json:"invite_id"`
	OccurredAt    time.Time               `json:"occurred_at"`
}

var rfqInvited = Define(Definition[RfqInvitedParams]{
	Name:              "rfq_invited",
	Audiences:         []model.Audience{model.AudienceStore},
	Category:          model.CategoryProcurement,
	Presentation:      model.PresentationProcurement,
	Channels:          inboxPushEmail,
	IdempotencySource: "procurement.RfqPublished.Invites[].InviteID",
	IdempotencyKey:    func(p RfqInvitedParams) string { return p.InviteID.String() },
	OccurredAt:        func(p RfqInvitedParams) time.Time { return p.OccurredAt },
	Expand:            storeExpand(func(p RfqInvitedParams) ids.StoreID { return p.StoreID }),
	Text: func(l uitext.Locale, _ RfqInvitedParams) (Content, error) {
		return Content{Title: text.RfqInvitedTitle(l), Body: text.RfqInvitedBody(l)}, nil
	},
	DeepLink: func(p RfqInvitedParams) string { return sellerRfqsPath + "/" + p.PublicationID.String() },
	Example:  RfqInvitedParams{StoreID: exampleStoreID, PublicationID: ids.MustParse[ids.RfqPublicationID](exampleReportID.String()), InviteID: ids.MustParse[ids.PublicationInviteID](exampleRequestID.String()), OccurredAt: exampleAt},
})

func contentSourceLabel(l uitext.Locale, source string) (uitext.Message, error) {
	switch source {
	case ContentSourceSocial:
		return text.ContentSourceSocial(l), nil
	case ContentSourceReview:
		return text.ContentSourceReview(l), nil
	case ContentSourceMessage:
		return text.ContentSourceMessage(l), nil
	}
	return uitext.Message{}, fmt.Errorf("內容來源 %q 沒有文案", source)
}

type ContentHiddenParams struct {
	EnforcementID  ids.MeasureID   `json:"enforcement_id"`
	BuyerID        ids.BuyerID     `json:"buyer_id"`
	Source         string          `json:"source"`
	Category       policy.Category `json:"category"`
	AppealDeadline time.Time       `json:"appeal_deadline"`
	OccurredAt     time.Time       `json:"occurred_at"`
}

type ContentHideLiftedParams struct {
	EnforcementID ids.MeasureID `json:"enforcement_id"`
	BuyerID       ids.BuyerID   `json:"buyer_id"`
	Source        string        `json:"source"`
	OccurredAt    time.Time     `json:"occurred_at"`
}

func authorDefinition[P any](d Definition[P], buyerID func(P) ids.BuyerID, enforcementID func(P) ids.MeasureID, occurredAt func(P) time.Time) Definition[P] {
	d.Audiences = []model.Audience{model.AudienceBuyer}
	d.Category = model.CategoryAccount
	d.Presentation = model.PresentationAccount
	d.Channels = inboxPush
	d.IdempotencyKey = func(p P) string { return enforcementID(p).String() }
	d.OccurredAt = occurredAt
	d.Expand = buyerExpand(buyerID)
	return d
}

var contentHidden = Define(authorDefinition(Definition[ContentHiddenParams]{
	Name:              "content_hidden",
	IdempotencySource: "moderation.BuyerMeasureCreated（內容下架）的 MeasureID",
	Text: func(l uitext.Locale, p ContentHiddenParams) (Content, error) {
		if p.EnforcementID.IsZero() || p.AppealDeadline.IsZero() {
			return Content{}, badParams("隱藏的通知缺認定 ID 或申覆期限")
		}
		source, err := contentSourceLabel(l, p.Source)
		if err != nil {
			return Content{}, err
		}
		reason, err := categoryLabel(l, p.Category)
		if err != nil {
			return Content{}, err
		}
		return withAppealDeadline(l, Content{
			Title:     text.ContentHiddenTitle(l),
			Body:      text.ContentHiddenBody(l, text.ContentHiddenBodyArgs{Source: source.String(), Time: messageTime(l, p.OccurredAt), Reason: reason.String()}),
			Fragments: []uitext.Message{source, reason},
		}, &p.AppealDeadline), nil
	},
	DeepLink: func(p ContentHiddenParams) string { return enforcementPath(p.EnforcementID) },
	Example: ContentHiddenParams{
		EnforcementID: exampleBuyerMeasureID, BuyerID: exampleBuyerID, Source: ContentSourceSocial, Category: policy.Spam,
		AppealDeadline: exampleAt.AddDate(1, 0, 0), OccurredAt: exampleAt,
	},
},
	func(p ContentHiddenParams) ids.BuyerID { return p.BuyerID },
	func(p ContentHiddenParams) ids.MeasureID { return p.EnforcementID },
	func(p ContentHiddenParams) time.Time { return p.OccurredAt }))

var contentHideLifted = Define(authorDefinition(Definition[ContentHideLiftedParams]{
	Name:              "content_hide_lifted",
	IdempotencySource: "moderation.BuyerMeasureEnded（內容下架）的 MeasureID",
	Text: func(l uitext.Locale, p ContentHideLiftedParams) (Content, error) {
		if p.EnforcementID.IsZero() {
			return Content{}, badParams("解除隱藏的通知缺認定 ID")
		}
		source, err := contentSourceLabel(l, p.Source)
		if err != nil {
			return Content{}, err
		}
		return Content{
			Title:     text.ContentHideLiftedTitle(l),
			Body:      text.ContentHideLiftedBody(l, text.ContentHideLiftedBodyArgs{Source: source.String(), Time: messageTime(l, p.OccurredAt)}),
			Fragments: []uitext.Message{source},
		}, nil
	},
	DeepLink: func(p ContentHideLiftedParams) string { return enforcementPath(p.EnforcementID) },
	Example:  ContentHideLiftedParams{EnforcementID: exampleBuyerMeasureID, BuyerID: exampleBuyerID, Source: ContentSourceReview, OccurredAt: exampleAt},
},
	func(p ContentHideLiftedParams) ids.BuyerID { return p.BuyerID },
	func(p ContentHideLiftedParams) ids.MeasureID { return p.EnforcementID },
	func(p ContentHideLiftedParams) time.Time { return p.OccurredAt }))

type ReportSubmissionParams struct {
	ReportID      ids.ReportID `json:"report_id"`
	SubmissionSeq int32        `json:"submission_seq,omitempty"`
	BuyerID       ids.BuyerID  `json:"buyer_id,omitzero"`
	StoreID       ids.StoreID  `json:"store_id,omitzero"`
	OccurredAt    time.Time    `json:"occurred_at"`
}

func reportSubmissionKey(p ReportSubmissionParams) string {
	if p.SubmissionSeq > 0 {
		return p.ReportID.String() + "/" + strconv.FormatInt(int64(p.SubmissionSeq), 10)
	}
	return p.ReportID.String()
}

func reportPath(id ids.ReportID) string { return "/account/reports/" + id.String() }

func buyerReporter(ctx context.Context, r Resolver, buyerID ids.BuyerID, storeID ids.StoreID) (*Expansion, error) {
	if !storeID.IsZero() {
		return nil, badParams("買家檢舉人的通知不能帶 store_id（%s）", storeID)
	}
	return BuyerRecipient(ctx, r, buyerID)
}

func storeReporter(ctx context.Context, r Resolver, buyerID ids.BuyerID, storeID ids.StoreID) (*Expansion, error) {
	if !buyerID.IsZero() {
		return nil, badParams("店家檢舉人的通知不能帶 buyer_id（%s）", buyerID)
	}
	return StoreRecipient(ctx, r, storeID)
}

func receivedText(l uitext.Locale, _ ReportSubmissionParams) (Content, error) {
	return Content{Title: text.ReportReceivedTitle(l), Body: text.ReportReceivedBody(l)}, nil
}

var reportReceived = Define(Definition[ReportSubmissionParams]{
	Name:              "report_received",
	Audiences:         []model.Audience{model.AudienceBuyer},
	Category:          model.CategoryAccount,
	Presentation:      model.PresentationAccount,
	Channels:          inboxPushEmail,
	IdempotencySource: "moderation.ReportReceived 的 ReportID 與 SubmissionSeq",
	IdempotencyKey:    reportSubmissionKey,
	OccurredAt:        func(p ReportSubmissionParams) time.Time { return p.OccurredAt },
	Expand: func(ctx context.Context, r Resolver, p ReportSubmissionParams) (*Expansion, error) {
		return buyerReporter(ctx, r, p.BuyerID, p.StoreID)
	},
	Text:     receivedText,
	DeepLink: func(p ReportSubmissionParams) string { return reportPath(p.ReportID) },
	Example:  ReportSubmissionParams{ReportID: exampleReportID, BuyerID: exampleBuyerID, OccurredAt: exampleAt},
})

var storeReportReceived = Define(Definition[ReportSubmissionParams]{
	Name:              "store_report_received",
	Audiences:         []model.Audience{model.AudienceStore},
	Category:          model.CategoryAccount,
	Presentation:      model.PresentationAccount,
	Channels:          inboxPushEmail,
	IdempotencySource: "moderation.ReportReceived 的 ReportID 與 SubmissionSeq（店家檢舉人）",
	IdempotencyKey:    reportSubmissionKey,
	OccurredAt:        func(p ReportSubmissionParams) time.Time { return p.OccurredAt },
	Expand: func(ctx context.Context, r Resolver, p ReportSubmissionParams) (*Expansion, error) {
		return storeReporter(ctx, r, p.BuyerID, p.StoreID)
	},
	Text:    receivedText,
	Example: ReportSubmissionParams{ReportID: exampleReportID, StoreID: exampleStoreID, OccurredAt: exampleAt},
})

var reportInsufficient = Define(Definition[ReportSubmissionParams]{
	Name:              "report_insufficient",
	Audiences:         []model.Audience{model.AudienceBuyer},
	Category:          model.CategoryAccount,
	Presentation:      model.PresentationAccount,
	Channels:          inboxPushEmail,
	IdempotencySource: "moderation.ReportMarkedInsufficient 的 ReportID 與 SubmissionSeq",
	IdempotencyKey:    reportSubmissionKey,
	OccurredAt:        func(p ReportSubmissionParams) time.Time { return p.OccurredAt },
	Expand: func(ctx context.Context, r Resolver, p ReportSubmissionParams) (*Expansion, error) {
		return buyerReporter(ctx, r, p.BuyerID, p.StoreID)
	},
	Text: func(l uitext.Locale, _ ReportSubmissionParams) (Content, error) {
		return Content{Title: text.ReportInsufficientTitle(l), Body: text.ReportInsufficientBody(l)}, nil
	},
	DeepLink: func(p ReportSubmissionParams) string { return reportPath(p.ReportID) },
	Example:  ReportSubmissionParams{ReportID: exampleReportID, BuyerID: exampleBuyerID, OccurredAt: exampleAt},
})

var storeReportInsufficient = Define(Definition[ReportSubmissionParams]{
	Name:              "store_report_insufficient",
	Audiences:         []model.Audience{model.AudienceStore},
	Category:          model.CategoryAccount,
	Presentation:      model.PresentationAccount,
	Channels:          inboxPushEmail,
	IdempotencySource: "moderation.ReportMarkedInsufficient 的 ReportID 與 SubmissionSeq（店家檢舉人）",
	IdempotencyKey:    reportSubmissionKey,
	OccurredAt:        func(p ReportSubmissionParams) time.Time { return p.OccurredAt },
	Expand: func(ctx context.Context, r Resolver, p ReportSubmissionParams) (*Expansion, error) {
		return storeReporter(ctx, r, p.BuyerID, p.StoreID)
	},
	Text: func(l uitext.Locale, _ ReportSubmissionParams) (Content, error) {
		return Content{Title: text.ReportInsufficientTitle(l), Body: text.ReportInsufficientStoreBody(l)}, nil
	},
	Example: ReportSubmissionParams{ReportID: exampleReportID, StoreID: exampleStoreID, OccurredAt: exampleAt},
})

type ReportResolvedParams struct {
	ReportID    ids.ReportID `json:"report_id"`
	BuyerID     ids.BuyerID  `json:"buyer_id,omitzero"`
	StoreID     ids.StoreID  `json:"store_id,omitzero"`
	Outcome     string       `json:"outcome"`
	CaseOutcome string       `json:"case_outcome,omitempty"`
	OccurredAt  time.Time    `json:"occurred_at"`
}

func reportOutcomeByMark(outcome string) bool {
	return outcome == ReportOutcomeDuplicate || outcome == ReportOutcomeAbusive
}

func checkReportOutcome(p ReportResolvedParams) error {
	if _, err := reportOutcomeLabel(uitext.ZhTW, p.Outcome); err != nil {
		return badParams("%v", err)
	}
	if !reportOutcomeByMark(p.Outcome) {
		if p.CaseOutcome != "" {
			return badParams("檢舉結果 %q 不帶案件結果", p.Outcome)
		}
		return nil
	}
	if p.CaseOutcome != ReportOutcomeActionTaken && p.CaseOutcome != ReportOutcomeNoViolation {
		return badParams("檢舉結果 %q 要帶案件結果（%q）", p.Outcome, p.CaseOutcome)
	}
	return nil
}

func reportOutcomeLabel(l uitext.Locale, outcome string) (uitext.Message, error) {
	switch outcome {
	case ReportOutcomeActionTaken:
		return text.ReportOutcomeActionTaken(l), nil
	case ReportOutcomeNoViolation:
		return text.ReportOutcomeNoViolation(l), nil
	case ReportOutcomeInsufficient:
		return text.ReportOutcomeInsufficient(l), nil
	case ReportOutcomeDuplicate:
		return text.ReportOutcomeDuplicate(l), nil
	case ReportOutcomeAbusive:
		return text.ReportOutcomeAbusive(l), nil
	}
	return uitext.Message{}, fmt.Errorf("檢舉結果 %q 沒有文案", outcome)
}

func resolvedText(l uitext.Locale, p ReportResolvedParams) (Content, error) {
	outcome, err := reportOutcomeLabel(l, p.Outcome)
	if err != nil {
		return Content{}, err
	}
	if !reportOutcomeByMark(p.Outcome) {
		return Content{
			Title:     text.ReportResolvedTitle(l),
			Body:      text.ReportResolvedBody(l, text.ReportResolvedBodyArgs{Outcome: outcome.String()}),
			Fragments: []uitext.Message{outcome},
		}, nil
	}
	caseOutcome, err := reportOutcomeLabel(l, p.CaseOutcome)
	if err != nil {
		return Content{}, err
	}
	return Content{
		Title:     text.ReportResolvedTitle(l),
		Body:      text.ReportResolvedBodyWithCase(l, text.ReportResolvedBodyWithCaseArgs{Outcome: outcome.String(), CaseOutcome: caseOutcome.String()}),
		Fragments: []uitext.Message{outcome, caseOutcome},
	}, nil
}

var reportResolved = Define(Definition[ReportResolvedParams]{
	Name:         "report_resolved",
	Audiences:    []model.Audience{model.AudienceBuyer},
	Category:     model.CategoryAccount,
	Presentation: model.PresentationAccount,
	Channels:     inboxPush,
	Spawned:      true,
	Expand: func(ctx context.Context, r Resolver, p ReportResolvedParams) (*Expansion, error) {
		if err := checkReportOutcome(p); err != nil {
			return nil, err
		}
		return BuyerRecipient(ctx, r, p.BuyerID)
	},
	Text:     resolvedText,
	DeepLink: func(p ReportResolvedParams) string { return reportPath(p.ReportID) },
	Example:  ReportResolvedParams{ReportID: exampleReportID, BuyerID: exampleBuyerID, Outcome: ReportOutcomeActionTaken, OccurredAt: exampleAt},
})

var storeReportResolved = Define(Definition[ReportResolvedParams]{
	Name:         "store_report_resolved",
	Audiences:    []model.Audience{model.AudienceStore},
	Category:     model.CategoryAccount,
	Presentation: model.PresentationAccount,
	Channels:     inboxPush,
	Spawned:      true,
	Expand: func(ctx context.Context, r Resolver, p ReportResolvedParams) (*Expansion, error) {
		if err := checkReportOutcome(p); err != nil {
			return nil, err
		}
		return StoreRecipient(ctx, r, p.StoreID)
	},
	Text:    resolvedText,
	Example: ReportResolvedParams{ReportID: exampleReportID, StoreID: exampleStoreID, Outcome: ReportOutcomeNoViolation, OccurredAt: exampleAt},
})

type ModerationCaseClosedParams struct {
	CaseID     ids.CaseID `json:"case_id"`
	Outcome    string     `json:"outcome"`
	OccurredAt time.Time  `json:"occurred_at"`
}

var ModerationCaseClosedParents = []string{"moderation_case_closed_buyers", "moderation_case_closed_stores"}

func moderationOutcome(outcome string) (string, error) {
	switch outcome {
	case ModerationOutcomeViolation:
		return ReportOutcomeActionTaken, nil
	case ModerationOutcomeNoViolation:
		return ReportOutcomeNoViolation, nil
	}
	return "", badParams("案件結果 %q 不是 VIOLATION 或 NO_VIOLATION", outcome)
}

func caseReporterTargets(ctx context.Context, r Resolver, p ModerationCaseClosedParams, req PageRequest, audience model.Audience) (TargetPage, error) {
	outcome, err := moderationOutcome(p.Outcome)
	if err != nil {
		return TargetPage{}, err
	}
	refs, err := r.CaseReporters(ctx, p.CaseID, audience, req.After, req.Limit)
	if err != nil {
		return TargetPage{}, fmt.Errorf("讀取案件的檢舉人：%w", err)
	}
	page := TargetPage{Next: req.After, Done: len(refs) < req.Limit}
	for _, ref := range refs {
		if ref.ID().Compare(page.Next) <= 0 {
			return TargetPage{}, fmt.Errorf("案件 %s 的檢舉人號碼 %s 沒有大於游標 %s", p.CaseID, ref.ID(), page.Next)
		}
		page.Next = ref.ID()
		child := ReportResolvedParams{ReportID: ref.ReportID, Outcome: outcome, OccurredAt: p.OccurredAt}
		switch ref.Mark {
		case "":
		case ReportOutcomeInsufficient:
			child.Outcome = ref.Mark
		case ReportOutcomeDuplicate, ReportOutcomeAbusive:
			child.Outcome, child.CaseOutcome = ref.Mark, outcome
		default:
			return TargetPage{}, fmt.Errorf("案件 %s 的檢舉標記 %q 沒有文案", p.CaseID, ref.Mark)
		}
		if buyerID, ok := ref.Buyer(); ok {
			child.BuyerID = buyerID
		} else if storeID, ok := ref.Store(); ok {
			child.StoreID = storeID
		} else {
			return TargetPage{}, fmt.Errorf("案件 %s 的檢舉人身分面 %q 不合法", p.CaseID, ref.Side())
		}
		page.Targets = append(page.Targets, Target{ID: ref.ID(), Params: child})
	}
	return page, nil
}

func caseClosedParent(name, child string, audience model.Audience) Entry {
	return Define(Definition[ModerationCaseClosedParams]{
		Name:              name,
		IdempotencySource: "moderation.CaseClosedEvent.CaseID",
		IdempotencyKey:    func(p ModerationCaseClosedParams) string { return p.CaseID.String() },
		OccurredAt:        func(p ModerationCaseClosedParams) time.Time { return p.OccurredAt },
		Broadcast: &Broadcast[ModerationCaseClosedParams]{
			Child: child,
			Targets: func(ctx context.Context, r Resolver, p ModerationCaseClosedParams, req PageRequest) (TargetPage, error) {
				return caseReporterTargets(ctx, r, p, req, audience)
			},
		},
		Example: ModerationCaseClosedParams{CaseID: exampleCaseID, Outcome: ModerationOutcomeViolation, OccurredAt: exampleAt},
	})
}

var (
	moderationCaseClosedBuyers = caseClosedParent(ModerationCaseClosedParents[0], "report_resolved", model.AudienceBuyer)
	moderationCaseClosedStores = caseClosedParent(ModerationCaseClosedParents[1], "store_report_resolved", model.AudienceStore)
)

const (
	DelegationReasonSellerRequest       = "SELLER_REQUEST"
	DelegationReasonPlatformMaintenance = "PLATFORM_MAINTENANCE"
	DelegationReasonContentGovernance   = "CONTENT_GOVERNANCE"
)

const (
	DelegationEndKindEnded   = "ENDED"
	DelegationEndKindExpired = "EXPIRED"
	DelegationEndKindRevoked = "REVOKED"
)

type DelegationSessionEndedParams struct {
	StoreID     ids.StoreID             `json:"store_id"`
	SessionID   ids.DelegationSessionID `json:"session_id"`
	Reason      string                  `json:"reason"`
	EndKind     string                  `json:"end_kind"`
	ReadCount   int64                   `json:"read_count"`
	ChangeCount int64                   `json:"change_count"`
	RevealCount int64                   `json:"reveal_count"`
	OccurredAt  time.Time               `json:"occurred_at"`
}

func delegationReasonText(l uitext.Locale, reason string) (string, error) {
	switch reason {
	case DelegationReasonSellerRequest:
		return text.DelegationSessionEndedReasonSellerRequest(l).String(), nil
	case DelegationReasonPlatformMaintenance:
		return text.DelegationSessionEndedReasonPlatformMaintenance(l).String(), nil
	case DelegationReasonContentGovernance:
		return text.DelegationSessionEndedReasonContentGovernance(l).String(), nil
	}
	return "", fmt.Errorf("代行理由 %q 沒有文案", reason)
}

var delegationSessionEnded = Define(withStore(Definition[DelegationSessionEndedParams]{
	Name:              "delegation_session_ended",
	IdempotencySource: "delegation.SessionEnded.SessionID",
	IdempotencyKey:    func(p DelegationSessionEndedParams) string { return p.SessionID.String() },
	OccurredAt:        func(p DelegationSessionEndedParams) time.Time { return p.OccurredAt },
	Expand:            storeExpand(func(p DelegationSessionEndedParams) ids.StoreID { return p.StoreID }),
	Text: func(l uitext.Locale, p DelegationSessionEndedParams) (Content, error) {
		reason, err := delegationReasonText(l, p.Reason)
		if err != nil {
			return Content{}, err
		}
		switch p.EndKind {
		case DelegationEndKindEnded:
			return Content{
				Title: text.DelegationSessionEndedEndedTitle(l),
				Body: text.DelegationSessionEndedEndedBody(l, text.DelegationSessionEndedEndedBodyArgs{
					Time: messageTime(l, p.OccurredAt), Reason: reason, Reads: int(p.ReadCount), Changes: int(p.ChangeCount), Reveals: int(p.RevealCount),
				}),
			}, nil
		case DelegationEndKindExpired:
			return Content{
				Title: text.DelegationSessionEndedExpiredTitle(l),
				Body: text.DelegationSessionEndedExpiredBody(l, text.DelegationSessionEndedExpiredBodyArgs{
					Time: messageTime(l, p.OccurredAt), Reason: reason, Reads: int(p.ReadCount), Changes: int(p.ChangeCount), Reveals: int(p.RevealCount),
				}),
			}, nil
		case DelegationEndKindRevoked:
			return Content{
				Title: text.DelegationSessionEndedRevokedTitle(l),
				Body: text.DelegationSessionEndedRevokedBody(l, text.DelegationSessionEndedRevokedBodyArgs{
					Time: messageTime(l, p.OccurredAt), Reason: reason, Reads: int(p.ReadCount), Changes: int(p.ChangeCount), Reveals: int(p.RevealCount),
				}),
			}, nil
		}
		return Content{}, fmt.Errorf("代行結束類別 %q 沒有文案", p.EndKind)
	},
	DeepLink: func(DelegationSessionEndedParams) string { return sellerDelegationPath },
	Example: DelegationSessionEndedParams{
		StoreID: exampleStoreID, SessionID: ids.MustParse[ids.DelegationSessionID]("0196a2b0-0000-7000-8000-000000000005"), Reason: DelegationReasonSellerRequest, EndKind: DelegationEndKindEnded, ReadCount: 3, ChangeCount: 2, RevealCount: 1, OccurredAt: exampleAt,
	},
}, inboxPushEmail))
