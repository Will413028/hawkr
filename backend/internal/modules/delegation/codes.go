package delegation

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
)

var constraintLiteral = regexp.MustCompile(`'([^']*)'`)

func (m *Module) ConstraintValues(ctx context.Context, names ...string) (map[string][]string, error) {
	if m.db == nil {
		return nil, errors.New("delegation: ConstraintValues requires a database")
	}
	rows, err := m.db.Conn(ctx).Query(ctx, `
SELECT c.conname, pg_get_constraintdef(c.oid)
FROM pg_constraint c
JOIN pg_namespace n ON n.oid = c.connamespace
WHERE n.nspname = 'delegation' AND c.contype = 'c' AND c.conname = ANY($1)`, names)
	if err != nil {
		return nil, fmt.Errorf("delegation: read check constraints: %w", err)
	}
	defer rows.Close()
	out := make(map[string][]string, len(names))
	for rows.Next() {
		var name, def string
		if err := rows.Scan(&name, &def); err != nil {
			return nil, fmt.Errorf("delegation: scan check constraint: %w", err)
		}
		var values []string
		for _, m := range constraintLiteral.FindAllStringSubmatch(def, -1) {
			if !slices.Contains(values, m[1]) {
				values = append(values, m[1])
			}
		}
		slices.Sort(values)
		out[name] = values
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("delegation: read check constraints: %w", err)
	}
	for _, n := range names {
		if _, ok := out[n]; !ok {
			return nil, fmt.Errorf("delegation: check constraint %s not found", n)
		}
	}
	return out, nil
}
