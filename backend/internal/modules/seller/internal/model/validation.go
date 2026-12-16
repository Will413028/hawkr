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
)

func Text(value string) *string {
	value = trimtext.Trim(value)
	if value == "" {
		return nil
	}
	return &value
}

func Required(value string, limit int, field, name string) (string, error) {
	value = trimtext.Trim(value)
	if n := utf8.RuneCountInString(value); n == 0 || n > limit {
		return "", apperr.InvalidInputOn([]string{field}, "%s必須是 1 到 %d 字", name, limit)
	}
	return value, nil
}

func Optional(value string, limit int, field, name string) (*string, error) {
	text := Text(value)
	if text != nil && utf8.RuneCountInString(*text) > limit {
		return nil, apperr.InvalidInputOn([]string{field}, "%s不可超過 %d 字", name, limit)
	}
	return text, nil
}

func OneOf[T ~string](value T, values []T, field, message string) error {
	if !slices.Contains(values, value) {
		return apperr.InvalidInputOn([]string{field}, "%s", message)
	}
	return nil
}

const NoteBodyMaxRunes = 2000

func NoteBody(body, field string) (string, error) {
	trimmed := trimtext.Trim(body)
	if n := utf8.RuneCountInString(trimmed); n == 0 || n > NoteBodyMaxRunes {
		return "", apperr.InvalidInputOn([]string{field}, "%s", text.NoteBodyLength().Text)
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

func Normalize(p *Profile) error {
	p.StoreName = trimtext.Trim(p.StoreName)
	if n := utf8.RuneCountInString(p.StoreName); n == 0 || n > 100 {
		return apperr.InvalidInputOn([]string{"StoreName"}, "店名必須是 1 到 100 字")
	}
	if err := maxRunes(p.Description, 2000, "Description", "店家介紹不可超過 2000 字"); err != nil {
		return err
	}
	if p.ContactPhone != nil {
		normalized := phone.NormalizeToLocal(*p.ContactPhone)
		if !phone.Valid(normalized) {
			return apperr.InvalidInputOn([]string{"ContactPhone"}, "聯絡電話不合法")
		}
		p.ContactPhone = &normalized
	}
	if err := normalizeContact(p); err != nil {
		return err
	}
	if err := normalizeAddress(p); err != nil {
		return err
	}
	if err := maxRunes(p.Prize, 255, "Prize", "得獎紀錄不可超過 255 字"); err != nil {
		return err
	}
	if p.WebsiteURL != nil {
		normalized, ok := websiteURL(*p.WebsiteURL)
		if !ok {
			return apperr.InvalidInputOn([]string{"WebsiteURL"}, "網站網址格式不正確")
		}
		p.WebsiteURL = &normalized
	}
	return nil
}

const (
	ContactNameMaxRunes  = 50
	SupportEmailMaxRunes = emailaddr.MaxLen
)

func normalizeContact(p *Profile) error {
	if p.ContactName != nil {
		name := trimtext.Trim(*p.ContactName)
		if n := utf8.RuneCountInString(name); n == 0 || n > ContactNameMaxRunes {
			return apperr.InvalidInputOn([]string{"ContactName"}, "聯絡人姓名必須是 1 到 %d 字", ContactNameMaxRunes)
		}
		p.ContactName = &name
	}
	if p.ContactMobile != nil {
		mobile, ok := NormalizeMobile(*p.ContactMobile)
		if !ok {
			return apperr.InvalidInputOn([]string{"ContactMobile"}, "聯絡人手機必須是 09 開頭的 10 碼手機")
		}
		p.ContactMobile = &mobile
	}
	if p.SupportEmail != nil {
		email, ok := emailaddr.Normalize(*p.SupportEmail)
		if !ok {
			return apperr.InvalidInputOn([]string{"SupportEmail"}, "客服電子信箱格式不正確，至多 %d 字", SupportEmailMaxRunes)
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

func maxRunes(value *string, limit int, field, message string) error {
	if value != nil && utf8.RuneCountInString(*value) > limit {
		return apperr.InvalidInputOn([]string{field}, "%s", message)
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
