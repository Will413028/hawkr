package app

import (
	"regexp"
	"slices"
	"testing"
)

type requiredID struct {
	Table  string
	Column string
	Checks []string
}

var zeroRejectingCheck = regexp.MustCompile(`^CHECK \(\('00000000-0000-0000-0000-000000000000'::uuid <> ALL \(ARRAY\[[a-z0-9_, "]+\]\)\)\)$`)

func zeroIDProblems(columns []requiredID, exceptions map[string]string) []string {
	var out []string
	used := map[string]bool{}
	for _, c := range columns {
		at := c.Table + "." + c.Column
		_, excepted := exceptions[at]
		rejected := slices.ContainsFunc(c.Checks, zeroRejectingCheck.MatchString)
		switch {
		case excepted && rejected:
			used[at] = true
			out = append(out, at+" 在例外名單裡卻有約束擋全零：刪掉這一筆例外或把欄位移出約束")
		case excepted:
			used[at] = true
		case !rejected:
			out = append(out, at+" 是 NOT NULL 的 uuid 卻沒擋全零：加進該表的 <table>_ids_present")
		}
	}
	for at := range exceptions {
		if !used[at] {
			out = append(out, "例外 "+at+" 沒有欄位用到：刪掉這一筆")
		}
	}
	slices.Sort(out)
	return out
}

func TestZeroUUIDProblems(t *testing.T) {
	const (
		present     = `CHECK (('00000000-0000-0000-0000-000000000000'::uuid <> ALL (ARRAY[id, owner_id])))`
		conditional = `CHECK (((kind = 'A'::text) = (source_id <> '00000000-0000-0000-0000-000000000000'::uuid)))`
		weakened    = `CHECK ((('00000000-0000-0000-0000-000000000000'::uuid <> ALL (ARRAY[id])) OR (kind = 'A'::text)))`
	)
	columns := []requiredID{
		{Table: "shop.things", Column: "id", Checks: []string{present}},
		{Table: "shop.things", Column: "bare_id"},
		{Table: "shop.things", Column: "source_id", Checks: []string{conditional}},
		{Table: "shop.things", Column: "weak_id", Checks: []string{weakened}},
		{Table: "shop.things", Column: "allowed_id", Checks: []string{conditional}},
		{Table: "shop.things", Column: "owner_id", Checks: []string{conditional, present}},
	}
	got := zeroIDProblems(columns, map[string]string{
		"shop.things.allowed_id": "x",
		"shop.things.owner_id":   "x",
		"shop.things.gone_id":    "x",
	})
	want := []string{
		"shop.things.bare_id 是 NOT NULL 的 uuid 卻沒擋全零：加進該表的 <table>_ids_present",
		"shop.things.owner_id 在例外名單裡卻有約束擋全零：刪掉這一筆例外或把欄位移出約束",
		"shop.things.source_id 是 NOT NULL 的 uuid 卻沒擋全零：加進該表的 <table>_ids_present",
		"shop.things.weak_id 是 NOT NULL 的 uuid 卻沒擋全零：加進該表的 <table>_ids_present",
		"例外 shop.things.gone_id 沒有欄位用到：刪掉這一筆",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("得到 %q，預期 %q", got, want)
	}
}
