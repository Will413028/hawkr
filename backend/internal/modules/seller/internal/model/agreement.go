package model

import (
	"net/netip"
	"strings"
	"unicode/utf8"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

type AgreementKind string

const (
	AgreementSellerTerms AgreementKind = "SELLER_TERMS"

	AgreementKYCPrivacyNotice AgreementKind = "KYC_PRIVACY_NOTICE"
)

func AgreementKinds() []AgreementKind {
	return []AgreementKind{AgreementSellerTerms, AgreementKYCPrivacyNotice}
}

type Agreement struct {
	Version string
	URL     string
}

var (
	ApplyAgreements = []AgreementKind{AgreementSellerTerms}

	SubmitKYCAgreements = []AgreementKind{AgreementKYCPrivacyNotice}
)

type AgreementAcceptance struct {
	Kind    AgreementKind
	Version string
}

const agreementsField = "AcceptedAgreements"

func CheckAgreements(required []AgreementKind, accepted []AgreementAcceptance) error {
	seen := make(map[AgreementKind]string, len(accepted))
	for _, a := range accepted {
		if !containsKind(required, a.Kind) {
			return apperr.InvalidInputOn([]string{agreementsField}, "同意的文件種類不屬於這個操作")
		}
		if _, dup := seen[a.Kind]; dup {
			return apperr.InvalidInputOn([]string{agreementsField}, "同一種文件只能同意一次")
		}
		if a.Version == "" {
			return apperr.InvalidInputOn([]string{agreementsField}, "版本必填")
		}
		seen[a.Kind] = a.Version
	}
	for _, k := range required {
		if _, ok := seen[k]; !ok {
			return apperr.InvalidInputOn([]string{agreementsField}, "缺少必須同意的文件")
		}
	}
	for _, k := range required {
		if seen[k] != CurrentAgreements[k].Version {
			return apperr.FailedPrecondition("agreement documents have been updated").WithReason(apperr.ReasonAgreementOutdated)
		}
	}
	return nil
}

func containsKind(kinds []AgreementKind, k AgreementKind) bool {
	for _, v := range kinds {
		if v == k {
			return true
		}
	}
	return false
}

const maxUserAgentRunes = 512

func ClientIPAddr(ip string) *netip.Addr {
	addr, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil {
		return nil
	}
	addr = addr.WithZone("").Unmap()
	return &addr
}

func UserAgentText(ua string) *string {
	ua = strings.TrimSpace(strings.ToValidUTF8(ua, ""))
	if ua == "" {
		return nil
	}
	if utf8.RuneCountInString(ua) > maxUserAgentRunes {
		ua = string([]rune(ua)[:maxUserAgentRunes])
	}
	return &ua
}
