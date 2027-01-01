package bizcalendar

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/bizcalendar/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/bizcalendar/v1alpha1/bizcalendarv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

const fixtureDir = "../../platform/bizcalendar/testdata/"

type fakeSource struct {
	actor adminaudit.Actor
	year  int
	cal   *bizcalendar.Calendar
}

func (f *fakeSource) Import(_ context.Context, actor adminaudit.Actor, year int, content string) (bizcalendar.ImportResult, error) {
	f.actor, f.year = actor, year
	days, err := bizcalendar.ParseOfficeCalendar(year, content)
	if err != nil {
		return bizcalendar.ImportResult{}, err
	}
	return bizcalendar.ImportResult{Year: year, DayCount: len(days), HolidayCount: 120, ReplacedDayCount: 3}, nil
}

func (f *fakeSource) Load(context.Context) (*bizcalendar.Calendar, error) { return f.cal, nil }

func newEnv(t *testing.T, src Source) bizcalendarv1alpha1connect.BizCalendarAdminServiceClient {
	t.Helper()
	return newEnvWith(t, NewAdmin(src, func() time.Time { return time.Date(2026, 11, 22, 4, 0, 0, 0, time.UTC) }))
}

func newEnvWith(t *testing.T, admin *Admin) bizcalendarv1alpha1connect.BizCalendarAdminServiceClient {
	t.Helper()
	path, handler := bizcalendarv1alpha1connect.NewBizCalendarAdminServiceHandler(admin, connect.WithInterceptors(rpc.NewInterceptor(slog.New(slog.DiscardHandler))))
	mux := http.NewServeMux()
	mux.Handle(path, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(w, r.WithContext(rpc.WithPrincipal(r.Context(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(42)})))
	}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return bizcalendarv1alpha1connect.NewBizCalendarAdminServiceClient(srv.Client(), srv.URL)
}

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(fixtureDir + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestImportPassesTheCallerAndProcedureAndMapsTheResult(t *testing.T) {
	f := &fakeSource{}
	c := newEnv(t, f)
	resp, err := c.ImportHolidayCalendar(context.Background(), connect.NewRequest(&adminpb.ImportHolidayCalendarRequest{Year: 2026, CsvContent: fixture(t, "115.csv")}))
	if err != nil {
		t.Fatal(err)
	}
	if f.actor != (adminaudit.Actor{AdminID: idfixture.Admin(42), Action: bizcalendarv1alpha1connect.BizCalendarAdminServiceImportHolidayCalendarProcedure}) || f.year != 2026 {
		t.Errorf("actor=%+v year=%d", f.actor, f.year)
	}
	m := resp.Msg
	if m.GetYear().GetYear() != 2026 || m.GetYear().GetDayCount() != 365 || m.GetYear().GetHolidayCount() != 120 || m.GetReplacedDayCount() != 3 {
		t.Errorf("resp = %v", m)
	}
}

func TestImportParseErrorsPointAtTheRequestFields(t *testing.T) {
	c := newEnv(t, &fakeSource{})
	for name, tc := range map[string]struct {
		req      *adminpb.ImportHolidayCalendarRequest
		field    string
		sentence uitext.Message
	}{
		"csv": {&adminpb.ImportHolidayCalendarRequest{Year: 2026, CsvContent: "bad"}, "csv_content",
			text.BizcalendarHeaderMismatch(text.BizcalendarHeaderMismatchArgs{Line: 1, Header: bizcalendar.OfficeCalendarHeader})},
		"year": {&adminpb.ImportHolidayCalendarRequest{Year: 0, CsvContent: "bad"}, "year",
			text.BizcalendarYearRange(text.BizcalendarYearRangeArgs{Min: bizcalendar.MinYear, Max: bizcalendar.MaxYear})},
	} {
		_, err := c.ImportHolidayCalendar(context.Background(), connect.NewRequest(tc.req))
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Fatalf("%s：code = %v", name, connect.CodeOf(err))
		}
		var ce *connect.Error
		if !errors.As(err, &ce) {
			t.Fatalf("%s：不是 connect 錯誤", name)
		}
		found, sentence := false, ""
		for _, d := range ce.Details() {
			v, verr := d.Value()
			if verr != nil {
				t.Fatal(verr)
			}
			switch v := v.(type) {
			case *errdetails.LocalizedMessage:
				sentence = v.GetMessage()
			case *errdetails.BadRequest:
				for _, fv := range v.GetFieldViolations() {
					if fv.GetField() == tc.field {
						found = fv.GetLocalizedMessage().GetMessage() == tc.sentence.String()
					}
				}
			}
		}
		if !found || sentence != tc.sentence.String() || ce.Message() != tc.sentence.Key() {
			t.Errorf("%s：%s 的欄位與頂層要是目錄句 %q，得到 %q（%v）", name, tc.field, tc.sentence, sentence, ce.Details())
		}
	}
}

