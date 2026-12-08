package model

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
)

type ProspectStatus string

const (
	ProspectStatusActive ProspectStatus = "ACTIVE"

	ProspectStatusArchived ProspectStatus = "ARCHIVED"

	ProspectStatusConverted ProspectStatus = "CONVERTED"
)

func ProspectStatusValues() []ProspectStatus {
	return []ProspectStatus{ProspectStatusActive, ProspectStatusArchived, ProspectStatusConverted}
}

type VendorType string

const (
	VendorIndividual VendorType = "INDIVIDUAL"

	VendorBusiness VendorType = "BUSINESS"
)

func VendorTypeValues() []VendorType { return []VendorType{VendorIndividual, VendorBusiness} }

type OutreachStatus string

const (
	OutreachNotContacted OutreachStatus = "NOT_CONTACTED"

	OutreachInvited OutreachStatus = "INVITED"

	OutreachReplied OutreachStatus = "REPLIED"

	OutreachDeclined OutreachStatus = "DECLINED"

	OutreachDoNotContact OutreachStatus = "DO_NOT_CONTACT"

	OutreachConverted OutreachStatus = "CONVERTED"
)

func OutreachStatusValues() []OutreachStatus {
	return []OutreachStatus{OutreachNotContacted, OutreachInvited, OutreachReplied, OutreachDeclined, OutreachDoNotContact, OutreachConverted}
}

type ContactKind string

const (
	ContactEmail ContactKind = "EMAIL"

	ContactPhone ContactKind = "PHONE"

	ContactWebsite ContactKind = "WEBSITE"

	ContactSocial ContactKind = "SOCIAL"
)

func ContactKindValues() []ContactKind {
	return []ContactKind{ContactEmail, ContactPhone, ContactWebsite, ContactSocial}
}

type ContactPoint struct {
	Kind    ContactKind
	Value   string
	Primary bool
}

const maxContacts = 50

func contactValueMax(k ContactKind) int {
	switch k {
	case ContactEmail:
		return 255
	case ContactPhone:
		return 50
	case ContactWebsite, ContactSocial:
	}
	return 500
}

func NormalizeContacts(in []ContactPoint) ([]ContactPoint, error) {
	if len(in) > maxContacts {
		return nil, apperr.InvalidInputOn([]string{"Contacts"}, "聯絡方式最多 %d 個", maxContacts)
	}
	type key struct {
		kind  ContactKind
		value string
	}
	merged := make(map[key]int, len(in))
	out := make([]ContactPoint, 0, len(in))
	for i, c := range in {
		field := apperr.IndexedField("Contacts", i)
		if !slices.Contains(ContactKindValues(), c.Kind) {
			return nil, apperr.InvalidInputOn([]string{field + ".Kind"}, "聯絡方式的類型不合法")
		}
		c.Value = trimtext.Trim(c.Value)
		if n := utf8.RuneCountInString(c.Value); n == 0 || n > contactValueMax(c.Kind) {
			return nil, apperr.InvalidInputOn([]string{field + ".Value"}, "聯絡方式的值必須是 1 到 %d 字", contactValueMax(c.Kind))
		}
		if at, ok := merged[key{c.Kind, c.Value}]; ok {
			out[at].Primary = out[at].Primary || c.Primary
			continue
		}
		merged[key{c.Kind, c.Value}] = len(out)
		out = append(out, c)
	}
	byKind := map[ContactKind][]int{}
	for i, c := range out {
		byKind[c.Kind] = append(byKind[c.Kind], i)
	}
	for kind, at := range byKind {
		primaries := 0
		for _, i := range at {
			if out[i].Primary {
				primaries++
			}
		}
		switch {
		case len(at) == 1:
			out[at[0]].Primary = true
		case primaries != 1:
			return nil, apperr.InvalidInputOn([]string{"Contacts"}, "%s 有多個聯絡方式時必須恰好一個是主要的", kind)
		}
	}
	slices.SortFunc(out, compareContacts)
	return out, nil
}

func compareContacts(a, b ContactPoint) int {
	order := ContactKindValues()
	if c := slices.Index(order, a.Kind) - slices.Index(order, b.Kind); c != 0 {
		return c
	}
	return strings.Compare(a.Value, b.Value)
}

func SameContacts(a, b []ContactPoint) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.SortFunc(a, compareContacts)
	slices.SortFunc(b, compareContacts)
	return slices.Equal(a, b)
}

