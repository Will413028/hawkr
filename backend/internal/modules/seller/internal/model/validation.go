package model

import (
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/emailaddr"
	"github.com/Will413028/hawkr/backend/internal/platform/phone"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func Text(value string) *string {
	value = trimtext.Trim(value)
	if value == "" {
		return nil
	}
	return &value
}

func Required(value string, limit int, field string, invalid func(limit int) uitext.Message) (string, error) {
	value = trimtext.Trim(value)
	if n := utf8.RuneCountInString(value); n == 0 || n > limit {
		return "", apperr.ForUser(apperr.KindInvalidInput, invalid(limit)).On(field)
	}
	return value, nil
}

func Optional(value string, limit int, field string, tooLong func(limit int) uitext.Message) (*string, error) {
	text := Text(value)
	if text != nil && utf8.RuneCountInString(*text) > limit {
		return nil, apperr.ForUser(apperr.KindInvalidInput, tooLong(limit)).On(field)
	}
	return text, nil
}

func OneOf[T ~string](value T, values []T, field string, invalid *apperr.Error) error {
	if !slices.Contains(values, value) {
		return invalid.On(field)
	}
	return nil
}

const NoteBodyMaxRunes = 2000

func NoteBody(body, field string) (string, error) {
	trimmed := trimtext.Trim(body)
	if n := utf8.RuneCountInString(trimmed); n == 0 || n > NoteBodyMaxRunes {
		return "", apperr.ForUser(apperr.KindInvalidInput, text.NoteBodyLength()).On(field)
	}
	return trimmed, nil
}

func Deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func FirstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func Normalize(l uitext.Locale, p *Profile) error {
	p.StoreName = trimtext.Trim(p.StoreName)
	if n := utf8.RuneCountInString(p.StoreName); n == 0 || n > 100 {
		return apperr.ForUser(apperr.KindInvalidInput, text.ProfileStoreNameLength(l, text.ProfileStoreNameLengthArgs{Max: 100})).On("StoreName")
	}
	if err := maxRunes(p.Description, 2000, "Description", text.ProfileDescriptionTooLong(l, text.ProfileDescriptionTooLongArgs{Max: 2000})); err != nil {
		return err
	}
	if p.ContactPhone != nil {
		normalized := phone.NormalizeToLocal(*p.ContactPhone)
		if !phone.Valid(normalized) {
			return apperr.ForUser(apperr.KindInvalidInput, text.ProfileContactPhoneInvalid(l)).On("ContactPhone")
		}
		p.ContactPhone = &normalized
	}
	if err := normalizeContact(l, p); err != nil {
		return err
	}
	if err := normalizeAddress(p); err != nil {
		return err
	}
	if err := maxRunes(p.Prize, 255, "Prize", text.ProfilePrizeTooLong(l, text.ProfilePrizeTooLongArgs{Max: 255})); err != nil {
		return err
	}
	if p.WebsiteURL != nil {
		normalized, ok := websiteURL(*p.WebsiteURL)
		if !ok {
			return apperr.ForUser(apperr.KindInvalidInput, text.ProfileWebsiteInvalid(l)).On("WebsiteURL")
		}
		p.WebsiteURL = &normalized
	}
	return nil
}

const (
	ContactNameMaxRunes  = 50
	SupportEmailMaxRunes = emailaddr.MaxLen
)

func normalizeContact(l uitext.Locale, p *Profile) error {
	if p.ContactName != nil {
		name := trimtext.Trim(*p.ContactName)
		if n := utf8.RuneCountInString(name); n == 0 || n > ContactNameMaxRunes {
			return apperr.ForUser(apperr.KindInvalidInput, text.ProfileContactNameLength(l, text.ProfileContactNameLengthArgs{Max: ContactNameMaxRunes})).On("ContactName")
		}
		p.ContactName = &name
	}
	if p.ContactMobile != nil {
		mobile, ok := NormalizeMobile(*p.ContactMobile)
		if !ok {
			return apperr.ForUser(apperr.KindInvalidInput, text.ProfileContactMobileInvalid(l)).On("ContactMobile")
		}
		p.ContactMobile = &mobile
	}
	if p.SupportEmail != nil {
		email, ok := emailaddr.Normalize(*p.SupportEmail)
		if !ok {
			return apperr.ForUser(apperr.KindInvalidInput, text.ProfileSupportEmailInvalid(l, text.ProfileSupportEmailInvalidArgs{Max: SupportEmailMaxRunes})).On("SupportEmail")
		}
		p.SupportEmail = &email
	}
	return nil
}

func AddressOrNil(a *postaladdr.Address) *postaladdr.Address {
	if a == nil {
		return nil
	}
	if a.AdministrativeArea != "" || a.Locality != "" {
		return a
	}
	for _, line := range a.Lines {
		if strings.TrimSpace(line) != "" {
			return a
		}
	}
	return nil
}

func NormalizeAddress(a *postaladdr.Address, field string) (*postaladdr.Address, error) {
	a = AddressOrNil(a)
	if a == nil {
		return nil, nil
	}
	normalized, err := postaladdr.Normalize(*a, postaladdr.ForSeller(), field)
	if err != nil {
		return nil, err
	}
	return &normalized, nil
}

func normalizeAddress(p *Profile) error {
	address, err := NormalizeAddress(p.Address, "address")
	if err != nil {
		return err
	}
	p.Address = address
	return nil
}

func websiteURL(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	u.Scheme, u.Host = strings.ToLower(u.Scheme), strings.ToLower(u.Host)
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return "", false
	}
	normalized := u.String()
	return normalized, len(normalized) <= 500
}

func maxRunes(value *string, limit int, field string, message uitext.Message) error {
	if value != nil && utf8.RuneCountInString(*value) > limit {
		return apperr.ForUser(apperr.KindInvalidInput, message).On(field)
	}
	return nil
}

func LikePattern(keyword string) *string {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil
	}
	pattern := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(keyword) + "%"
	return &pattern
}
