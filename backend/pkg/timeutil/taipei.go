package timeutil

import "time"

var LocationTaipei = mustLoadLocation("Asia/Taipei")

func mustLoadLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic("timeutil: load location " + name + ": " + err.Error())
	}
	return loc
}

func Date(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func EqualDate(t1, t2 time.Time) bool {
	return Date(t1).Equal(Date(t2))
}

func DefaultRangeDate(daysAgo int, loc *time.Location) (from, to time.Time) {
	if daysAgo < 1 {
		daysAgo = 1
	}
	to = Date(time.Now().In(loc))
	from = to.AddDate(0, 0, -daysAgo+1)
	return from, to
}
