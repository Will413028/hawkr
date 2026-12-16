package model

import (
	"sort"
	"strings"
	"unicode"
)

type CertHolderField string

const (
	CertHolderCompanyName CertHolderField = "COMPANY_NAME"

	CertHolderNone CertHolderField = "NONE"
)

type CertHolderMatch struct {
	Matched      bool
	Field        CertHolderField
	HasReference bool
}

const holderNoise = ".,-_·、。"

var holderSuffixes = sortByLengthDesc([]string{
	"股份有限公司", "有限責任公司", "有限公司", "無限公司", "兩合公司", "股份公司", "(股)公司", "有限合夥",
	"企業社", "合作社", "產銷班", "工作室", "商行", "商號", "農場", "牧場", "農園", "果園", "公司",
	"company,ltd.", "companylimited", "incorporated", "corporation", "colimited", "co.,ltd.", "co.,ltd", "co.ltd.",
	"co.ltd", "l.l.c.", "company", "limited", "corp.", "ltd.", "llc.", "inc.", "corp", "ltd", "llc", "inc", "co.",
})

func sortByLengthDesc(in []string) []string {
	out := append([]string(nil), in...)
	sort.SliceStable(out, func(i, j int) bool { return len(out[i]) > len(out[j]) })
	return out
}

func NormalizeHolderName(name string) string {
	var b strings.Builder
	b.Grow(len(name))
	for _, r := range name {
		if unicode.IsSpace(r) {
			continue
		}
		b.WriteRune(narrowRune(r))
	}
	return stripHolderSuffixes(strings.ToLower(b.String()))
}

func narrowRune(r rune) rune {
	if r >= 0xFF01 && r <= 0xFF5E {
		return r - 0xFEE0
	}
	return r
}

func stripHolderSuffixes(s string) string {
	for {
		s = strings.TrimRight(s, holderNoise)
		matched := false
		for _, suffix := range holderSuffixes {
			if strings.HasSuffix(s, suffix) {
				s = s[:len(s)-len(suffix)]
				matched = true
				break
			}
		}
		if !matched {
			return s
		}
	}
}

func MatchCertHolder(holderName string, companyName *string) CertHolderMatch {
	holder := NormalizeHolderName(holderName)
	company := ""
	if companyName != nil {
		company = NormalizeHolderName(*companyName)
	}
	hasReference := company != ""
	switch {
	case holder == "" || !hasReference:
		return CertHolderMatch{Field: CertHolderNone, HasReference: hasReference}
	case company == holder:
		return CertHolderMatch{Matched: true, Field: CertHolderCompanyName, HasReference: true}
	}
	return CertHolderMatch{Field: CertHolderNone, HasReference: true}
}
