package arch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckUnusedEdgesFlagsIdleEdges(t *testing.T) {
	deps := map[string][]string{"a": {"b", "c", "d"}}
	got := CheckUnusedEdges(deps, map[string]map[string]bool{"a": {"b": true}}, map[string]map[string]bool{"a": {"c": true}})
	if len(got) != 1 || !strings.Contains(got[0], "a → d ") {
		t.Errorf("problems = %q", got)
	}
}

func TestPublishedViewRefsReadsOnlyQueriesOutsideMigrations(t *testing.T) {
	root := t.TempDir()
	write := func(path, body string) {
		full := filepath.Join(root, "internal", "modules", path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("alpha/db/queries/a.sql", "-- beta.pub_x in a comment\nSELECT 1 FROM\ngamma.pub_y;")
	write("alpha/db/migrations/1.sql", "SELECT 1 FROM delta.pub_z;")
	write("beta/db/queries/b.sql", "SELECT 1;")
	write("gamma/db/queries/c.sql", "SELECT 1;")
	write("delta/db/queries/d.sql", "SELECT 1;")
	got, err := PublishedViewRefs(root, []string{"alpha", "beta", "gamma", "delta"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(got["alpha"]) != 1 || !got["alpha"]["gamma"] {
		t.Errorf("refs = %v", got)
	}
}
