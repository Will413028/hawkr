package idcolumns

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	idsImport     = "github.com/Will413028/hawkr/backend/internal/platform/ids"
	overridesKey  = "        overrides:"
	itemPrefix    = "          - "
	columnPrefix  = "          - column:"
	entryIndented = "            "
)

func ConfigColumns(dir string, config []byte) ([]Column, error) {
	var parsed struct {
		SQL []struct {
			Schema yaml.Node `yaml:"schema"`
		} `yaml:"sql"`
	}
	if err := yaml.Unmarshal(config, &parsed); err != nil {
		return nil, fmt.Errorf("idcolumns：%s：%w", dir, err)
	}
	var out []Column
	for _, entry := range parsed.SQL {
		var schemas []string
		if entry.Schema.Kind == yaml.ScalarNode {
			schemas = []string{entry.Schema.Value}
		} else if err := entry.Schema.Decode(&schemas); err != nil {
			return nil, fmt.Errorf("idcolumns：%s：%w", dir, err)
		}
		for _, schema := range schemas {
			raw, err := os.ReadFile(filepath.Join(dir, schema)) //nolint:gosec // schema files listed by the module's own sqlc.yaml
			if err != nil {
				return nil, fmt.Errorf("idcolumns：%w", err)
			}
			out = append(out, ParseColumns(string(raw))...)
			out = append(out, viewColumns(string(raw))...)
		}
	}
	return out, nil
}

func viewColumns(sql string) []Column {
	var out []Column
	for _, name := range ViewColumnNames() {
		view := name[:strings.LastIndex(name, ".")]
		if strings.Contains(sql, "CREATE VIEW "+view+" AS") {
			out = append(out, Column{Name: name})
		}
	}
	return out
}

func ViewColumnNames() []string {
	return slices.Sorted(func(yield func(string) bool) {
		for name := range ViewColumns {
			if !yield(name) {
				return
			}
		}
		for name := range UnionViewColumns {
			if !yield(name) {
				return
			}
		}
	})
}

func unionNotNull(name string, from []string, sources map[string]Column) (bool, error) {
	notNull := true
	for _, source := range from {
		origin, known := sources[source]
		if !known {
			return false, fmt.Errorf("idcolumns：view 欄位 %s 的來源 %s 不在這份設定讀的 schema", name, source)
		}
		notNull = notNull && origin.NotNull
	}
	return notNull, nil
}

func Override(config []byte, found []Column, columns, views map[string]string, unions map[string][]string, converted []string, sources map[string]Column) ([]byte, error) {
	var entries []Column
	entity := map[string]string{}
	for _, c := range found {
		source := c.Name
		if from, ok := unions[c.Name]; ok {
			notNull, err := unionNotNull(c.Name, from, sources)
			if err != nil {
				return nil, err
			}
			c.NotNull = notNull
		}
		if from, ok := views[c.Name]; ok {
			origin, known := sources[from]
			if !known {
				return nil, fmt.Errorf("idcolumns：view 欄位 %s 的來源 %s 不在這份設定讀的 schema", c.Name, from)
			}
			source, c.NotNull, c.Array = from, origin.NotNull, origin.Array
		}
		if e := columns[source]; slices.Contains(converted, e) {
			entries, entity[c.Name] = append(entries, c), e
		}
	}
	slices.SortFunc(entries, func(a, b Column) int { return cmp.Compare(a.Name, b.Name) })
	var generated []string
	for _, c := range entries {
		generated = append(generated,
			columnPrefix+fmt.Sprintf(" %q", c.Name),
			entryIndented+"go_type:",
			entryIndented+"  import: \""+idsImport+"\"",
			entryIndented+"  type: \""+entity[c.Name]+"\"",
		)
		if !c.NotNull && !c.Array {
			generated = append(generated, entryIndented+"  pointer: true")
		}
		if c.Array {
			generated = append(generated, entryIndented+"  slice: true")
		}
	}
	var out []string
	inOverrides, skipping, found2 := false, false, false
	for line := range strings.SplitSeq(string(config), "\n") {
		if inOverrides {
			switch {
			case strings.HasPrefix(line, columnPrefix):
				skipping = true
				continue
			case strings.HasPrefix(line, itemPrefix):
				skipping = false
			case strings.HasPrefix(line, entryIndented):
				if skipping {
					continue
				}
			default:
				inOverrides, skipping = false, false
			}
		}
		out = append(out, line)
		if line == overridesKey {
			out = append(out, generated...)
			inOverrides, found2 = true, true
		}
	}
	if !found2 && len(generated) > 0 {
		return nil, errors.New("idcolumns：sqlc.yaml 沒有 overrides 區塊")
	}
	return []byte(strings.Join(out, "\n")), nil
}

func Generate(dir string) (current, want []byte, err error) {
	current, err = os.ReadFile(filepath.Join(dir, "sqlc.yaml")) //nolint:gosec // the module's own sqlc.yaml
	if err != nil {
		return nil, nil, fmt.Errorf("idcolumns：%w", err)
	}
	found, err := ConfigColumns(dir, current)
	if err != nil {
		return nil, nil, err
	}
	sources := map[string]Column{}
	views := ViewColumnNames()
	for _, c := range found {
		if !slices.Contains(views, c.Name) {
			sources[c.Name] = c
		}
	}
	want, err = Override(current, found, Columns, ViewColumns, UnionViewColumns, Converted, sources)
	return current, want, err
}

func ConfigDirs(root string) ([]string, error) {
	var out []string
	for _, pattern := range []string{"internal/modules/*/db/sqlc.yaml", "internal/platform/*/db/sqlc.yaml"} {
		matches, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil {
			return nil, fmt.Errorf("idcolumns：%w", err)
		}
		for _, m := range matches {
			out = append(out, filepath.Dir(m))
		}
	}
	return out, nil
}