func calendarOfYears(t *testing.T, files map[int]string) *bizcalendar.Calendar {
	t.Helper()
	var days []bizcalendar.Day
	for year, file := range files {
		parsed, err := bizcalendar.ParseOfficeCalendar(year, fixture(t, file))
		if err != nil {
			t.Fatal(err)
		}
		days = append(days, parsed...)
	}
	cal, err := bizcalendar.NewCalendar(days)
	if err != nil {
		t.Fatal(err)
	}
	return cal
}

func coverage(t *testing.T, cal *bizcalendar.Calendar) *adminpb.GetHolidayCalendarCoverageResponse {
	t.Helper()
	c := newEnv(t, &fakeSource{cal: cal})
	resp, err := c.GetHolidayCalendarCoverage(context.Background(), connect.NewRequest(&adminpb.GetHolidayCalendarCoverageRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	return resp.Msg
}

func TestCoverageMapsYearsAndCoveredThrough(t *testing.T) {
	msg := coverage(t, calendarOfYears(t, map[int]string{2026: "115.csv"}))
	if ys := msg.GetYears(); len(ys) != 1 || ys[0].GetYear() != 2026 || ys[0].GetDayCount() != 365 || ys[0].GetHolidayCount() != 120 {
		t.Errorf("years = %v", ys)
	}
	if d := msg.GetCoveredThrough(); d.GetYear() != 2026 || d.GetMonth() != 12 || d.GetDay() != 31 {
		t.Errorf("covered_through = %v", d)
	}
}

func TestCoveredThroughRunsThroughContiguousYears(t *testing.T) {
	msg := coverage(t, calendarOfYears(t, map[int]string{2026: "115.csv", 2027: "116.csv"}))
	if d := msg.GetCoveredThrough(); d.GetYear() != 2027 || d.GetMonth() != 12 || d.GetDay() != 31 {
		t.Errorf("covered_through = %v", d)
	}
}

func TestCoveredThroughStopsBeforeAGapYear(t *testing.T) {
	days := []bizcalendar.Day{}
	for day := time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC); day.Year() == 2028; day = day.AddDate(0, 0, 1) {
		days = append(days, bizcalendar.Day{Date: day})
	}
	first, err := bizcalendar.ParseOfficeCalendar(2026, fixture(t, "115.csv"))
	if err != nil {
		t.Fatal(err)
	}
	withGap, err := bizcalendar.NewCalendar(append(first, days...))
	if err != nil {
		t.Fatal(err)
	}
	if d := coverage(t, withGap).GetCoveredThrough(); d.GetYear() != 2026 || d.GetMonth() != 12 || d.GetDay() != 31 {
		t.Errorf("2027 沒有匯入，涵蓋應停在 2026-12-31：%v", d)
	}
}

func TestCoveredThroughIsUnsetWhenTodaysYearIsNotImported(t *testing.T) {
	msg := coverage(t, calendarOfYears(t, map[int]string{2027: "116.csv"}))
	if len(msg.GetYears()) != 1 || msg.GetCoveredThrough() != nil {
		t.Fatalf("resp = %v", msg)
	}
}

func TestCoverageOfAnEmptyCalendarHasNoCoveredThrough(t *testing.T) {
	cal, _ := bizcalendar.NewCalendar(nil)
	msg := coverage(t, cal)
	if len(msg.GetYears()) != 0 || msg.GetCoveredThrough() != nil {
		t.Fatalf("resp=%v", msg)
	}
}

func TestPreviewMapsTheParsedYearWithoutCallingTheSource(t *testing.T) {
	f := &fakeSource{}
	c := newEnv(t, f)
	content := fixture(t, "115.csv")
	resp, err := c.PreviewHolidayCalendar(context.Background(), connect.NewRequest(&adminpb.PreviewHolidayCalendarRequest{Year: 2026, CsvContent: content}))
	if err != nil {
		t.Fatal(err)
	}
	if f.actor != (adminaudit.Actor{}) || f.year != 0 {
		t.Errorf("預覽不得呼叫匯入：actor=%+v year=%d", f.actor, f.year)
	}
	days, err := bizcalendar.ParseOfficeCalendar(2026, content)
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, d := range days {
		if d.Holiday {
			want = append(want, d.Date.Format(time.DateOnly)+"|"+d.Note)
		}
	}
	m := resp.Msg
	if y := m.GetYear(); y.GetYear() != 2026 || y.GetDayCount() != 365 || int(y.GetHolidayCount()) != len(want) {
		t.Errorf("year = %v，預期放假 %d 天", y, len(want))
	}
	if d := m.GetFirstDate(); d.GetYear() != 2026 || d.GetMonth() != 1 || d.GetDay() != 1 {
		t.Errorf("first_date = %v", d)
	}
	if d := m.GetLastDate(); d.GetYear() != 2026 || d.GetMonth() != 12 || d.GetDay() != 31 {
		t.Errorf("last_date = %v", d)
	}
	var got []string
	for _, h := range m.GetHolidays() {
		d := h.GetDate()
		got = append(got, time.Date(int(d.GetYear()), time.Month(d.GetMonth()), int(d.GetDay()), 0, 0, 0, 0, time.UTC).Format(time.DateOnly)+"|"+h.GetNote())
	}
	if !slices.Equal(got, want) || !slices.IsSorted(got) {
		t.Errorf("holidays = %v，預期 %v", got, want)
	}
}

func TestPreviewRejectsWhatImportRejectsWithTheSameMessage(t *testing.T) {
	c := newEnv(t, &fakeSource{})
	for name, tc := range map[string]struct {
		year int32
		csv  string
	}{
		"壞內容":    {2026, "bad"},
		"年份不符":   {2027, fixture(t, "115.csv")},
		"年份超出範圍": {0, fixture(t, "115.csv")},
	} {
		_, importErr := c.ImportHolidayCalendar(context.Background(), connect.NewRequest(&adminpb.ImportHolidayCalendarRequest{Year: tc.year, CsvContent: tc.csv}))
		_, previewErr := c.PreviewHolidayCalendar(context.Background(), connect.NewRequest(&adminpb.PreviewHolidayCalendarRequest{Year: tc.year, CsvContent: tc.csv}))
		if connect.CodeOf(previewErr) != connect.CodeInvalidArgument {
			t.Fatalf("%s：code = %v", name, connect.CodeOf(previewErr))
		}
		var pe, ie *connect.Error
		if !errors.As(previewErr, &pe) || !errors.As(importErr, &ie) || pe.Message() != ie.Message() || errsentence.Of(pe) != errsentence.Of(ie) {
			t.Errorf("%s：預覽 %v 與匯入 %v 的訊息不同", name, previewErr, importErr)
		}
	}
}

func TestPreviewOrdersDaysByDateWhateverTheRowOrder(t *testing.T) {
	lines := strings.Split(strings.TrimSpace(strings.TrimPrefix(fixture(t, "115.csv"), "\ufeff")), "\n")
	header, rows := lines[0], lines[1:]
	slices.Reverse(rows)
	content := strings.Join(append([]string{header}, rows...), "\n") + "\n"
	resp, err := newEnv(t, &fakeSource{}).PreviewHolidayCalendar(context.Background(), connect.NewRequest(&adminpb.PreviewHolidayCalendarRequest{Year: 2026, CsvContent: content}))
	if err != nil {
		t.Fatal(err)
	}
	m := resp.Msg
	if d := m.GetFirstDate(); d.GetMonth() != 1 || d.GetDay() != 1 {
		t.Errorf("first_date = %v", d)
	}
	if d := m.GetLastDate(); d.GetMonth() != 12 || d.GetDay() != 31 {
		t.Errorf("last_date = %v", d)
	}
	var got []string
	for _, h := range m.GetHolidays() {
		d := h.GetDate()
		got = append(got, time.Date(int(d.GetYear()), time.Month(d.GetMonth()), int(d.GetDay()), 0, 0, 0, 0, time.UTC).Format(time.DateOnly))
	}
	if len(got) == 0 || !slices.IsSorted(got) {
		t.Errorf("holidays 沒有依日期排序：%v", got)
	}
}
