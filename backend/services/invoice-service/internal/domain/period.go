package domain

import (
	"fmt"
	"time"

	"github.com/Will413028/hawkr/go-pkg/timeutil"
)

func InvoiceDateTaipei(paidAtUTC time.Time) time.Time {
	return timeutil.Date(paidAtUTC.In(timeutil.LocationTaipei))
}

func AmegoPeriod(t time.Time) (year, period int) {
	lt := t.In(timeutil.LocationTaipei)
	return lt.Year(), (int(lt.Month()) - 1) / 2
}

func TaxPeriodCode(dateTaipei time.Time) string {
	lt := dateTaipei.In(timeutil.LocationTaipei)
	rocYear := lt.Year() - 1911
	period := (int(lt.Month()) + 1) / 2
	return fmt.Sprintf("%03d%02d", rocYear, period)
}

func ParseTaxPeriodCode(code string) (year, period int, err error) {
	if len(code) != 5 {
		return 0, 0, fmt.Errorf("invoice: tax period code must be 5 chars: %q", code)
	}
	for _, r := range code {
		if r < '0' || r > '9' {
			return 0, 0, fmt.Errorf("invoice: tax period code must be numeric: %q", code)
		}
	}
	roc := int(code[0]-'0')*100 + int(code[1]-'0')*10 + int(code[2]-'0')
	period = int(code[3]-'0')*10 + int(code[4]-'0')
	if period < 1 || period > 6 {
		return 0, 0, fmt.Errorf("invoice: tax period out of range 1..6: %q", code)
	}
	return roc + 1911, period, nil
}

func periodBoundsTaipei(year, period int) (firstMonth time.Month, nextOddYear int, nextOddMonth time.Month) {
	firstMonth = time.Month(2*period - 1)
	nextOddYear, nextOddMonth = year, time.Month(2*period+1)
	if period == 6 {
		nextOddYear, nextOddMonth = year+1, time.January
	}
	return firstMonth, nextOddYear, nextOddMonth
}

func PeriodEndTaipei(taxPeriodCode string) (time.Time, error) {
	year, period, err := ParseTaxPeriodCode(taxPeriodCode)
	if err != nil {
		return time.Time{}, err
	}
	_, ny, nm := periodBoundsTaipei(year, period)
	return time.Date(ny, nm, 1, 0, 0, 0, 0, timeutil.LocationTaipei).Add(-time.Second), nil
}

func PeriodFilingDueTaipei(taxPeriodCode string) (time.Time, error) {
	year, period, err := ParseTaxPeriodCode(taxPeriodCode)
	if err != nil {
		return time.Time{}, err
	}
	_, ny, nm := periodBoundsTaipei(year, period)
	return time.Date(ny, nm, 16, 0, 0, 0, 0, timeutil.LocationTaipei).Add(-time.Second), nil
}

func ProviderCloseDeadlineTaipei(taxPeriodCode string) (time.Time, error) {
	year, period, err := ParseTaxPeriodCode(taxPeriodCode)
	if err != nil {
		return time.Time{}, err
	}
	_, ny, nm := periodBoundsTaipei(year, period)
	return time.Date(ny, nm, 6, 0, 0, 0, 0, timeutil.LocationTaipei).Add(-time.Second), nil
}

func WithinVoidWindow(taxPeriodCode string, now time.Time) (bool, error) {
	deadline, err := ProviderCloseDeadlineTaipei(taxPeriodCode)
	if err != nil {
		return false, err
	}
	return !now.In(timeutil.LocationTaipei).After(deadline), nil
}

const (
	ReportedStatusNotReported = "NOT_REPORTED"
	ReportedStatusReported    = "REPORTED"
	ReportedStatusUnknown     = "UNKNOWN"
)

func ReportedStatus(taxPeriodCode string, now time.Time) (string, error) {
	end, err := PeriodEndTaipei(taxPeriodCode)
	if err != nil {
		return "", err
	}
	due, err := PeriodFilingDueTaipei(taxPeriodCode)
	if err != nil {
		return "", err
	}
	nowTaipei := now.In(timeutil.LocationTaipei)
	switch {
	case nowTaipei.Before(end):
		return ReportedStatusNotReported, nil
	case nowTaipei.After(due):
		return ReportedStatusReported, nil
	default:
		return ReportedStatusUnknown, nil
	}
}
