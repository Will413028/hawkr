package model

import (
	"fmt"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

type Clock struct {
	Severity      policy.Severity
	SeveritySetAt *time.Time
	DueAt         time.Time
	PausedAt      *time.Time
}

func OpenClock(c policy.Category, at time.Time) (Clock, error) {
	severity, limit, err := categoryTerms(c)
	if err != nil {
		return Clock{}, err
	}
	return Clock{Severity: severity, DueAt: at.Add(limit)}, nil
}

func (k Clock) Submitted(c policy.Category, at time.Time) (Clock, error) {
	severity, limit, err := categoryTerms(c)
	if err != nil {
		return Clock{}, err
	}
	k = k.Resumed(at)
	if due := at.Add(limit); due.Before(k.DueAt) {
		k.DueAt = due
	}
	if k.SeveritySetAt == nil && severity.Rank() > k.Severity.Rank() {
		k.Severity = severity
	}
	return k, nil
}

func (k Clock) SeverityChanged(s policy.Severity, at time.Time) (Clock, error) {
	limit, ok := s.ResponseLimit()
	if !ok {
		return Clock{}, fmt.Errorf("moderation：嚴重度 %q 沒有處理時限", s)
	}
	k.Severity, k.SeveritySetAt, k.DueAt = s, &at, at.Add(limit)
	if k.PausedAt != nil {
		k.PausedAt = &at
	}
	return k, nil
}

func (k Clock) Inquired(at time.Time, hasFoodSafety bool) Clock {
	if hasFoodSafety || k.PausedAt != nil {
		return k
	}
	k.PausedAt = &at
	return k
}

func (k Clock) Resumed(at time.Time) Clock {
	if k.PausedAt == nil {
		return k
	}
	k.DueAt = k.DueAt.Add(at.Sub(*k.PausedAt))
	k.PausedAt = nil
	return k
}

func categoryTerms(c policy.Category) (policy.Severity, time.Duration, error) {
	severity, ok := c.DefaultSeverity()
	limit, limited := c.ResponseLimit()
	if !ok || !limited {
		return "", 0, fmt.Errorf("moderation：類別 %q 沒有預設嚴重度與處理時限", c)
	}
	return severity, limit, nil
}
