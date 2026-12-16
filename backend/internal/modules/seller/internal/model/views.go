package model

import (
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
)

const ViewEventRetention = 7 * 24 * time.Hour

const (
	ViewCounted = "COUNTED"

	ViewUnresolved = "UNRESOLVED"
)

func ViewRebuildRange(now, from, to time.Time) (time.Time, time.Time, error) {
	from, to = dateOnly(from), dateOnly(to)
	if from.After(to) {
		return time.Time{}, time.Time{}, apperr.InvalidInput("重算的起日不可晚於迄日")
	}
	if to.After(ViewDay(now)) {
		return time.Time{}, time.Time{}, apperr.InvalidInput("重算的迄日不可晚於今天")
	}
	earliest := now.Add(-ViewEventRetention)
	if time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, twtime.Taipei).Before(earliest) {
		return time.Time{}, time.Time{}, apperr.InvalidInput("重算的起日超出原始事件的保留期（7 天）")
	}
	return from, to, nil
}

func dateOnly(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func ViewDay(now time.Time) time.Time {
	return twtime.Day(now)
}

func ViewRange(start, end time.Time) (firstDay, endDay time.Time, err error) {
	for _, t := range []time.Time{start, end} {
		if local := t.In(twtime.Taipei); local.Hour() != 0 || local.Minute() != 0 || local.Second() != 0 || local.Nanosecond() != 0 {
			return time.Time{}, time.Time{}, apperr.InvalidInput("期間的兩端必須是台北的 00:00：%s", t.Format(time.RFC3339Nano))
		}
	}
	if !start.Before(end) {
		return time.Time{}, time.Time{}, apperr.InvalidInput("期間的起點必須早於終點")
	}
	return twtime.Day(start), twtime.Day(end), nil
}