func ContactMatchKeys(contacts []ContactPoint) []string {
	var keys []string
	for _, c := range contacts {
		if k := ContactMatchKey(c.Kind, c.Value); k != "" {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	return slices.Compact(keys)
}

type Prospect struct {
	ID               int64
	Version          int64
	DisplayName      string
	VendorType       VendorType
	Status           ProspectStatus
	OutreachStatus   OutreachStatus
	TaxID            *string
	ConvertedStore   *int64
	ConvertedAt      *time.Time
	MergedInto       *int64
	Category         *string
	Region           *string
	ProductSummary   *string
	Positioning      *string
	ResearchSummary  *string
	PriorityLetter   *string
	PriorityStars    int32
	LogoKey          *string
	LogoSourceURL    *string
	CoverKey         *string
	CoverSourceURL   *string
	CreatedByAdminID *int64
	UpdatedByAdminID *int64
	CreatedAt        time.Time
	UpdatedAt        time.Time

	Contacts    []ContactPoint
	CategoryIDs []string
}

type ProspectFields struct {
	DisplayName     string
	VendorType      VendorType
	OutreachStatus  OutreachStatus
	TaxID           *string
	Category        *string
	Region          *string
	ProductSummary  *string
	Positioning     *string
	ResearchSummary *string
	PriorityLetter  *string
	PriorityStars   int32
}

type CreateProspectInput struct {
	AdminID           int64
	Fields            ProspectFields
	Contacts          []ContactPoint
	CategoryIDs       []string
	ConfirmedDistinct []int64
}

type ProspectImageUpload struct {
	StagedToken string
	SourceURL   string
}

type UpdateProspectInput struct {
	ProspectID        int64
	ExpectedVersion   int64
	AdminID           int64
	DisplayName       *string
	VendorType        *VendorType
	OutreachStatus    *OutreachStatus
	TaxID             *string
	Contacts          *[]ContactPoint
	Category          *string
	Region            *string
	ProductSummary    *string
	Positioning       *string
	ResearchSummary   *string
	PriorityLetter    *string
	PriorityStars     *int32
	CategoryIDs       *[]string
	Logo              *ProspectImageUpload
	Cover             *ProspectImageUpload
	ConfirmedDistinct []int64
}

type ProspectPreviewInput struct {
	DisplayName string
	TaxID       string
	Contacts    []ContactPoint
}

type ProspectMatchTier string

const (
	MatchTaxID ProspectMatchTier = "T1_TAX_ID"

	MatchContact ProspectMatchTier = "T2_CONTACT"

	MatchName ProspectMatchTier = "T3_NAME"
)

type MatchReason string

const (
	ReasonTaxID MatchReason = "TAX_ID"

	ReasonName MatchReason = "NAME"

	ReasonEmail MatchReason = "EMAIL"

	ReasonPhone MatchReason = "PHONE"

	ReasonDomain MatchReason = "DOMAIN"

	ReasonSocial MatchReason = "SOCIAL"
)

func MatchReasonValues() []MatchReason {
	return []MatchReason{ReasonTaxID, ReasonName, ReasonEmail, ReasonPhone, ReasonDomain, ReasonSocial}
}

type ProspectMatch struct {
	Prospect  Prospect
	Tier      ProspectMatchTier
	MatchedOn []MatchReason
}

type ProspectCursor struct {
	UpdatedAt  time.Time
	ProspectID int64
}

type ProspectListInput struct {
	Status         *ProspectStatus
	OutreachStatus *OutreachStatus
	VendorType     *VendorType
	Category       string
	Region         string
	Keyword        string
	PageSize       int32
	After          *ProspectCursor
}

type ProspectPage struct {
	Items []Prospect
	Next  *ProspectCursor
}

type DuplicateCursor struct{ LeftID, RightID int64 }

type DuplicatePair struct {
	Left, Right Prospect

	MatchedOn []MatchReason
}

type DuplicatePage struct {
	Items []DuplicatePair
	Next  *DuplicateCursor
}

type TaxIDMatchCursor struct{ ProspectID, StoreID int64 }

type TaxIDMatch struct {
	Prospect    Prospect
	StoreID     int64
	StoreName   *string
	CompanyName *string
	KYCStatus   KYCStatus
}

type TaxIDMatchPage struct {
	Items []TaxIDMatch
	Next  *TaxIDMatchCursor
}

type ProspectSearchInput struct {
	Category    string
	Region      string
	Keywords    string
	CategoryIDs []string
	Limit       int32
}

type ProspectSearchHit struct {
	Prospect       Prospect
	Website        *string
	HitCategory    bool
	HitRegion      bool
	HitKeywords    bool
	HitCategoryIDs bool
}

type ProspectContact struct {
	ProspectID  int64
	DisplayName string
	Email       *string
	Status      ProspectStatus
}

type ArchiveProspectInput struct{ ProspectID, AdminID, ExpectedVersion int64 }

type RestoreProspectInput struct {
	ProspectID, AdminID int64
	ConfirmedDistinct   []int64
}

type MarkProspectsDistinctInput struct{ FirstID, SecondID, AdminID int64 }

type MergeProspectsInput struct{ WinnerID, LoserID, AdminID, WinnerVersion, LoserVersion int64 }

type ConvertProspectInput struct{ ProspectID, StoreID, AdminID, ExpectedVersion int64 }

const ProspectIDsMetadataKey = "prospectIds"

func NewProspectMatchFound(ids []int64) *apperr.Error {
	sorted := slices.Clone(ids)
	slices.Sort(sorted)
	labels := make([]string, len(sorted))
	for i, id := range sorted {
		labels[i] = strconv.FormatInt(id, 10)
	}
	joined := strings.Join(labels, ",")
	return apperr.FailedPrecondition("聯絡方式與業者 %s 相同，請確認是否為同一家", strings.Join(labels, "、")).
		WithReason(apperr.ReasonProspectMatchFound).WithMetadata(ProspectIDsMetadataKey, joined)
}

var taxIDPattern = regexp.MustCompile(`^[0-9]{8}$`)

const (
	prospectTextMax     = 10000
	prospectCategoryMax = 64
	prospectCategories  = 100
)

func ProspectFieldsFor(p Prospect) ProspectFields {
	return ProspectFields{
		DisplayName: p.DisplayName, VendorType: p.VendorType, OutreachStatus: p.OutreachStatus, TaxID: p.TaxID,
		Category: p.Category, Region: p.Region, ProductSummary: p.ProductSummary, Positioning: p.Positioning,
		ResearchSummary: p.ResearchSummary, PriorityLetter: p.PriorityLetter, PriorityStars: p.PriorityStars,
	}
}

func MergeProspect(f ProspectFields, in UpdateProspectInput) ProspectFields {
	if in.DisplayName != nil {
		f.DisplayName = *in.DisplayName
	}
	if in.VendorType != nil {
		f.VendorType = *in.VendorType
	}
	if in.OutreachStatus != nil {
		f.OutreachStatus = *in.OutreachStatus
	}
	for _, t := range []struct{ from, to **string }{
		{&in.TaxID, &f.TaxID}, {&in.Category, &f.Category}, {&in.Region, &f.Region}, {&in.ProductSummary, &f.ProductSummary}, {&in.Positioning, &f.Positioning},
		{&in.ResearchSummary, &f.ResearchSummary}, {&in.PriorityLetter, &f.PriorityLetter},
	} {
		if *t.from != nil {
			*t.to = Text(**t.from)
		}
	}
	if in.PriorityStars != nil {
		f.PriorityStars = *in.PriorityStars
	}
	return f
}

func NormalizeProspect(f *ProspectFields, manual bool) error {
	f.DisplayName = trimtext.Trim(f.DisplayName)
	if n := utf8.RuneCountInString(f.DisplayName); n == 0 || n > 255 {
		return apperr.InvalidInputOn([]string{"DisplayName"}, "業者名稱必須是 1 到 255 字")
	}
	if !slices.Contains(VendorTypeValues(), f.VendorType) {
		return apperr.InvalidInputOn([]string{"VendorType"}, "業者類型不合法")
	}
	if f.OutreachStatus == "" {
		f.OutreachStatus = OutreachNotContacted
	}
	if !slices.Contains(OutreachStatusValues(), f.OutreachStatus) {
		return apperr.InvalidInputOn([]string{"OutreachStatus"}, "招商狀態不合法")
	}
	if manual && f.OutreachStatus == OutreachConverted {
		return apperr.InvalidInputOn([]string{"OutreachStatus"}, "招商狀態不可手動設為已入駐，只能由轉成店家寫入")
	}
	for _, t := range []struct {
		value *(*string)
		limit int
		field string
	}{
		{&f.Category, 100, "Category"}, {&f.Region, 100, "Region"},
		{&f.PriorityLetter, 4, "PriorityLetter"}, {&f.ProductSummary, prospectTextMax, "ProductSummary"},
		{&f.Positioning, prospectTextMax, "Positioning"}, {&f.ResearchSummary, prospectTextMax, "ResearchSummary"},
	} {
		if *t.value = textOrNil(*t.value); *t.value != nil && utf8.RuneCountInString(**t.value) > t.limit {
			return apperr.InvalidInputOn([]string{t.field}, "%s 不可超過 %d 字", t.field, t.limit)
		}
	}
	if f.TaxID = textOrNil(f.TaxID); f.TaxID != nil && !taxIDPattern.MatchString(*f.TaxID) {
		return apperr.InvalidInputOn([]string{"TaxID"}, "統一編號必須是 8 位數字")
	}
	if f.PriorityStars < 0 {
		return apperr.InvalidInputOn([]string{"PriorityStars"}, "星等不可為負數")
	}
	return nil
}

func textOrNil(s *string) *string {
	if s == nil {
		return nil
	}
	return Text(*s)
}

func NormalizeCategoryIDs(ids []string) ([]string, error) {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if n := utf8.RuneCountInString(id); n == 0 || n > prospectCategoryMax {
			return nil, apperr.InvalidInputOn([]string{"CategoryIDs"}, "分類 ID 必須是 1 到 %d 字", prospectCategoryMax)
		}
		out = append(out, id)
	}
	slices.Sort(out)
	out = slices.Compact(out)
	if len(out) > prospectCategories {
		return nil, apperr.InvalidInputOn([]string{"CategoryIDs"}, "分類最多 %d 個", prospectCategories)
	}
	return out, nil
}

type ProspectArchived struct {
	OccurredAt time.Time
	EventID    uuid.UUID
	ProspectID int64
}

type ProspectMerged struct {
	OccurredAt                         time.Time
	EventID                            uuid.UUID
	SourceProspectID, TargetProspectID int64
}
