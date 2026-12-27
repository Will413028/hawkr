package policy

import (
	"slices"

	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
)

type Category string

const (
	FoodSafety Category = "FOOD_SAFETY"

	ProhibitedGoods Category = "PROHIBITED_GOODS"

	UnlicensedSale Category = "UNLICENSED_SALE"

	MisleadingInfo Category = "MISLEADING_INFO"

	FakeCertification Category = "FAKE_CERTIFICATION"

	Counterfeit Category = "COUNTERFEIT"

	IPInfringement Category = "IP_INFRINGEMENT"

	Fraud Category = "FRAUD"

	OffPlatformTrade Category = "OFF_PLATFORM_TRADE"

	Privacy Category = "PRIVACY"

	Impersonation Category = "IMPERSONATION"

	PlatformAbuse Category = "PLATFORM_ABUSE"

	Other Category = "OTHER"

	Spam Category = "SPAM"

	Harassment Category = "HARASSMENT"

	Hate Category = "HATE"

	SexualContent Category = "SEXUAL_CONTENT"
)

func Values() []Category {
	return []Category{
		FoodSafety, ProhibitedGoods, UnlicensedSale, MisleadingInfo, FakeCertification, Counterfeit, IPInfringement,
		Fraud, OffPlatformTrade, Privacy, Impersonation, PlatformAbuse, Other, Spam, Harassment, Hate, SexualContent,
	}
}

func Community() []Category { return []Category{Spam, Harassment, Hate, SexualContent} }

func ReporterSelectable() []Category { return slices.Clone(acceptedSellerCreateReportRequestCategory) }

func ReporterSelectableFor(kind contentkind.Kind) []Category {
	applicable := AppliesTo(kind)
	if len(applicable) == 0 {
		return nil
	}
	return slices.DeleteFunc(Values(), func(c Category) bool {
		return c == PlatformAbuse || c != Other && !slices.Contains(applicable, c)
	})
}

func Assessable() []Category { return without(Values(), Other) }

func StoreAssessable() []Category { return slices.Clone(storeAssessableCategoriesGenerated) }

func AppliesTo(kind contentkind.Kind) []Category {
	return slices.Clone(applicableCategoriesByKind[kind])
}

func CommunityAssessable() []Category {
	return slices.Clone(communityAssessableCategoriesGenerated)
}

func CommunityReporterSelectable() []Category {
	return slices.Clone(acceptedModerationSubmitReportRequestCategory)
}

func (c Category) ReporterSelectable() bool {
	return slices.Contains(acceptedSellerCreateReportRequestCategory, c)
}

func (c Category) Assessable() bool { return c != Other && c.valid() }

func (c Category) StoreAssessable() bool { return slices.Contains(StoreAssessable(), c) }

func (c Category) AppliesTo(kind contentkind.Kind) bool {
	return slices.Contains(applicableCategoriesByKind[kind], c)
}

func (c Category) ApplicableContentKinds() []contentkind.Kind {
	kinds := []contentkind.Kind{contentkind.Product, contentkind.Post}
	return slices.DeleteFunc(kinds, func(kind contentkind.Kind) bool { return !c.AppliesTo(kind) })
}

func (c Category) CommunityReporterSelectable() bool {
	return slices.Contains(acceptedModerationSubmitReportRequestCategory, c)
}

func (c Category) CommunityAssessable() bool { return slices.Contains(CommunityAssessable(), c) }

func (c Category) Community() bool { return slices.Contains(Community(), c) }

func (c Category) valid() bool { return slices.Contains(Values(), c) }

func without(values []Category, excluded ...Category) []Category {
	return slices.DeleteFunc(values, func(c Category) bool { return slices.Contains(excluded, c) })
}
