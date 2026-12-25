package auditreason

import (
	"strings"
	"unicode/utf8"
)

const (
	MinCaseReferenceRunes = 4
	MaxCaseReferenceRunes = 200
)

type CaseReferenceIssue int

const (
	CaseReferenceOK CaseReferenceIssue = iota
	CaseReferenceEdgeSpace
	CaseReferenceLength
	CaseReferenceControlCharacter
	CaseReferenceNoDigit
)

func CheckCaseReferenceIssue(ref string) CaseReferenceIssue {
	if strings.TrimSpace(ref) != ref {
		return CaseReferenceEdgeSpace
	}
	if n := utf8.RuneCountInString(ref); n < MinCaseReferenceRunes || n > MaxCaseReferenceRunes {
		return CaseReferenceLength
	}
	hasDigit := false
	for _, r := range ref {
		if r < 0x20 || r == 0x7f {
			return CaseReferenceControlCharacter
		}
		if r >= '0' && r <= '9' {
			hasDigit = true
		}
	}
	if !hasDigit {
		return CaseReferenceNoDigit
	}
	return CaseReferenceOK
}

func CaseReferenceProblem(ref string) string {
	switch CheckCaseReferenceIssue(ref) {
	case CaseReferenceEdgeSpace:
		return "不得有首尾空白"
	case CaseReferenceLength:
		return "長度必須介於 4 與 200 之間"
	case CaseReferenceControlCharacter:
		return "不得含控制字元"
	case CaseReferenceNoDigit:
		return "至少需含一個數字"
	case CaseReferenceOK:
	}
	return ""
}
