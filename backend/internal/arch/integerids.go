package arch

import (
	"fmt"
	"regexp"
	"strings"
)

type IntegerIDException struct {
	Module string
	Table  string
	Column string
	Reason string
}

var (
	integerColumn = regexp.MustCompile(`(?i)"?\b(\w+)"?\s+(BIGINT|INT8|BIGSERIAL|SERIAL8|INTEGER|INT|INT4|SERIAL|SERIAL4|SMALLINT|INT2|SMALLSERIAL|SERIAL2)\b(\s*(?:\[\s*\d*\s*\]|ARRAY\b))?([^,\n]*)`)
	tableOpen     = regexp.MustCompile(`(?i)\bCREATE\s+(?:UNLOGGED\s+)?TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?"?\w+"?\."?(\w+)"?`)
	statementOpen = regexp.MustCompile(`(?i)\b(?:CREATE|ALTER)\s`)
	autoNumber    = regexp.MustCompile(`(?i)\bGENERATED\b.*\bAS\s+IDENTITY\b|\bnextval\s*\(`)
	idName        = regexp.MustCompile(`(?i)(?:^|_)ids?$`)
)

func CheckIntegerIDs(module, file, content string, allowed map[string]bool, exceptions []IntegerIDException, usedNames map[string]bool, usedExceptions map[IntegerIDException]bool) []string {
	sql := StripSQLComments(content)
	var out []string
	for _, m := range integerColumn.FindAllStringSubmatchIndex(sql, -1) {
		name, kind := strings.ToLower(sql[m[2]:m[3]]), strings.ToUpper(sql[m[4]:m[5]])
		array := m[6] >= 0
		table := enclosingTable(sql[:m[0]])
		if exceptIntegerID(module, table, name, exceptions, usedExceptions) {
			continue
		}
		wide := kind == "BIGINT" || kind == "INT8"
		reason := ""
		switch {
		case strings.Contains(kind, "SERIAL"), autoNumber.MatchString(sql[m[8]:m[9]]):
			reason = "是資料庫發的流水號"
		case array && wide:
			reason = "是整數陣列"
		case idName.MatchString(name):
			reason = "是整數的 ID"
		case wide && !allowed[name]:
			reason = "是 BIGINT，不在金額、版本、序號、計數的名單"
		}
		if reason == "" {
			if wide {
				usedNames[name] = true
			}
			continue
		}
		out = append(out, fmt.Sprintf("%s 的 %s：%s.%s %s；實體的 ID 是 uuid（ADR docs/adr/2026-09-25-row-identity-by-data-kind.md），"+
			"不是 ID 的數量才把欄名加進 integerColumnNames", module, file, table, name, reason))
	}
	return out
}

func enclosingTable(before string) string {
	opens := statementOpen.FindAllStringIndex(before, -1)
	if len(opens) == 0 {
		return ""
	}
	if m := tableOpen.FindStringSubmatch(before[opens[len(opens)-1][0]:]); m != nil {
		return strings.ToLower(m[1])
	}
	return ""
}

func exceptIntegerID(module, table, column string, exceptions []IntegerIDException, used map[IntegerIDException]bool) bool {
	for _, e := range exceptions {
		if e.Module == module && e.Table == table && e.Column == column {
			used[e] = true
			return true
		}
	}
	return false
}
