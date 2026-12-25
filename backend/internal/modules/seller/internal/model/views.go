package model

import (
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const ViewEventRetention = 7 * 24 * time.Hour

const (
	ViewCounted = "COUNTED"

	ViewUnresolved = "UNRESOLVED"
)

func ViewRebuildRange(now, from, to time.Time) (time.Time, time.Time, error) {
	from, to = dateOnly(from), dateOnly(to)
	if from.After(to) {
		return time.Time{}, time.Time{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "rebuild start date must not be after the end date")
	}
	if to.After(ViewDay(now)) {
		return time.Time{}, time.Time{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "rebuild end date must not be after today")
	}
	earliest := now.Add(-ViewEventRetention)
	if time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, twtime.Taipei).Before(earliest) {
		return time.Time{}, time.Time{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "rebuild start date is beyond the 7-day raw event retention")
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

func ViewRange(l uitext.Locale, start, end time.Time) (firstDay, endDay time.Time, err error) {
	for _, t := range []time.Time{start, end} {
		if local := t.In(twtime.Taipei); local.Hour() != 0 || local.Minute() != 0 || local.Second() != 0 || local.Nanosecond() != 0 {
			return time.Time{}, time.Time{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "period bounds must be 00:00 Asia/Taipei: "+t.Format(time.RFC3339Nano))
		}
	}
	if !start.Before(end) {
		return time.Time{}, time.Time{}, apperr.ForUser(apperr.KindInvalidInput, text.ViewsPeriodStartNotBeforeEnd(l))
	}
	return twtime.Day(start), twtime.Day(end), nil
}
