package arch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestAdvisoryLockKeySQLGolden(t *testing.T) {
	var files []string
	for _, pattern := range []string{"../modules/*/db/queries/*.sql", "../platform/*/db/queries/*.sql", "../platform/idempotency/*.go"} {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, matches...)
	}
	got := map[string][]string{}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.Lines(string(src)) {
			if strings.Contains(line, "hashtextextended(") {
				name := filepath.ToSlash(strings.TrimPrefix(file, ".."+string(filepath.Separator)))
				got[name] = append(got[name], strings.TrimSpace(line))
			}
		}
	}
	goldentest.Check(t, "advisory_lock_keys.golden.json", got)
}
