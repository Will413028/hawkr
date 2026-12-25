package bizcalendar

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/type/date"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/bizcalendar/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/bizcalendar/v1alpha1/bizcalendarv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Source interface {
	Import(ctx context.Context, actor adminaudit.Actor, year int, content string) (bizcalendar.ImportResult, error)
	Load(ctx context.Context) (*bizcalendar.Calendar, error)
}

type Admin struct {
	src Source
	now func() time.Time
}

var _ bizcalendarv1alpha1connect.BizCalendarAdminServiceHandler = (*Admin)(nil)

func NewAdmin(src Source, now func() time.Time) *Admin {
	return &Admin{src: src, now: now}
}

func (h *Admin) ImportHolidayCalendar(ctx context.Context, req *connect.Request[adminpb.ImportHolidayCalendarRequest]) (*connect.Response[adminpb.ImportHolidayCalendarResponse], error) {
	admin, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	res, err := h.src.Import(ctx, adminaudit.Actor{AdminID: admin, Action: req.Spec().Procedure}, int(req.Msg.GetYear()), req.Msg.GetCsvContent())
	if err != nil {
		return nil, withSentence(err)
	}
	return connect.NewResponse(&adminpb.ImportHolidayCalendarResponse{
		Year:             &adminpb.HolidayCalendarYear{Year: req.Msg.GetYear(), DayCount: int32(res.DayCount), HolidayCount: int32(res.HolidayCount)}, //nolint:gosec // 一年最多 366 天
		ReplacedDayCount: int32(res.ReplacedDayCount),                                                                                                 //nolint:gosec // 同上
	}), nil
}

func (h *Admin) PreviewHolidayCalendar(ctx context.Context, req *connect.Request[adminpb.PreviewHolidayCalendarRequest]) (*connect.Response[adminpb.PreviewHolidayCalendarResponse], error) {
	if _, err := rpc.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	days, err := bizcalendar.ParseOfficeCalendar(int(req.Msg.GetYear()), req.Msg.GetCsvContent())
	if err != nil {
		return nil, withSentence(err)
	}
	slices.SortFunc(days, func(a, b bizcalendar.Day) int { return a.Date.Compare(b.Date) })
	out := &adminpb.PreviewHolidayCalendarResponse{
		Year:      &adminpb.HolidayCalendarYear{Year: req.Msg.GetYear(), DayCount: int32(len(days))}, //nolint:gosec // 一年最多 366 天
		FirstDate: protoDate(days[0].Date),
		LastDate:  protoDate(days[len(days)-1].Date),
	}
	for _, d := range days {
		if d.Holiday {
			out.Year.HolidayCount++
			out.Holidays = append(out.Holidays, &adminpb.HolidayCalendarHoliday{Date: protoDate(d.Date), Note: d.Note})
		}
	}
	return connect.NewResponse(out), nil
}

func protoDate(t time.Time) *date.Date {
	return &date.Date{Year: int32(t.Year()), Month: int32(t.Month()), Day: int32(t.Day())} //nolint:gosec // time.Time 的日曆欄位在 Date 的範圍內
}

func (h *Admin) GetHolidayCalendarCoverage(ctx context.Context, _ *connect.Request[adminpb.GetHolidayCalendarCoverageRequest]) (*connect.Response[adminpb.GetHolidayCalendarCoverageResponse], error) {
	cal, err := h.src.Load(ctx)
	if err != nil {
		return nil, err
	}
	out := &adminpb.GetHolidayCalendarCoverageResponse{}
	for _, y := range cal.Coverage() {
		out.Years = append(out.Years, &adminpb.HolidayCalendarYear{Year: int32(y.Year), DayCount: int32(y.DayCount), HolidayCount: int32(y.HolidayCount)}) //nolint:gosec // 年份在 1..9999、天數至多 366
	}
	if through, ok := cal.CoveredThrough(h.now()); ok {
		out.CoveredThrough = &date.Date{Year: int32(through.Year()), Month: int32(through.Month()), Day: int32(through.Day())} //nolint:gosec // time.Time 的日曆欄位在 Date 的範圍內
	}
	return connect.NewResponse(out), nil
}

func withSentence(err error) error {
	var parse *bizcalendar.ParseError
	var ae *apperr.Error
	if !errors.As(err, &parse) || !errors.As(err, &ae) {
		return err
	}
	out := apperr.ForUser(ae.Kind(), parseSentence(parse))
	for _, v := range ae.FieldViolations() {
		out = out.On(v.Field)
	}
	return apperr.WithCause(out, err)
}

func parseSentence(e *bizcalendar.ParseError) uitext.Message {
	switch e.Problem {
	case bizcalendar.YearOutOfRange:
		return text.BizcalendarYearRange(text.BizcalendarYearRangeArgs{Min: bizcalendar.MinYear, Max: bizcalendar.MaxYear})
	case bizcalendar.ContentEmpty:
		return text.BizcalendarEmpty()
	case bizcalendar.HeaderMismatch:
		return text.BizcalendarHeaderMismatch(text.BizcalendarHeaderMismatchArgs{Line: e.Line, Header: bizcalendar.OfficeCalendarHeader})
	case bizcalendar.NULCharacter:
		return text.BizcalendarNulCharacter(text.BizcalendarNulCharacterArgs{Line: e.Line})
	case bizcalendar.DateInvalid:
		return text.BizcalendarDateInvalid(text.BizcalendarDateInvalidArgs{Line: e.Line, Input: strconv.Quote(e.Input)})
	case bizcalendar.DateOutsideYear:
		return text.BizcalendarDateWrongYear(text.BizcalendarDateWrongYearArgs{Line: e.Line, Date: e.Date, Year: e.Year})
	case bizcalendar.DateDuplicate:
		return text.BizcalendarDateDuplicate(text.BizcalendarDateDuplicateArgs{Line: e.Line, Date: e.Date, First: e.FirstLine})
	case bizcalendar.HolidayFlag:
		return text.BizcalendarHolidayFlag(text.BizcalendarHolidayFlagArgs{Line: e.Line, Working: bizcalendar.FlagWorking, Holiday: bizcalendar.FlagHoliday, Input: strconv.Quote(e.Input)})
	case bizcalendar.DaysMissing:
		return text.BizcalendarDaysMissing(text.BizcalendarDaysMissingArgs{Year: e.Year, Expected: e.Expected, Actual: e.Actual, Date: e.Date})
	case bizcalendar.ColumnCount:
		return text.BizcalendarColumnCount(text.BizcalendarColumnCountArgs{Line: e.Line, Expected: e.Expected, Actual: e.Actual})
	case bizcalendar.QuoteFormat:
		return text.BizcalendarQuoteFormat(text.BizcalendarQuoteFormatArgs{Line: e.Line})
	case bizcalendar.ContentUnreadable:
	}
	return text.BizcalendarUnreadable()
}
