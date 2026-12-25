package rpc

import (
	"time"

	"google.golang.org/genproto/googleapis/type/date"
)

func ParseDate(path string, d *date.Date) (*time.Time, error) {
	if d == nil {
		return nil, nil
	}
	t := time.Date(int(d.GetYear()), time.Month(d.GetMonth()), int(d.GetDay()), 0, 0, 0, 0, time.UTC)
	if d.GetYear() < 1 || d.GetYear() > 9999 || t.Year() != int(d.GetYear()) || t.Month() != time.Month(d.GetMonth()) || t.Day() != int(d.GetDay()) {
		return nil, RequiredField(path, path+" 不是合法的日期")
	}
	return &t, nil
}
