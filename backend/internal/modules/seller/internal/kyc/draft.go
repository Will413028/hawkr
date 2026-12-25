package kyc

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	sellertext "github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func setText(dst **string, v *string, limit int, field string, msg uitext.Message) error {
	if v == nil {
		return nil
	}
	t := trimtext.Trim(*v)
	if t == "" {
		*dst = nil
		return nil
	}
	if utf8.RuneCountInString(t) > limit {
		return apperr.ForUser(apperr.KindInvalidInput, msg).On(field)
	}
	*dst = &t
	return nil
}

func setNormalized(dst **string, v *string, field string, msg uitext.Message, normalize func(string) (string, bool)) error {
	if v == nil {
		return nil
	}
	if strings.TrimSpace(*v) == "" {
		*dst = nil
		return nil
	}
	n, ok := normalize(*v)
	if !ok {
		return apperr.ForUser(apperr.KindInvalidInput, msg).On(field)
	}
	*dst = &n
	return nil
}

func setDate(dst **time.Time, v *string, now time.Time, field string, msg uitext.Message) error {
	if v == nil {
		return nil
	}
	if strings.TrimSpace(*v) == "" {
		*dst = nil
		return nil
	}
	d, ok := model.ParseDate(*v, now)
	if !ok {
		return apperr.ForUser(apperr.KindInvalidInput, msg).On(field)
	}
	*dst = &d
	return nil
}

func clearCompany(r *store.SellerKycApplication) {
	r.CompanyName, r.TaxID = nil, nil
	r.CompanyRegisterDate, r.CompanyPhone = nil, nil
	setCompanyAddress(r, nil)
}

func applyDraft(l uitext.Locale, base store.SellerKycApplication, in model.KYCDraftInput, create bool, now time.Time) (store.SellerKycApplication, draftDiff, error) {
	next, err := mergeDraft(l, base, in, create, now)
	if err != nil || create {
		return next, draftDiff{}, err
	}
	return next, diffRows(base, next), nil
}

func mergeDraft(l uitext.Locale, base store.SellerKycApplication, in model.KYCDraftInput, create bool, now time.Time) (store.SellerKycApplication, error) {
	next := base
	if create && in.SellerType == nil {
		return next, apperr.ForUser(apperr.KindInvalidInput, sellertext.KycSellerTypeRequired(l)).On("SellerType")
	}
	if in.SellerType != nil {
		switch *in.SellerType {
		case model.KYCIndividual:
			if next.SellerType == string(model.KYCCompany) {
				clearCompany(&next)
			}
		case model.KYCCompany:
		default:
			return next, apperr.DeveloperOnly(apperr.KindInvalidInput, "seller type is invalid").On("SellerType")
		}
		next.SellerType = string(*in.SellerType)
	}
	individual := next.SellerType == string(model.KYCIndividual)
	if individual && (in.CompanyName != nil || in.TaxID != nil || in.CompanyRegisterDate != nil ||
		in.CompanyAddress != nil || in.CompanyPhone != nil) {
		return next, apperr.ForUser(apperr.KindInvalidInput, sellertext.KycIndividualNoCompany(l)).On("SellerType")
	}
	for _, step := range []func() error{
		func() error {
			return setText(&next.ProductType, in.ProductType, 100, "ProductType", sellertext.KycProductTypeTooLong(l, sellertext.KycProductTypeTooLongArgs{Max: 100}))
		},
		func() error {
			return setNormalized(&next.WebsiteUrl, in.WebsiteURL, "WebsiteURL", sellertext.ProfileWebsiteInvalid(l), model.NormalizeWebsiteURL)
		},
		func() error {
			return setText(&next.CompanyName, in.CompanyName, 200, "CompanyName", sellertext.KycCompanyNameTooLong(l, sellertext.KycCompanyNameTooLongArgs{Max: 200}))
		},
		func() error {
			return setNormalized(&next.TaxID, in.TaxID, "TaxID", sellertext.KycTaxIdInvalid(l), model.NormalizeTaxID)
		},
		func() error {
			return setDate(&next.CompanyRegisterDate, in.CompanyRegisterDate, now, "CompanyRegisterDate", sellertext.KycCompanyRegisterDateInvalid(l))
		},
		func() error {
			if in.CompanyAddress == nil {
				return nil
			}
			address, err := model.NormalizeAddress(in.CompanyAddress, "company_address")
			if err != nil {
				return err
			}
			setCompanyAddress(&next, address)
			return nil
		},
		func() error {
			return setNormalized(&next.CompanyPhone, in.CompanyPhone, "CompanyPhone", sellertext.KycCompanyPhoneInvalid(l), model.NormalizeLandline)
		},
	} {
		if err := step(); err != nil {
			return next, err
		}
	}
	return next, nil
}
