//go:build integration

package prospect_test

import (
	"context"
	"regexp"
	"slices"
	"testing"

	. "github.com/Will413028/hawkr/backend/internal/modules/prospect"
)

func TestStoredCodesMatchTheDatabaseChecks(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	for _, tt := range []struct {
		table, name string
		values      []string
	}{
		{"prospects", "prospects_status_check", stringsOf(ProspectStatusValues())},
		{"prospects", "prospects_vendor_type_check", stringsOf(VendorTypeValues())},
		{"prospects", "prospects_outreach_check", stringsOf(OutreachStatusValues())},
		{"prospect_contacts", "prospect_contacts_kind_check", stringsOf(ContactKindValues())},
	} {
		for _, v := range tt.values {
			if !regexp.MustCompile(`^[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)*$`).MatchString(v) {
				t.Fatalf("%s: %q is not UPPER_SNAKE", tt.name, v)
			}
		}
		var def string
		must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid=$1::regclass AND conname=$2", "prospect."+tt.table, tt.name).Scan(&def))
		var actual []string
		for _, m := range regexp.MustCompile(`'([^']+)'`).FindAllStringSubmatch(def, -1) {
			actual = append(actual, m[1])
		}
		slices.Sort(actual)
		values := slices.Clone(tt.values)
		slices.Sort(values)
		if !slices.Equal(actual, values) {
			t.Fatalf("%s: DB=%v Go=%v", tt.name, actual, values)
		}
	}
}

func stringsOf[T ~string](in []T) []string {
	out := make([]string, len(in))
	for i, v := range in {
		out[i] = string(v)
	}
	return out
}
