package registry

import (
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type AccountSuspendedParams struct {
	AccountID    int64           `json:"account_id"`
	SuspensionID uuid.UUID       `json:"suspension_id"`
	Category     policy.Category `json:"category"`
	SuspendedAt  time.Time       `json:"suspended_at"`
}

type AccountUnsuspendedParams struct {
	AccountID    int64     `json:"account_id"`
	SuspensionID uuid.UUID `json:"suspension_id"`
	ReleasedAt   time.Time `json:"released_at"`
}

type BuyerRestrictedParams struct {
	AccountID     int64           `json:"account_id"`
	RestrictionID uuid.UUID       `json:"restriction_id"`
	Category      policy.Category `json:"category"`
	RestrictedAt  time.Time       `json:"restricted_at"`
}

type BuyerRestrictionLiftedParams struct {
	AccountID     int64     `json:"account_id"`
	RestrictionID uuid.UUID `json:"restriction_id"`
	LiftedAt      time.Time `json:"lifted_at"`
}

var (
	exampleSuspensionID = uuid.MustParse("0190a000-0000-7000-8000-000000000001")
	exampleAt           = time.Date(2026, 11, 23, 4, 30, 0, 0, time.UTC)
)

var accountTypes = []Entry{accountSuspended, accountUnsuspended, buyerRestricted, buyerRestrictionLifted}

var accountSuspended = Define(Definition[AccountSuspendedParams]{
	Name:              "account_suspended",
	Audiences:         []model.Audience{model.AudienceBuyer},
	Category:          model.CategoryAccount,
	Presentation:      model.PresentationAccount,
	Channels:          []model.Channel{model.ChannelInbox, model.ChannelEmail},
	IdempotencySource: "identity.AccountSuspended.SuspensionID",
	IdempotencyKey:    func(p AccountSuspendedParams) string { return p.SuspensionID.String() },
	OccurredAt:        func(p AccountSuspendedParams) time.Time { return p.SuspendedAt },
	Recipient:         func(p AccountSuspendedParams) Recipient { return Recipient{AccountID: p.AccountID} },
	Text: func(l uitext.Locale, p AccountSuspendedParams) (Content, error) {
		reason, err := categoryLabel(l, p.Category)
		if err != nil {
			return Content{}, err
		}
		return Content{
			Title:     text.AccountSuspendedTitle(l),
			Body:      text.AccountSuspendedBody(l, text.AccountSuspendedBodyArgs{Reason: reason.String(), Time: uitext.FormatDateTime(l, p.SuspendedAt)}),
			Fragments: []uitext.Message{reason},
		}, nil
	},
	Example: AccountSuspendedParams{AccountID: 42, SuspensionID: exampleSuspensionID, Category: policy.Spam, SuspendedAt: exampleAt},
})

var accountUnsuspended = Define(Definition[AccountUnsuspendedParams]{
	Name:              "account_unsuspended",
	Audiences:         []model.Audience{model.AudienceBuyer},
	Category:          model.CategoryAccount,
	Presentation:      model.PresentationAccount,
	Channels:          []model.Channel{model.ChannelInbox, model.ChannelEmail},
	IdempotencySource: "identity.AccountUnsuspended.SuspensionID",
	IdempotencyKey:    func(p AccountUnsuspendedParams) string { return p.SuspensionID.String() },
	OccurredAt:        func(p AccountUnsuspendedParams) time.Time { return p.ReleasedAt },
	Recipient:         func(p AccountUnsuspendedParams) Recipient { return Recipient{AccountID: p.AccountID} },
	Text: func(l uitext.Locale, p AccountUnsuspendedParams) (Content, error) {
		return Content{
			Title: text.AccountUnsuspendedTitle(l),
			Body:  text.AccountUnsuspendedBody(l, text.AccountUnsuspendedBodyArgs{Time: uitext.FormatDateTime(l, p.ReleasedAt)}),
		}, nil
	},
	Example: AccountUnsuspendedParams{AccountID: 42, SuspensionID: exampleSuspensionID, ReleasedAt: exampleAt},
})

var buyerRestricted = Define(Definition[BuyerRestrictedParams]{
	Name:              "buyer_restricted",
	Audiences:         []model.Audience{model.AudienceBuyer},
	Category:          model.CategoryAccount,
	Presentation:      model.PresentationAccount,
	Channels:          []model.Channel{model.ChannelInbox, model.ChannelEmail},
	IdempotencySource: "buyer.BuyerRestricted.RestrictionID",
	IdempotencyKey:    func(p BuyerRestrictedParams) string { return p.RestrictionID.String() },
	OccurredAt:        func(p BuyerRestrictedParams) time.Time { return p.RestrictedAt },
	Recipient:         func(p BuyerRestrictedParams) Recipient { return Recipient{AccountID: p.AccountID} },
	Text: func(l uitext.Locale, p BuyerRestrictedParams) (Content, error) {
		reason, err := categoryLabel(l, p.Category)
		if err != nil {
			return Content{}, err
		}
		return Content{
			Title:     text.BuyerRestrictedTitle(l),
			Body:      text.BuyerRestrictedBody(l, text.BuyerRestrictedBodyArgs{Reason: reason.String(), Time: uitext.FormatDateTime(l, p.RestrictedAt)}),
			Fragments: []uitext.Message{reason},
		}, nil
	},
	Example: BuyerRestrictedParams{AccountID: 42, RestrictionID: exampleSuspensionID, Category: policy.Spam, RestrictedAt: exampleAt},
})

var buyerRestrictionLifted = Define(Definition[BuyerRestrictionLiftedParams]{
	Name:              "buyer_restriction_lifted",
	Audiences:         []model.Audience{model.AudienceBuyer},
	Category:          model.CategoryAccount,
	Presentation:      model.PresentationAccount,
	Channels:          []model.Channel{model.ChannelInbox, model.ChannelEmail},
	IdempotencySource: "buyer.BuyerRestrictionLifted.RestrictionID",
	IdempotencyKey:    func(p BuyerRestrictionLiftedParams) string { return p.RestrictionID.String() },
	OccurredAt:        func(p BuyerRestrictionLiftedParams) time.Time { return p.LiftedAt },
	Recipient:         func(p BuyerRestrictionLiftedParams) Recipient { return Recipient{AccountID: p.AccountID} },
	Text: func(l uitext.Locale, p BuyerRestrictionLiftedParams) (Content, error) {
		return Content{
			Title: text.BuyerRestrictionLiftedTitle(l),
			Body:  text.BuyerRestrictionLiftedBody(l, text.BuyerRestrictionLiftedBodyArgs{Time: uitext.FormatDateTime(l, p.LiftedAt)}),
		}, nil
	},
	Example: BuyerRestrictionLiftedParams{AccountID: 42, RestrictionID: exampleSuspensionID, LiftedAt: exampleAt},
})
