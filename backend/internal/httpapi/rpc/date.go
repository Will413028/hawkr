package rpc

import (
	"context"
	"time"

	"google.golang.org/genproto/googleapis/type/date"

	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func ParseDate(ctx context.Context, path string, d *date.Date) (*time.Time, error) {
	if d == nil {
		return nil, nil
	}
	t := time.Date(int(d.GetYear()), time.Month(d.GetMonth()), int(d.GetDay()), 0, 0, 0, 0, time.UTC)
	if d.GetYear() < 1 || d.GetYear() > 9999 || t.Year() != int(d.GetYear()) || t.Month() != time.Month(d.GetMonth()) || t.Day() != int(d.GetDay()) {
		return nil, parseError(path, path+" is not a valid date", text.CommonDateInvalid(uitext.LocaleFrom(ctx)))
	}
	return &t, nil
}
