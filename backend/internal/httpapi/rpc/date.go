package rpc

import (
	"time"

	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"google.golang.org/genproto/googleapis/type/date"
)

func ParseDate(path string, d *date.Date) (*time.Time, error) {
	if d == nil {
		return nil, nil
	}
	t := time.Date(int(d.GetYear()), time.Month(d.GetMonth()), int(d.GetDay()), 0, 0, 0, 0, time.UTC)
	if d.GetYear() < 1 || d.GetYear() > 9999 || t.Year() != int(d.GetYear()) || t.Month() != time.Month(d.GetMonth()) || t.Day() != int(d.GetDay()) {
		return nil, deferredFieldError(path, path+" is not a valid date", text.CommonDateInvalid)
	}
	return &t, nil
}
