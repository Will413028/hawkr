package domain

import (
	"time"

	"github.com/Will413028/hawkr/go-pkg/timeutil"
)

const (
	ComplaintSlaBusinessDays = 3

	ComplaintSlaHardCapDays = 14
)

type BusinessCalendar struct {
	holidays    map[string]struct{}
	coveredFrom time.Time
	coveredTo   time.Time
	covered     bool
}

type BusinessDayCoverage struct {
	From     time.Time
	To       time.Time
	SyncedAt time.Time
}

func NewBusinessCalendar(holidays []time.Time, coverage *BusinessDayCoverage) BusinessCalendar {
	c := BusinessCalendar{holidays: make(map[string]struct{}, len(holidays))}
	for _, h := range holidays {
		c.holidays[taipeiDayKey(h)] = struct{}{}
	}
	if coverage == nil {
		return c
	}
	c.coveredFrom = taipeiMidnight(coverage.From)
	c.coveredTo = taipeiMidnight(coverage.To)
	c.covered = true
	return c
}

func (c BusinessCalendar) Covers(from, to time.Time) bool {
	if !c.covered {
		return false
	}
	f := taipeiMidnight(from)
	t := taipeiMidnight(to)
	return !f.Before(c.coveredFrom) && !t.After(c.coveredTo)
}

func (c BusinessCalendar) IsBusinessDay(day time.Time) bool {
	d := taipeiMidnight(day)
	if !c.covered || d.Before(c.coveredFrom) || d.After(c.coveredTo) {
		return false
	}
	switch d.Weekday() {
	case time.Saturday, time.Sunday:
		return false
	}
	_, isHoliday := c.holidays[taipeiDayKey(d)]
	return !isHoliday
}

func (c BusinessCalendar) ComplaintSlaDueAt(createdAt time.Time) time.Time {
	base := taipeiMidnight(createdAt)
	capAt := base.AddDate(0, 0, ComplaintSlaHardCapDays)

	cursor := base
	started := false
	counted := 0
	for {
		cursor = cursor.AddDate(0, 0, 1)
		if cursor.After(capAt) {
			return capAt.UTC()
		}
		if !c.IsBusinessDay(cursor) {
			continue
		}
		if !started {
			started = true
			continue
		}
		counted++
		if counted == ComplaintSlaBusinessDays {
			return cursor.UTC()
		}
	}
}

func (c BusinessCalendar) RemainingBusinessDays(now, dueAt time.Time) (int32, bool) {
	today := taipeiMidnight(now)
	due := taipeiMidnight(dueAt)
	from, to := today, due
	if due.Before(today) {
		from, to = due, today
	}
	if !c.Covers(from, to) {
		return 0, false
	}
	n := int32(0)
	for cursor := from.AddDate(0, 0, 1); !cursor.After(to); cursor = cursor.AddDate(0, 0, 1) {
		if c.IsBusinessDay(cursor) {
			n++
		}
	}
	if due.Before(today) {
		return -n, true
	}
	return n, true
}

func taipeiMidnight(t time.Time) time.Time {
	d := t.In(timeutil.LocationTaipei)
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, timeutil.LocationTaipei)
}

func taipeiDayKey(t time.Time) string {
	return t.In(timeutil.LocationTaipei).Format("2006-01-02")
}
