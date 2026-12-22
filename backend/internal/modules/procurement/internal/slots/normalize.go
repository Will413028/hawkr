package slots

import (
	"fmt"
	"regexp"
	"strconv"
)

var fullDatePattern = regexp.MustCompile(`^(\d{4})[-/.年](\d{1,2})[-/.月](\d{1,2})日?$`)

var monthDayOnlyPattern = regexp.MustCompile(`^(\d{1,2})[-/.月](\d{1,2})日?$`)

func normalizeDeliveryDate(raw string) (string, bool) {
	m := fullDatePattern.FindStringSubmatch(raw)
	if m == nil {
		return raw, false
	}
	month, day := m[2], m[3]
	if len(month) == 1 {
		month = "0" + month
	}
	if len(day) == 1 {
		day = "0" + day
	}
	return fmt.Sprintf("%s-%s-%s", m[1], month, day), true
}

func dateFormatReason(v string) Reason {
	if m := monthDayOnlyPattern.FindStringSubmatch(v); m != nil {
		month, _ := strconv.Atoi(m[1])
		day, _ := strconv.Atoi(m[2])
		if month >= 1 && month <= 12 && day >= 1 && day <= 31 {
			return ReasonDateMissingYear
		}
	}
	return ReasonDateFormat
}
