package auditreason

import (
	"strings"
	"testing"
)

func TestCaseReferenceProblem(t *testing.T) {
	for _, ref := range []string{"HK-1", "案件編號一二三4", strings.Repeat("1", MaxCaseReferenceRunes)} {
		if p := CaseReferenceProblem(ref); p != "" {
			t.Errorf("%q: %s", ref, p)
		}
	}
	for _, ref := range []string{"", "HK1", strings.Repeat("1", MaxCaseReferenceRunes+1), " HK-1", "HK-1 ", "HK\n-1", "HK\x7f-1", "HK-ABC"} {
		if CaseReferenceProblem(ref) == "" {
			t.Errorf("%q was accepted", ref)
		}
	}
}
