package model

import (
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type AppealUnavailability struct {
	Reason  AppealUnavailableReason
	Message uitext.Message
}

type RemediationUnavailability struct {
	Reason  RemediationUnavailableReason
	Message uitext.Message
}

func (m Measure) AppealUnavailabilities(l uitext.Locale) []AppealUnavailability {
	var out []AppealUnavailability
	for _, r := range m.AppealUnavailableReasons() {
		out = append(out, AppealUnavailability{Reason: r, Message: appealUnavailableText(l, r)})
	}
	return out
}

func appealUnavailableText(l uitext.Locale, r AppealUnavailableReason) uitext.Message {
	switch r {
	case AppealReasonRevoked:
		return text.AppealUnavailableRevoked(l)
	case AppealReasonAlreadyAppealed:
		return text.AppealUnavailableAlreadyAppealed(l)
	case AppealReasonWindowEnded:
		return text.AppealUnavailableWindowEnded(l)
	case AppealReasonRequestPending:
		return text.AppealUnavailableRequestPending(l)
	}
	return uitext.Message{}
}

func (m Measure) RemediationUnavailabilities(l uitext.Locale) []RemediationUnavailability {
	var out []RemediationUnavailability
	for _, r := range m.RemediationUnavailableReasons() {
		out = append(out, RemediationUnavailability{Reason: r, Message: m.remediationUnavailableText(l, r)})
	}
	return out
}

func (m Measure) remediationUnavailableText(l uitext.Locale, r RemediationUnavailableReason) uitext.Message {
	switch r {
	case ReasonRemediationPending:
		return text.RemediationUnavailableRemediationPending(l)
	case ReasonAppealPending:
		return text.RemediationUnavailableAppealPending(l)
	case ReasonCooldown:
		next := m.NextRemediationTime()
		if next == nil {
			return uitext.Message{}
		}
		return text.RemediationUnavailableCooldown(l, text.RemediationUnavailableCooldownArgs{Time: cooldownTime(l, *next)})
	case ReasonNotRisk:
		return text.RemediationUnavailableNotRisk(l)
	case ReasonNotActive:
		if m.Status != MeasureStatusEnforced {
			return text.RemediationUnavailableNotActiveRevoked(l)
		}
		return text.RemediationUnavailableNotActive(l)
	}
	return uitext.Message{}
}

func cooldownTime(l uitext.Locale, t time.Time) string {
	return uitext.FormatDateTime(l, twtime.MinuteCeil(t))
}

type OpeningUnavailability struct {
	Blocker OpeningBlocker
	Message uitext.Message
}
