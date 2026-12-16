package twaddr

import (
	"strings"
	"unicode/utf8"
)

//go:generate go run generate.go

type Town struct {
	Code string
	Name string

	CountyCode string
	CountyName string

	PostalCode string
}

type County struct {
	Code string
	Name string
}

var byCode = func() map[string]Town {
	m := make(map[string]Town, len(towns))
	for _, t := range towns {
		m[t.Code] = t
	}
	return m
}()

func TownByCode(code string) (Town, bool) {
	t, ok := byCode[code]
	return t, ok
}

var countyByCode = func() map[string]County {
	m := map[string]County{}
	for _, c := range Counties() {
		m[c.Code] = c
	}
	return m
}()

func CountyByCode(code string) (County, bool) {
	c, ok := countyByCode[code]
	return c, ok
}

func Towns() []Town { return append([]Town(nil), towns...) }

func Counties() []County {
	var out []County
	seen := map[string]bool{}
	for _, t := range towns {
		if !seen[t.CountyCode] {
			seen[t.CountyCode] = true
			out = append(out, County{Code: t.CountyCode, Name: t.CountyName})
		}
	}
	return out
}

func Split(address string) (townCode, detail string, ok bool) {
	trimmed := strings.TrimSpace(address)
	normalized := strings.NewReplacer("台", "臺").Replace(trimmed)
	var match Town
	matches := 0
	for _, t := range towns {
		if strings.HasPrefix(normalized, t.CountyName+t.Name) {
			match, matches = t, matches+1
		}
	}
	if matches != 1 {
		return "", "", false
	}
	return match.Code, strings.TrimSpace(string([]rune(trimmed)[utf8.RuneCountInString(match.CountyName+match.Name):])), true
}
