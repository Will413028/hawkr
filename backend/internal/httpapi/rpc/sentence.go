package rpc

import (
	"errors"
	"strconv"

	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/auditreason"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/reveal"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type deferredError struct {
	err      *apperr.Error
	sentence func(uitext.Locale) uitext.Message
}

func (e *deferredError) Error() string { return e.err.Error() }
func (e *deferredError) Unwrap() error { return e.err }

func deferredFieldError(path, developer string, sentence func(uitext.Locale) uitext.Message) error {
	return fieldError(path, &deferredError{err: apperr.DeveloperOnly(apperr.KindInvalidInput, developer).On(path), sentence: sentence})
}

func userCopy(ae *apperr.Error, m uitext.Message) *apperr.Error {
	out := apperr.ForUser(ae.Kind(), m)
	for _, v := range ae.FieldViolations() {
		out = out.On(v.Field)
	}
	return out
}

func typedSentence(l uitext.Locale, err error) (uitext.Message, bool) {
	var deferred *deferredError
	var reasonErr *auditreason.Error
	var revealErr *reveal.Error
	var calendarErr *bizcalendar.ParseError
	switch {
	case errors.As(err, &deferred):
		return deferred.sentence(l), true
	case errors.As(err, &reasonErr):
		return auditReasonSentence(l, reasonErr.Problem), true
	case errors.As(err, &revealErr):
		return revealSentence(l, revealErr), true
	case errors.As(err, &calendarErr):
		return calendarSentence(calendarErr), true
	}
	return uitext.Message{}, false
}

func auditReasonSentence(l uitext.Locale, p auditreason.Problem) uitext.Message {
	switch p {
	case auditreason.ReasonMissing:
	case auditreason.ReasonTooLong:
		return text.CommonReasonTooLong(l, text.CommonReasonTooLongArgs{Max: auditreason.MaxRunes})
	case auditreason.CommentTooLong:
		return text.CommonNoteTooLong(l, text.CommonNoteTooLongArgs{Max: auditreason.MaxRunes})
	}
	return text.CommonReasonRequired(l)
}

func revealSentence(l uitext.Locale, e *reveal.Error) uitext.Message {
	switch e.CaseReference {
	case auditreason.CaseReferenceEdgeSpace:
		return text.CommonCaseReferenceEdgeSpace(l)
	case auditreason.CaseReferenceLength:
		return text.CommonCaseReferenceLength(l, text.CommonCaseReferenceLengthArgs{Min: auditreason.MinCaseReferenceRunes, Max: auditreason.MaxCaseReferenceRunes})
	case auditreason.CaseReferenceControlCharacter:
		return text.CommonCaseReferenceControlCharacter(l)
	case auditreason.CaseReferenceNoDigit:
		return text.CommonCaseReferenceDigitRequired(l)
	case auditreason.CaseReferenceOK:
	}
	return text.CommonRevealReasonRequired()
}

func calendarSentence(e *bizcalendar.ParseError) uitext.Message {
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
