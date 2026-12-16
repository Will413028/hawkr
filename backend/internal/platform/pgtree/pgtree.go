package pgtree

import (
	"encoding/json"
	"fmt"
	"sort"

	pg_query "github.com/pganalyze/pg_query_go/v6"
)

func Parse(sql string) (any, error) {
	js, err := pg_query.ParseToJSON(sql)
	if err != nil {
		return nil, fmt.Errorf("無法解析 SQL：%w", err)
	}
	var tree any
	if err := json.Unmarshal([]byte(js), &tree); err != nil {
		return nil, fmt.Errorf("解析樹：%w", err)
	}
	return tree, nil
}

func Walk(n any, visit func(map[string]any)) {
	switch v := n.(type) {
	case map[string]any:
		visit(v)
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			Walk(v[k], visit)
		}
	case []any:
		for _, c := range v {
			Walk(c, visit)
		}
	}
}
