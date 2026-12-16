package model

import (
	"slices"
	"strings"
	"time"
	"unicode"
	"uuid"

	"golang.org/x/text/unicode/norm"

	"github.com/Will413028/hawkr/backend/internal/platform/gcis"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/twaddr"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
)

type RegistrationOutcome string

const (
	RegistrationPending RegistrationOutcome = "PENDING"

	RegistrationFound RegistrationOutcome = "FOUND"

	RegistrationNotFound RegistrationOutcome = "NOT_FOUND"

	RegistrationUnavailable RegistrationOutcome = "UNAVAILABLE"

	RegistrationCancelled RegistrationOutcome = "CANCELLED"
)

func RegistrationOutcomeValues() []RegistrationOutcome {
	return []RegistrationOutcome{RegistrationPending, RegistrationFound, RegistrationNotFound, RegistrationUnavailable, RegistrationCancelled}
}

type RegistrationStatus string

const (
	RegistrationStatusActive RegistrationStatus = "ACTIVE"

	RegistrationStatusOrderedToDissolve RegistrationStatus = "ORDERED_TO_DISSOLVE"

	RegistrationStatusTerminated RegistrationStatus = "TERMINATED"

	RegistrationStatusUnknown RegistrationStatus = "UNKNOWN"
)

func RegistrationStatusValues() []RegistrationStatus {
	return []RegistrationStatus{RegistrationStatusActive, RegistrationStatusOrderedToDissolve, RegistrationStatusTerminated, RegistrationStatusUnknown}
}

type RegistrationRequestKind string

const (
	RegistrationRequestSubmit RegistrationRequestKind = "SUBMIT"

	RegistrationRequestAdminRequery RegistrationRequestKind = "ADMIN_REQUERY"
)

func RegistrationRequestKindValues() []RegistrationRequestKind {
	return []RegistrationRequestKind{RegistrationRequestSubmit, RegistrationRequestAdminRequery}
}

const (
	FieldCompanyName         = "business.company_name"
	FieldCompanyAddress      = "business.company_address"
	FieldCompanyRegisterDate = "business.company_register_date"
)

func RegistrationComparedFields() []string {
	return []string{FieldCompanyName, FieldCompanyRegisterDate, FieldCompanyAddress}
}

type Registration struct {
	TaxID, Name string

	Address string

	SetupDate time.Time

	OrganizationType string
	Status           RegistrationStatus

	StatusText string

	SuspendedFrom, SuspendedUntil time.Time

	Postal *postaladdr.Address
}

type RegistrationCheck struct {
	ID  uuid.UUID
	Seq int64

	RequestedAt time.Time

	Deadline *time.Time

	Outcome   RegistrationOutcome
	QueriedAt *time.Time

	Registration *Registration

	MismatchedFields, UnverifiableFields []string
}

func (r Registration) SuspendedAt(asOf time.Time) bool {
	if r.SuspendedFrom.IsZero() && r.SuspendedUntil.IsZero() {
		return false
	}
	day := twtime.Day(asOf)
	if !r.SuspendedFrom.IsZero() && day.Before(r.SuspendedFrom) {
		return false
	}
	return r.SuspendedUntil.IsZero() || !day.After(r.SuspendedUntil)
}

type RegistrationSubject struct {
	CompanyName  *string
	Address      *postaladdr.Address
	RegisterDate *time.Time
}

func NormalizeRegistrationText(s string) string {
	s = norm.NFKC.String(s)
	s = strings.NewReplacer("台", "臺").Replace(s)
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}

