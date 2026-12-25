package bizcalendar

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
)

const (
	OfficeCalendarHeader = "西元日期,星期,是否放假,備註"
	fieldsPerRecord      = 4
	FlagWorking          = "0"
	FlagHoliday          = "2"

	MinYear = 1
	MaxYear = 9999
)

type ParseProblem int

const (
	YearOutOfRange ParseProblem = iota + 1
	ContentEmpty
	ContentUnreadable
	HeaderMismatch
	NULCharacter
	DateInvalid
	DateOutsideYear
	DateDuplicate
	HolidayFlag
	DaysMissing
	ColumnCount
	QuoteFormat
)

type ParseError struct {
	Problem   ParseProblem
	Line      int
	FirstLine int
	Year      int
	Expected  int
	Actual    int
	Input     string
	Date      string
	err       *apperr.Error
}

func (e *ParseError) Error() string { return e.err.Error() }
func (e *ParseError) Unwrap() error { return e.err }

func rejected(e ParseError, field, developer string) error {
	if e.Line > 0 {
		developer = fmt.Sprintf("line %d: %s", e.Line, developer)
	}
	e.err = apperr.DeveloperOnly(apperr.KindInvalidInput, developer).On(field)
	return &e
}

func ParseOfficeCalendar(year int, content string) ([]Day, error) {
	if year < MinYear || year > MaxYear {
		return nil, rejected(ParseError{Problem: YearOutOfRange}, "Year", fmt.Sprintf("year must be between %d and %d", MinYear, MaxYear))
	}
	r := csv.NewReader(strings.NewReader(strings.TrimPrefix(content, "\uFEFF")))
	r.FieldsPerRecord = fieldsPerRecord
	header, err := r.Read()
	if errors.Is(err, io.EOF) {
		return nil, rejected(ParseError{Problem: ContentEmpty}, "CSVContent", "CSV content is empty")
	}
	if err != nil {
		return nil, readError(err, header, true)
	}
	if strings.Join(header, ",") != OfficeCalendarHeader {
		line, _ := r.FieldPos(0)
		return nil, rejected(ParseError{Problem: HeaderMismatch, Line: line}, "CSVContent", "header does not match the office calendar header")
	}
	out := make([]Day, 0, daysInYear(year))
	seen := make(map[int64]int, daysInYear(year))
	for {
		cols, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, readError(err, cols, false)
		}
		n, _ := r.FieldPos(0)
		if slices.ContainsFunc(cols, func(f string) bool { return strings.ContainsRune(f, 0) }) {
			return nil, rejected(ParseError{Problem: NULCharacter, Line: n}, "CSVContent", "a field contains a NUL character")
		}
		date, err := parseCompactDate(cols[0])
		if err != nil {
			return nil, rejected(ParseError{Problem: DateInvalid, Line: n, Input: cols[0]}, "CSVContent", "the date is not a valid YYYYMMDD date")
		}
		if date.Year() != year {
			on := date.Format(time.DateOnly)
			return nil, rejected(ParseError{Problem: DateOutsideYear, Line: n, Date: on, Year: year}, "CSVContent", fmt.Sprintf("date %s is not in year %d", on, year))
		}
		if first, dup := seen[dayNumber(date)]; dup {
			on := date.Format(time.DateOnly)
			return nil, rejected(ParseError{Problem: DateDuplicate, Line: n, Date: on, FirstLine: first}, "CSVContent", fmt.Sprintf("date %s repeats line %d", on, first))
		}
		seen[dayNumber(date)] = n
		var holiday bool
		switch cols[2] {
		case FlagHoliday:
			holiday = true
		case FlagWorking:
		default:
			return nil, rejected(ParseError{Problem: HolidayFlag, Line: n, Input: cols[2]}, "CSVContent", fmt.Sprintf("holiday flag must be %s or %s", FlagWorking, FlagHoliday))
		}
		out = append(out, Day{Date: date, Holiday: holiday, Note: trimtext.Trim(cols[3])})
	}
	for d := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC); d.Year() == year; d = d.AddDate(0, 0, 1) {
		if _, ok := seen[dayNumber(d)]; !ok {
			on := d.Format(time.DateOnly)
			return nil, rejected(ParseError{Problem: DaysMissing, Year: year, Expected: daysInYear(year), Actual: len(out), Date: on}, "CSVContent", fmt.Sprintf("year %d needs %d days, got %d, missing %s", year, daysInYear(year), len(out), on))
		}
	}
	return out, nil
}

func readError(err error, record []string, isHeader bool) error {
	var pe *csv.ParseError
	if !errors.As(err, &pe) {
		return rejected(ParseError{Problem: ContentUnreadable}, "CSVContent", "CSV content cannot be read")
	}
	line := pe.StartLine
	switch {
	case errors.Is(err, csv.ErrFieldCount) && isHeader:
		return rejected(ParseError{Problem: HeaderMismatch, Line: line}, "CSVContent", "header does not match the office calendar header")
	case errors.Is(err, csv.ErrFieldCount):
		return rejected(ParseError{Problem: ColumnCount, Line: line, Expected: fieldsPerRecord, Actual: len(record)}, "CSVContent", fmt.Sprintf("expected %d columns, got %d", fieldsPerRecord, len(record)))
	default:
		return rejected(ParseError{Problem: QuoteFormat, Line: line}, "CSVContent", "quotes are malformed")
	}
}

func parseCompactDate(s string) (time.Time, error) {
	if len(s) != 8 {
		return time.Time{}, fmt.Errorf("length")
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return time.Time{}, fmt.Errorf("digit")
		}
	}
	return time.Parse("20060102", s)
}
