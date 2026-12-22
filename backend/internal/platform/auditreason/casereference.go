package auditreason

import (
	"strings"
	"unicode/utf8"
)

const (
	MinCaseReferenceRunes = 4
	MaxCaseReferenceRunes = 200
)

func CaseReferenceProblem(ref string) string {
	if strings.TrimSpace(ref) != ref {
		return "不得有首尾空白"
	}
	if n := utf8.RuneCountInString(ref); n < MinCaseReferenceRunes || n > MaxCaseReferenceRunes {
		return "長度必須介於 4 與 200 之間"
	}
	hasDigit := false
	for _, r := range ref {
		if r < 0x20 || r == 0x7f {
			return "不得含控制字元"
		}
		if r >= '0' && r <= '9' {
			hasDigit = true
		}
	}
	if !hasDigit {
		return "至少需含一個數字"
	}
	return ""
}
