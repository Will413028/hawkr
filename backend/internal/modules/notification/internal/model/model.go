package model

import "slices"

type Audience string

const (
	AudienceBuyer Audience = "BUYER"
	AudienceStore Audience = "STORE"
)

func Audiences() []Audience { return []Audience{AudienceBuyer, AudienceStore} }

type Channel string

const (
	ChannelInbox Channel = "INBOX"
	ChannelPush  Channel = "PUSH"
	ChannelEmail Channel = "EMAIL"
)

func Channels() []Channel { return []Channel{ChannelInbox, ChannelPush, ChannelEmail} }

func DeliveryChannel(c Channel) bool { return c == ChannelPush || c == ChannelEmail }

type PrefCategory string

const (
	CategoryOrder      PrefCategory = "ORDER"
	CategoryAftersales PrefCategory = "AFTERSALES"
	CategoryPayout     PrefCategory = "PAYOUT"
	CategoryAccount    PrefCategory = "ACCOUNT"

	CategoryChat              PrefCategory = "CHAT"
	CategoryReview            PrefCategory = "REVIEW"
	CategoryComment           PrefCategory = "COMMENT"
	CategoryLike              PrefCategory = "LIKE"
	CategoryFollow            PrefCategory = "FOLLOW"
	CategoryFollowedStorePost PrefCategory = "FOLLOWED_STORE_POST"
	CategoryProcurement       PrefCategory = "PROCUREMENT"

	CategoryCoupon  PrefCategory = "COUPON"
	CategoryRestock PrefCategory = "RESTOCK"

	CategoryAnnouncement PrefCategory = "ANNOUNCEMENT"
)

type CategoryClass string

const (
	ClassTransactional CategoryClass = "TRANSACTIONAL"
	ClassInteraction   CategoryClass = "INTERACTION"
	ClassMarketing     CategoryClass = "MARKETING"

	ClassSystem CategoryClass = "SYSTEM"
)

type categoryDef struct {
	category    PrefCategory
	class       CategoryClass
	audiences   []Audience
	locked      []Channel
	undelivered []Channel
}

var transactionalLocked = []Channel{ChannelInbox, ChannelEmail}

var announcementLocked = []Channel{ChannelInbox}

var (
	bothAudiences = []Audience{AudienceBuyer, AudienceStore}
	buyerOnly     = []Audience{AudienceBuyer}
	storeOnly     = []Audience{AudienceStore}
)

var categoryDefs = []categoryDef{
	{CategoryOrder, ClassTransactional, bothAudiences, transactionalLocked, nil},
	{CategoryAftersales, ClassTransactional, bothAudiences, transactionalLocked, nil},
	{CategoryPayout, ClassTransactional, storeOnly, transactionalLocked, nil},
	{CategoryAccount, ClassTransactional, bothAudiences, transactionalLocked, nil},
	{CategoryChat, ClassInteraction, bothAudiences, nil, nil},
	{CategoryReview, ClassInteraction, storeOnly, nil, nil},
	{CategoryComment, ClassInteraction, bothAudiences, nil, nil},
	{CategoryLike, ClassInteraction, bothAudiences, nil, nil},
	{CategoryFollow, ClassInteraction, storeOnly, nil, nil},
	{CategoryFollowedStorePost, ClassInteraction, buyerOnly, nil, nil},
	{CategoryProcurement, ClassInteraction, storeOnly, nil, nil},
	{CategoryCoupon, ClassMarketing, buyerOnly, nil, nil},
	{CategoryRestock, ClassMarketing, buyerOnly, nil, nil},
	{CategoryAnnouncement, ClassSystem, bothAudiences, announcementLocked, []Channel{ChannelEmail}},
}

func Categories() []PrefCategory {
	out := make([]PrefCategory, len(categoryDefs))
	for i, d := range categoryDefs {
		out[i] = d.category
	}
	return out
}

func CategoriesFor(a Audience) []PrefCategory {
	var out []PrefCategory
	for _, d := range categoryDefs {
		if slices.Contains(d.audiences, a) {
			out = append(out, d.category)
		}
	}
	return out
}

func lookupCategory(c PrefCategory) (categoryDef, bool) {
	for _, d := range categoryDefs {
		if d.category == c {
			return d, true
		}
	}
	return categoryDef{}, false
}

func ValidCategory(c PrefCategory) bool {
	_, ok := lookupCategory(c)
	return ok
}

func ValidCategoryFor(a Audience, c PrefCategory) bool {
	d, ok := lookupCategory(c)
	return ok && slices.Contains(d.audiences, a)
}

func ClassOf(c PrefCategory) (CategoryClass, bool) {
	d, ok := lookupCategory(c)
	return d.class, ok
}

func Delivers(a Audience, c PrefCategory, ch Channel) bool {
	d, ok := lookupCategory(c)
	return ok && slices.Contains(d.audiences, a) && slices.Contains(Channels(), ch) && !slices.Contains(d.undelivered, ch)
}

func Disableable(a Audience, c PrefCategory, ch Channel) bool {
	d, ok := lookupCategory(c)
	if !ok || !slices.Contains(d.audiences, a) || !Delivers(a, c, ch) {
		return false
	}
	return !slices.Contains(d.locked, ch)
}

func DefaultEnabled(PrefCategory, Channel) bool { return true }

type Presentation string

const (
	PresentationOrder       Presentation = "ORDER"
	PresentationRefund      Presentation = "REFUND"
	PresentationPayout      Presentation = "PAYOUT"
	PresentationMessage     Presentation = "MESSAGE"
	PresentationSocial      Presentation = "SOCIAL"
	PresentationReview      Presentation = "REVIEW"
	PresentationPromotion   Presentation = "PROMOTION"
	PresentationProcurement Presentation = "PROCUREMENT"
	PresentationAccount     Presentation = "ACCOUNT"
	PresentationSystem      Presentation = "SYSTEM"
)

func Presentations() []Presentation {
	return []Presentation{
		PresentationOrder, PresentationRefund, PresentationPayout, PresentationMessage, PresentationSocial,
		PresentationReview, PresentationPromotion, PresentationProcurement, PresentationAccount, PresentationSystem,
	}
}

type StateHint string

const (
	StateHintNone         StateHint = ""
	StateHintOrder        StateHint = "ORDER"
	StateHintAfterSale    StateHint = "AFTER_SALE"
	StateHintSellerStatus StateHint = "SELLER_STATUS"
)

func StateHints() []StateHint {
	return []StateHint{StateHintOrder, StateHintAfterSale, StateHintSellerStatus}
}
