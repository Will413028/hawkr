package bizcalendar

import (
	"fmt"
	"slices"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
)

type Day struct {
	Date    time.Time
	Holiday bool
	Note    string
}

type YearCoverage struct {
	Year         int
	DayCount     int
	HolidayCount int
}

type Calendar struct {
	days  map[int64]Day
	years []int
}

func NewCalendar(days []Day) (*Calendar, error) {
	c := &Calendar{days: make(map[int64]Day, len(days))}
	perYear := map[int]int{}
	for _, d := range days {
		date := civil(d.Date)
		key := dayNumber(date)
		if _, dup := c.days[key]; dup {
			return nil, fmt.Errorf("bizcalendar：%s 出現兩次", date.Format(time.DateOnly))
		}
		c.days[key] = Day{Date: date, Holiday: d.Holiday, Note: d.Note}
		perYear[date.Year()]++
	}
	for y, n := range perYear {
		if want := daysInYear(y); n != want {
			return nil, fmt.Errorf("bizcalendar：%d 年有 %d 天，整年應有 %d 天", y, n, want)
		}
		c.years = append(c.years, y)
	}
	slices.Sort(c.years)
	return c, nil
}

func (c *Calendar) Years() []int { return slices.Clone(c.years) }

func (c *Calendar) Covers(year int) bool {
	_, ok := slices.BinarySearch(c.years, year)
	return ok
}

func (c *Calendar) Coverage() []YearCoverage {
	out := make([]YearCoverage, len(c.years))
	idx := make(map[int]int, len(c.years))
	for i, y := range c.years {
		out[i].Year = y
		idx[y] = i
	}
	for _, d := range c.days {
		i := idx[d.Date.Year()]
		out[i].DayCount++
		if d.Holiday {
			out[i].HolidayCount++
		}
	}
	return out
}

func (c *Calendar) CoveredThrough(from time.Time) (time.Time, bool) {
	year := twtime.Day(from).Year()
	if !c.Covers(year) {
		return time.Time{}, false
	}
	for c.Covers(year + 1) {
		year++
	}
	return time.Date(year, time.December, 31, 0, 0, 0, 0, time.UTC), true
}

func (c *Calendar) IsBusinessDay(t time.Time) (business, ok bool) {
	day, ok := c.lookup(twtime.Day(t))
	if !ok {
		return false, false
	}
	return !day.Holiday, true
}

func (c *Calendar) AddBusinessDays(from time.Time, n int) (time.Time, bool) {
	if n < 0 {
		return time.Time{}, false
	}
	cursor := twtime.Day(from)
	for counted := 0; counted < n; {
		cursor = cursor.AddDate(0, 0, 1)
		day, ok := c.lookup(cursor)
		if !ok {
			return time.Time{}, false
		}
		if !day.Holiday {
			counted++
		}
	}
	return cursor, true
}

func (c *Calendar) BusinessDaysBetween(from, to time.Time) (int, bool) {
	a, b := twtime.Day(from), twtime.Day(to)
	sign := 1
	if b.Before(a) {
		a, b = b, a
		sign = -1
	}
	n := 0
	for cursor := a.AddDate(0, 0, 1); !cursor.After(b); cursor = cursor.AddDate(0, 0, 1) {
		day, ok := c.lookup(cursor)
		if !ok {
			return 0, false
		}
		if !day.Holiday {
			n++
		}
	}
	return sign * n, true
}

func (c *Calendar) HolidaysBetween(from, to time.Time) []time.Time {
	lo, hi := dayNumber(twtime.Day(from)), dayNumber(twtime.Day(to))
	var out []time.Time
	for key, d := range c.days {
		if d.Holiday && key >= lo && key <= hi {
			out = append(out, d.Date)
		}
	}
	slices.SortFunc(out, func(a, b time.Time) int { return a.Compare(b) })
	return out
}

func (c *Calendar) lookup(day time.Time) (Day, bool) {
	if !c.Covers(day.Year()) {
		return Day{}, false
	}
	d, ok := c.days[dayNumber(day)]
	return d, ok
}

func civil(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func dayNumber(utcMidnight time.Time) int64 { return utcMidnight.Unix() / 86400 }

func daysInYear(y int) int {
	return int(time.Date(y+1, time.January, 1, 0, 0, 0, 0, time.UTC).Sub(time.Date(y, time.January, 1, 0, 0, 0, 0, time.UTC)).Hours() / 24)
}
