package arch

import (
	"regexp"
	"strings"
)

var (
	storesWrite = regexp.MustCompile(`(?is)\bupdate\s+(?:only\s+)?"?seller"?\s*\.\s*"?stores"?\b|\binsert\s+into\s+"?seller"?\s*\.\s*"?stores"?\b.*?\bon\s+conflict\b.*?\bdo\s+update\b`)
	setKeyword  = regexp.MustCompile(`(?i)^set\b`)
	setEnd      = regexp.MustCompile(`(?i)^(?:where|from|returning)\b`)
	distinctEnd = regexp.MustCompile(`(?i)\bdistinct\s*$`)
	accountIDs  = regexp.MustCompile(`(?i)\baccount_id\b`)
)

func ReassignsStoreOwner(sql string) bool {
	sql = StripSQLComments(sql)
	for _, at := range storesWrite.FindAllStringIndex(sql, -1) {
		if setsAccountID(sql[at[1]:]) {
			return true
		}
	}
	return false
}

func setsAccountID(rest string) bool {
	depth, start, inSet, inValue := 0, 0, false, false
	assigns := func(end int) bool { return inSet && !inValue && accountIDs.MatchString(rest[start:end]) }
	for i := 0; i < len(rest); i++ {
		boundary := i == 0 || !isSQLWordByte(rest[i-1])
		switch c := rest[i]; {
		case c == '\'':
			i = skipQuoted(rest, i) - 1
		case c == '(':
			depth++
		case c == ')':
			depth--
		case depth > 0:
		case c == ';':
			return false
		case !inSet && boundary && setKeyword.MatchString(rest[i:]):
			inSet, start = true, i+len("set")
		case inSet && boundary && setEnd.MatchString(rest[i:]) && !distinctEnd.MatchString(rest[:i]):
			return false
		case inSet && !inValue && c == '=':
			if assigns(i) {
				return true
			}
			inValue = true
		case inSet && c == ',':
			start, inValue = i+1, false
		}
	}
	return false
}

func isSQLWordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || strings.ContainsRune("abcdefghijklmnopqrstuvwxyz", rune(c|0x20))
}
