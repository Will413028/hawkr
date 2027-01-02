package registry

import (
	"strconv"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const (
	BuyerMeasureWarning     = "WARNING"
	BuyerMeasureRestriction = "BUYER_RESTRICTION"
	BuyerMeasureSuspension  = "ACCOUNT_SUSPENSION"

	BuyerMeasureEndRevoked = "REVOKED"
	BuyerMeasureEndExpired = "EXPIRED"
)

type BuyerMeasureIssuedParams struct {
	AccountID      ids.AccountID   `json:"account_id"`
	MeasureID      ids.MeasureID   `json:"measure_id"`
	Kind           string          `json:"kind"`
	Category       policy.Category `json:"category"`
	EndsAt         *time.Time      `json:"ends_at"`
	OtherActive    bool            `json:"other_active"`
	OccurredAt     time.Time       `json:"occurred_at"`
	AppealDeadline *time.Time      `json:"appeal_deadline"`
}

type BuyerMeasureRevisedParams struct {
	AccountID      ids.AccountID `json:"account_id"`
	MeasureID      ids.MeasureID `json:"measure_id"`
	Kind           string        `json:"kind"`
	Revision       int32         `json:"revision"`
	EndsAt         *time.Time    `json:"ends_at"`
	OtherActive    bool          `json:"other_active"`
	OccurredAt     time.Time     `json:"occurred_at"`
	AppealDeadline *time.Time    `json:"appeal_deadline"`
}

type BuyerMeasureEndedParams struct {
	AccountID      ids.AccountID `json:"account_id"`
	MeasureID      ids.MeasureID `json:"measure_id"`
	Kind           string        `json:"kind"`
	Cause          string        `json:"cause"`
	OtherActive    bool          `json:"other_active"`
	OccurredAt     time.Time     `json:"occurred_at"`
	AppealDeadline *time.Time    `json:"appeal_deadline"`
}

type EnforcementAppealDecidedParams struct {
	AccountID     ids.AccountID        `json:"account_id"`
	RequestID     ids.MeasureRequestID `json:"request_id"`
	EnforcementID ids.MeasureID        `json:"enforcement_id"`
	Outcome       string               `json:"outcome"`
	OtherActive   bool                 `json:"other_active"`
	OccurredAt    time.Time            `json:"occurred_at"`
}

const (
	EnforcementAppealAccepted = "ACCEPTED"
	EnforcementAppealRejected = "REJECTED"
)

var (
	exampleBuyerMeasureID = ids.MustParse[ids.MeasureID]("0190a000-0000-7000-8000-000000000001")
	exampleBuyerRequestID = ids.MustParse[ids.MeasureRequestID]("0190a000-0000-7000-8000-000000000001")
	exampleAccountID      = ids.MustParse[ids.AccountID]("0190a000-0000-7000-8000-000000000008")
	exampleAt             = time.Date(2026, 11, 23, 4, 30, 0, 0, time.UTC)
)

var accountTypes = []Entry{buyerMeasureIssued, buyerMeasureRevised, buyerMeasureEnded, enforcementAppealDecided}

func enforcementPath(id ids.MeasureID) string { return "/account/enforcements/" + id.String() }

func withAppealDeadline(l uitext.Locale, c Content, deadline *time.Time) Content {
	if deadline == nil {
		return c
	}
	c.Fragments = append(c.Fragments, c.Body)
	c.Body = text.EnforcementWithAppealDeadline(l, text.EnforcementWithAppealDeadlineArgs{Body: c.Body.String(), Deadline: uitext.FormatDateTime(l, *deadline)})
	return c
}

func buyerMeasureDefinition[P any](d Definition[P], accountID func(P) ids.AccountID) Definition[P] {
	d.Audiences = []model.Audience{model.AudienceBuyer}
	d.Category = model.CategoryAccount
	d.Presentation = model.PresentationAccount
	d.Channels = []model.Channel{model.ChannelInbox, model.ChannelEmail}
	d.Recipient = func(p P) Recipient { return Recipient{AccountID: accountID(p)} }
	return d
}

func withOtherActive(l uitext.Locale, c Content, other bool) Content {
	if !other {
		return c
	}
	c.Fragments = append(c.Fragments, c.Body)
	c.Body = text.BuyerMeasureWithOtherActive(l, text.BuyerMeasureWithOtherActiveArgs{Body: c.Body.String()})
	return c
}

var buyerMeasureIssued = Define(buyerMeasureDefinition(Definition[BuyerMeasureIssuedParams]{
	Name:              "buyer_measure_issued",
	IdempotencySource: "moderation.BuyerMeasureCreated.MeasureID",
	IdempotencyKey:    func(p BuyerMeasureIssuedParams) string { return p.MeasureID.String() },
	OccurredAt:        func(p BuyerMeasureIssuedParams) time.Time { return p.OccurredAt },
	Text: func(l uitext.Locale, p BuyerMeasureIssuedParams) (Content, error) {
		reason, err := categoryLabel(l, p.Category)
		if err != nil {
			return Content{}, err
		}
		t, r := uitext.FormatDateTime(l, p.OccurredAt), reason.String()
		out := Content{Fragments: []uitext.Message{reason}}
		switch {
		case p.Kind == BuyerMeasureWarning && p.EndsAt == nil:
			out.Title = text.BuyerMeasureIssuedWarningTitle(l)
			out.Body = text.BuyerMeasureIssuedWarningBody(l, text.BuyerMeasureIssuedWarningBodyArgs{Time: t, Reason: r})
		case p.Kind == BuyerMeasureRestriction && p.EndsAt == nil:
			out.Title = text.BuyerMeasureIssuedRestrictionTitle(l)
			out.Body = text.BuyerMeasureIssuedRestrictionBodyOpen(l, text.BuyerMeasureIssuedRestrictionBodyOpenArgs{Time: t, Reason: r})
		case p.Kind == BuyerMeasureRestriction:
			out.Title = text.BuyerMeasureIssuedRestrictionTitle(l)
			out.Body = text.BuyerMeasureIssuedRestrictionBodyUntil(l, text.BuyerMeasureIssuedRestrictionBodyUntilArgs{Time: t, Reason: r, Until: uitext.FormatDateTime(l, *p.EndsAt)})
		case p.Kind == BuyerMeasureSuspension && p.EndsAt == nil:
			out.Title = text.BuyerMeasureIssuedSuspensionTitle(l)
			out.Body = text.BuyerMeasureIssuedSuspensionBodyOpen(l, text.BuyerMeasureIssuedSuspensionBodyOpenArgs{Time: t, Reason: r})
		case p.Kind == BuyerMeasureSuspension:
			out.Title = text.BuyerMeasureIssuedSuspensionTitle(l)
			out.Body = text.BuyerMeasureIssuedSuspensionBodyUntil(l, text.BuyerMeasureIssuedSuspensionBodyUntilArgs{Time: t, Reason: r, Until: uitext.FormatDateTime(l, *p.EndsAt)})
		default:
			return Content{}, badParams("買家措施種類 %q 與期限的組合不成立", p.Kind)
		}
		return withOtherActive(l, withAppealDeadline(l, out, p.AppealDeadline), p.OtherActive), nil
	},
	DeepLink: func(p BuyerMeasureIssuedParams) string { return enforcementPath(p.MeasureID) },
	Example:  BuyerMeasureIssuedParams{AccountID: exampleAccountID, MeasureID: exampleBuyerMeasureID, Kind: BuyerMeasureWarning, Category: policy.Spam, OccurredAt: exampleAt},
}, func(p BuyerMeasureIssuedParams) ids.AccountID { return p.AccountID }))

var buyerMeasureRevised = Define(buyerMeasureDefinition(Definition[BuyerMeasureRevisedParams]{
	Name:              "buyer_measure_revised",
	IdempotencySource: "moderation.BuyerMeasureRevised.MeasureID 與 Revision",
	IdempotencyKey: func(p BuyerMeasureRevisedParams) string {
		return p.MeasureID.String() + "/" + strconv.FormatInt(int64(p.Revision), 10)
	},
	OccurredAt: func(p BuyerMeasureRevisedParams) time.Time { return p.OccurredAt },
	Text: func(l uitext.Locale, p BuyerMeasureRevisedParams) (Content, error) {
		t := uitext.FormatDateTime(l, p.OccurredAt)
		var out Content
		switch {
		case p.Kind == BuyerMeasureRestriction && p.EndsAt == nil:
			out.Title = text.BuyerMeasureRevisedRestrictionTitle(l)
			out.Body = text.BuyerMeasureRevisedRestrictionBodyOpen(l, text.BuyerMeasureRevisedRestrictionBodyOpenArgs{Time: t})
		case p.Kind == BuyerMeasureRestriction:
			out.Title = text.BuyerMeasureRevisedRestrictionTitle(l)
			out.Body = text.BuyerMeasureRevisedRestrictionBodyUntil(l, text.BuyerMeasureRevisedRestrictionBodyUntilArgs{Time: t, Until: uitext.FormatDateTime(l, *p.EndsAt)})
		case p.Kind == BuyerMeasureSuspension && p.EndsAt == nil:
			out.Title = text.BuyerMeasureRevisedSuspensionTitle(l)
			out.Body = text.BuyerMeasureRevisedSuspensionBodyOpen(l, text.BuyerMeasureRevisedSuspensionBodyOpenArgs{Time: t})
		case p.Kind == BuyerMeasureSuspension:
			out.Title = text.BuyerMeasureRevisedSuspensionTitle(l)
			out.Body = text.BuyerMeasureRevisedSuspensionBodyUntil(l, text.BuyerMeasureRevisedSuspensionBodyUntilArgs{Time: t, Until: uitext.FormatDateTime(l, *p.EndsAt)})
		default:
			return Content{}, badParams("買家措施種類 %q 沒有期限可改", p.Kind)
		}
		return withOtherActive(l, withAppealDeadline(l, out, p.AppealDeadline), p.OtherActive), nil
	},
	DeepLink: func(p BuyerMeasureRevisedParams) string { return enforcementPath(p.MeasureID) },
	Example:  BuyerMeasureRevisedParams{AccountID: exampleAccountID, MeasureID: exampleBuyerMeasureID, Kind: BuyerMeasureRestriction, Revision: 2, OccurredAt: exampleAt},
}, func(p BuyerMeasureRevisedParams) ids.AccountID { return p.AccountID }))

var buyerMeasureEnded = Define(buyerMeasureDefinition(Definition[BuyerMeasureEndedParams]{
	Name:              "buyer_measure_ended",
	IdempotencySource: "moderation.BuyerMeasureEnded.MeasureID 與 Cause",
	IdempotencyKey:    func(p BuyerMeasureEndedParams) string { return p.MeasureID.String() + "/" + p.Cause },
	OccurredAt:        func(p BuyerMeasureEndedParams) time.Time { return p.OccurredAt },
	Text: func(l uitext.Locale, p BuyerMeasureEndedParams) (Content, error) {
		t := uitext.FormatDateTime(l, p.OccurredAt)
		var out Content
		switch {
		case p.Kind == BuyerMeasureWarning && p.Cause == BuyerMeasureEndRevoked:
			out.Title = text.BuyerMeasureEndedWarningTitle(l)
			out.Body = text.BuyerMeasureEndedWarningBodyRevoked(l, text.BuyerMeasureEndedWarningBodyRevokedArgs{Time: t})
		case p.Kind == BuyerMeasureRestriction && p.Cause == BuyerMeasureEndRevoked:
			out.Title = text.BuyerMeasureEndedRestrictionTitle(l)
			out.Body = text.BuyerMeasureEndedRestrictionBodyRevoked(l, text.BuyerMeasureEndedRestrictionBodyRevokedArgs{Time: t})
		case p.Kind == BuyerMeasureRestriction && p.Cause == BuyerMeasureEndExpired:
			out.Title = text.BuyerMeasureEndedRestrictionTitle(l)
			out.Body = text.BuyerMeasureEndedRestrictionBodyExpired(l, text.BuyerMeasureEndedRestrictionBodyExpiredArgs{Time: t})
		case p.Kind == BuyerMeasureSuspension && p.Cause == BuyerMeasureEndRevoked:
			out.Title = text.BuyerMeasureEndedSuspensionTitle(l)
			out.Body = text.BuyerMeasureEndedSuspensionBodyRevoked(l, text.BuyerMeasureEndedSuspensionBodyRevokedArgs{Time: t})
		case p.Kind == BuyerMeasureSuspension && p.Cause == BuyerMeasureEndExpired:
			out.Title = text.BuyerMeasureEndedSuspensionTitle(l)
			out.Body = text.BuyerMeasureEndedSuspensionBodyExpired(l, text.BuyerMeasureEndedSuspensionBodyExpiredArgs{Time: t})
		default:
			return Content{}, badParams("買家措施種類 %q 與結束原因 %q 的組合不成立", p.Kind, p.Cause)
		}
		return withOtherActive(l, withAppealDeadline(l, out, p.AppealDeadline), p.OtherActive), nil
	},
	DeepLink: func(p BuyerMeasureEndedParams) string { return enforcementPath(p.MeasureID) },
	Example:  BuyerMeasureEndedParams{AccountID: exampleAccountID, MeasureID: exampleBuyerMeasureID, Kind: BuyerMeasureRestriction, Cause: BuyerMeasureEndRevoked, OccurredAt: exampleAt},
}, func(p BuyerMeasureEndedParams) ids.AccountID { return p.AccountID }))

var enforcementAppealDecided = Define(buyerMeasureDefinition(Definition[EnforcementAppealDecidedParams]{
	Name:              "enforcement_appeal_decided",
	IdempotencySource: "moderation.EnforcementAppealDecided.RequestID",
	IdempotencyKey:    func(p EnforcementAppealDecidedParams) string { return p.RequestID.String() },
	OccurredAt:        func(p EnforcementAppealDecidedParams) time.Time { return p.OccurredAt },
	Text: func(l uitext.Locale, p EnforcementAppealDecidedParams) (Content, error) {
		t := uitext.FormatDateTime(l, p.OccurredAt)
		out := Content{Title: text.EnforcementAppealDecidedTitle(l)}
		switch p.Outcome {
		case EnforcementAppealAccepted:
			out.Body = text.EnforcementAppealDecidedBodyAccepted(l, text.EnforcementAppealDecidedBodyAcceptedArgs{Time: t})
		case EnforcementAppealRejected:
			out.Body = text.EnforcementAppealDecidedBodyRejected(l, text.EnforcementAppealDecidedBodyRejectedArgs{Time: t})
		default:
			return Content{}, badParams("申覆結果 %q 不成立", p.Outcome)
		}
		return withOtherActive(l, out, p.OtherActive), nil
	},
	DeepLink: func(p EnforcementAppealDecidedParams) string { return enforcementPath(p.EnforcementID) },
	Example:  EnforcementAppealDecidedParams{AccountID: exampleAccountID, RequestID: exampleBuyerRequestID, EnforcementID: exampleBuyerMeasureID, Outcome: EnforcementAppealAccepted, OccurredAt: exampleAt},
}, func(p EnforcementAppealDecidedParams) ids.AccountID { return p.AccountID }))
