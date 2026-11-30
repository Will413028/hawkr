package retention

import (
	"fmt"
	"time"
)

type Reason string

const (
	Appeal               Reason = "APPEAL"
	ChildSafetyReport    Reason = "CHILD_SAFETY_REPORT"
	TerrorContentRemoval Reason = "TERROR_CONTENT_REMOVAL"
	AuthorityOrder       Reason = "AUTHORITY_ORDER"
	StoreClosure         Reason = "STORE_CLOSURE"
	IdentityHash         Reason = "IDENTITY_HASH"
)

type StartPoint string

const (
	StartDecision StartPoint = "DECISION"
	StartReport   StartPoint = "REPORT"
	StartRemoval  StartPoint = "REMOVAL"
	StartReceipt  StartPoint = "RECEIPT"
	StartClosure  StartPoint = "CLOSURE"
)

const (
	AppealPeriod = 4416 * time.Hour
	yearPeriod   = 8784 * time.Hour
	sixMonths    = 4416 * time.Hour
	fiveYears    = 43824 * time.Hour
)

type Row struct {
	Reason Reason
	Period time.Duration
	Start  StartPoint
}

var table = []Row{
	{Reason: Appeal, Period: AppealPeriod, Start: StartDecision},
	{Reason: ChildSafetyReport, Period: yearPeriod, Start: StartReport},
	{Reason: TerrorContentRemoval, Period: sixMonths, Start: StartRemoval},
	{Reason: AuthorityOrder, Period: sixMonths, Start: StartReceipt},
	{Reason: StoreClosure, Period: sixMonths, Start: StartClosure},
	{Reason: IdentityHash, Period: fiveYears, Start: StartClosure},
}

func Rows() []Row {
	out := make([]Row, len(table))
	copy(out, table)
	return out
}

func Of(reason Reason) (Row, bool) {
	for _, r := range table {
		if r.Reason == reason {
			return r, true
		}
	}
	return Row{}, false
}

func Period(reason Reason) time.Duration {
	r, ok := Of(reason)
	if !ok {
		panic(fmt.Sprintf("retention: unknown reason %q", reason))
	}
	return r.Period
}

func Hours(reason Reason) int32 {
	return int32(Period(reason) / time.Hour) //nolint:gosec // a retention period is a few years of hours at most
}

type Applicable struct {
	Reason Reason
	From   time.Time
}

func Until(applicable ...Applicable) (time.Time, bool) {
	var latest time.Time
	found := false
	for _, a := range applicable {
		if a.From.IsZero() {
			continue
		}
		end := a.From.UTC().Add(Period(a.Reason))
		if !found || end.After(latest) {
			latest, found = end, true
		}
	}
	return latest, found
}

func Later(a, b *time.Time) *time.Time {
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	case b.After(*a):
		return b
	default:
		return a
	}
}
