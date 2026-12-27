package policy

import (
	"slices"
	"time"
)

type Severity string

const (
	SeverityLow Severity = "LOW"

	SeverityMedium Severity = "MEDIUM"

	SeverityHigh Severity = "HIGH"

	SeverityCritical Severity = "CRITICAL"
)

const foodSafetyResponseLimit = 4 * time.Hour

func SeverityValues() []Severity {
	return []Severity{SeverityLow, SeverityMedium, SeverityHigh, SeverityCritical}
}

func (s Severity) Rank() int { return slices.Index(SeverityValues(), s) }

func (s Severity) ResponseLimit() (time.Duration, bool) {
	switch s {
	case SeverityCritical:
		return 24 * time.Hour, true
	case SeverityHigh:
		return 72 * time.Hour, true
	case SeverityMedium:
		return 168 * time.Hour, true
	case SeverityLow:
		return 336 * time.Hour, true
	}
	return 0, false
}

func (c Category) DefaultSeverity() (Severity, bool) {
	switch c {
	case FoodSafety:
		return SeverityCritical, true
	case ProhibitedGoods, UnlicensedSale, FakeCertification, Fraud, Privacy, SexualContent, Harassment, Hate:
		return SeverityHigh, true
	case IPInfringement, Counterfeit, Impersonation, MisleadingInfo:
		return SeverityMedium, true
	case OffPlatformTrade, Spam, Other:
		return SeverityLow, true
	case PlatformAbuse:
		return "", false
	}
	return "", false
}

func (c Category) ResponseLimit() (time.Duration, bool) {
	if c == FoodSafety {
		return foodSafetyResponseLimit, true
	}
	severity, ok := c.DefaultSeverity()
	if !ok {
		return 0, false
	}
	return severity.ResponseLimit()
}
