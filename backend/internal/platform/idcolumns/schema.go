package idcolumns

import (
	"regexp"
	"slices"
	"strings"
)

type Column struct {
	Name    string
	NotNull bool
	Array   bool
}

var (
	createTable = regexp.MustCompile(`(?m)^CREATE (?:UNLOGGED )?TABLE (?:IF NOT EXISTS )?([a-z_]+\.[a-z0-9_]+)`)
	uuidColumn  = regexp.MustCompile(`(?i)^\s*\(?\s*([a-z0-9_]+)\s+uuid(\[\])?(\s|,|\)|$)`)
	primaryKey  = regexp.MustCompile(`(?i)^\s*(?:CONSTRAINT \S+ )?PRIMARY KEY \(([^)]*)\)`)
)

func ParseColumns(sql string) []Column {
	var out []Column
	for _, at := range createTable.FindAllStringSubmatchIndex(sql, -1) {
		table := sql[at[2]:at[3]]
		body, _, _ := strings.Cut(sql[at[1]:], ";")
		if strings.HasPrefix(strings.TrimSpace(body), "PARTITION OF") {
			continue
		}
		var columns []Column
		var keys []string
		for line := range strings.SplitSeq(body, "\n") {
			if m := primaryKey.FindStringSubmatch(line); m != nil {
				for key := range strings.SplitSeq(m[1], ",") {
					keys = append(keys, strings.TrimSpace(key))
				}
				continue
			}
			if m := uuidColumn.FindStringSubmatch(line); m != nil {
				upper := strings.ToUpper(line)
				columns = append(columns, Column{
					Name:    table + "." + m[1],
					NotNull: strings.Contains(upper, "NOT NULL") || strings.Contains(upper, "PRIMARY KEY"),
					Array:   m[2] != "",
				})
			}
		}
		for i, c := range columns {
			if slices.Contains(keys, c.Name[len(table)+1:]) {
				columns[i].NotNull = true
			}
		}
		out = append(out, columns...)
	}
	return out
}

func Problems(found []string, columns, exceptions, views map[string]string, unions map[string][]string) []string {
	var out []string
	seen := map[string]bool{}
	for _, name := range found {
		seen[name] = true
		listed := 0
		for _, table := range []map[string]string{columns, exceptions, views} {
			if _, ok := table[name]; ok {
				listed++
			}
		}
		switch {
		case listed == 0:
			out = append(out, name+" 是 uuid 欄位，卻不在對照表、例外名單與 view 欄位表")
		case listed > 1:
			out = append(out, name+" 同時列在兩張表")
		}
	}
	for _, table := range []map[string]string{columns, exceptions, views} {
		for name := range table {
			if !seen[name] {
				out = append(out, "列了 "+name+"，卻沒有這個 uuid 欄位")
			}
		}
	}
	for name, source := range views {
		_, entity := columns[source]
		_, excepted := exceptions[source]
		if !entity && !excepted {
			out = append(out, "view 欄位 "+name+" 的來源 "+source+" 不在對照表或例外名單")
		}
	}
	for name, sources := range unions {
		if _, own := columns[name]; !own {
			out = append(out, "聯集 view 欄位 "+name+" 有自己的種類，要列在對照表")
		}
		if len(sources) == 0 {
			out = append(out, "聯集 view 欄位 "+name+" 沒有列來源")
		}
		for _, source := range sources {
			if _, entity := columns[source]; !entity {
				out = append(out, "聯集 view 欄位 "+name+" 的來源 "+source+" 不在對照表")
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func Modules(columns map[string]string) map[string][]string {
	out := map[string][]string{}
	for name, entity := range columns {
		module, _, _ := strings.Cut(name, ".")
		if !slices.Contains(out[entity], module) {
			out[entity] = append(out[entity], module)
		}
	}
	for _, modules := range out {
		slices.Sort(modules)
	}
	return out
}