func CompareRegistration(subject RegistrationSubject, reg Registration) (mismatched, unverifiable []string) {
	mismatched, unverifiable = []string{}, []string{}
	record := func(field string, status int) {
		switch status {
		case cmpMismatch:
			mismatched = append(mismatched, field)
		case cmpUnverifiable:
			unverifiable = append(unverifiable, field)
		}
	}
	text := func(a *string, b string) int {
		if a == nil || NormalizeRegistrationText(*a) == "" || NormalizeRegistrationText(b) == "" {
			return cmpUnverifiable
		}
		if NormalizeRegistrationText(*a) != NormalizeRegistrationText(b) {
			return cmpMismatch
		}
		return cmpSame
	}
	record(FieldCompanyName, text(subject.CompanyName, reg.Name))
	switch {
	case subject.RegisterDate == nil || subject.RegisterDate.IsZero() || reg.SetupDate.IsZero():
		record(FieldCompanyRegisterDate, cmpUnverifiable)
	default:
		ay, am, ad := subject.RegisterDate.Date()
		by, bm, bd := reg.SetupDate.Date()
		if ay != by || am != bm || ad != bd {
			record(FieldCompanyRegisterDate, cmpMismatch)
		}
	}
	switch {
	case reg.Postal == nil || subject.Address == nil || subject.Address.Locality == "":
		record(FieldCompanyAddress, cmpUnverifiable)
	case subject.Address.RegionCode != reg.Postal.RegionCode || subject.Address.Locality != reg.Postal.Locality:
		record(FieldCompanyAddress, cmpMismatch)
	default:
		detail := strings.Join(subject.Address.Lines, "")
		record(FieldCompanyAddress, text(&detail, strings.Join(reg.Postal.Lines, "")))
	}
	return mismatched, unverifiable
}

const (
	cmpSame = iota
	cmpMismatch
	cmpUnverifiable
)

var companyStatuses = map[string]RegistrationStatus{
	"核准設立":        RegistrationStatusActive,
	"核准設立，但已命令解散": RegistrationStatusOrderedToDissolve,
	"解散":          RegistrationStatusTerminated,
	"撤銷":          RegistrationStatusTerminated,
	"破產":          RegistrationStatusTerminated,
	"合併解散":        RegistrationStatusTerminated,
	"撤回登記":        RegistrationStatusTerminated,
	"廢止":          RegistrationStatusTerminated,
	"廢止登記":        RegistrationStatusTerminated,
	"解散已清算完結":     RegistrationStatusTerminated,
	"撤銷已清算完結":     RegistrationStatusTerminated,
	"廢止已清算完結":     RegistrationStatusTerminated,
	"撤回登記已清算完結":   RegistrationStatusTerminated,
}

func classifyRegistrationStatus(src gcis.Registration) RegistrationStatus {
	if src.Source == gcis.SourceBusiness {
		if strings.TrimSpace(src.StatusCode) == "01" {
			return RegistrationStatusActive
		}
		return RegistrationStatusUnknown
	}
	if status, ok := companyStatuses[strings.TrimSpace(src.StatusText)]; ok {
		return status
	}
	return RegistrationStatusUnknown
}

func NewRegistration(src gcis.Registration) Registration {
	reg := Registration{
		TaxID: src.TaxID, Name: src.Name, Address: src.Address, SetupDate: src.SetupDate, OrganizationType: src.OrganizationType,
		Status: classifyRegistrationStatus(src), StatusText: src.StatusText,
		SuspendedFrom: src.SuspendedFrom, SuspendedUntil: src.SuspendedUntil,
	}
	if !reg.SuspendedFrom.IsZero() && !reg.SuspendedUntil.IsZero() && reg.SuspendedUntil.Before(reg.SuspendedFrom) {
		reg.SuspendedFrom, reg.SuspendedUntil = time.Time{}, time.Time{}
	}
	reg.Postal = splitRegistrationAddress(src.Address)
	return reg
}

func splitRegistrationAddress(raw string) *postaladdr.Address {
	code, detail, ok := twaddr.Split(raw)
	if !ok {
		return nil
	}
	candidate := postaladdr.Address{RegionCode: "TW", AdministrativeArea: code[:5], Locality: code}
	if detail != "" {
		candidate.Lines = []string{detail}
	}
	normalized, err := postaladdr.Normalize(candidate, postaladdr.ForSeller(), "registration")
	if err != nil {
		candidate.Lines = nil
		normalized, err = postaladdr.Normalize(candidate, postaladdr.ForSeller(), "registration")
		if err != nil {
			return nil
		}
	}
	return &normalized
}

func ValidRegistrationField(field string) bool {
	return slices.Contains(RegistrationComparedFields(), field)
}
