package arch

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/Will413028/hawkr/backend/internal/platform/logging"
)

func TestLogCallsUseEventNamesAndTheLogger(t *testing.T) {
	found, err := TreeLogViolations(moduleRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(found) > 0 {
		t.Fatalf("log rules in docs/modules/observability.md:\n%s", strings.Join(found, "\n"))
	}
}

func TestFileLogViolationsFlagsFreeTextAndConsoleOutput(t *testing.T) {
	cases := []struct {
		name, path, src string
		want            int
	}{
		{"event names", "internal/x/x.go", `package x
func f() { s.d.Logger.ErrorContext(ctx, "payment.webhook_failed"); log.Info("a.b_c"); http.Error(w, "nope", 500); t.Error("free text") }`, 0},
		{"free text", "internal/x/x.go", `package x
func f() { s.d.Logger.ErrorContext(ctx, "it failed"); h.log.Warn("single"); s.log().Info("Bad.Name") }`, 3},
		{"console", "internal/x/x.go", `package x
func f() { fmt.Println("x"); fmt.Fprintln(os.Stderr, "x"); println("x") }`, 3},
		{"default logger", "internal/x/x.go", `package x
func f() { l := slog.Default(); slog.SetDefault(l) }`, 2},
		{"default logger in a tool", "cmd/tool/main.go", `package main
func main() { _ = slog.Default() }`, 1},
		{"default set at the entry", "internal/app/app.go", `package app
func f() { slog.SetDefault(l) }`, 0},
		{"tool output", "cmd/tool/main.go", `package main
func main() { fmt.Println("x") }`, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			found, err := FileLogViolations(c.path, []byte(c.src))
			if err != nil {
				t.Fatal(err)
			}
			if len(found) != c.want {
				t.Fatalf("found %d, want %d: %v", len(found), c.want, found)
			}
		})
	}
}

func TestLintForbiddenKeysMatchTheRuntimeMask(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(moduleRoot(t), ".golangci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Linters struct {
			Enable   []string `yaml:"enable"`
			Settings struct {
				Sloglint struct {
					ForbiddenKeys []string `yaml:"forbidden-keys"`
				} `yaml:"sloglint"`
			} `yaml:"settings"`
		} `yaml:"linters"`
	}
	if err := yaml.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(config.Linters.Enable, "sloglint") {
		t.Fatal("sloglint is not enabled")
	}
	lint, runtime := slices.Sorted(slices.Values(config.Linters.Settings.Sloglint.ForbiddenKeys)), slices.Sorted(slices.Values(logging.ForbiddenKeys()))
	if !slices.Equal(lint, runtime) {
		t.Fatalf(".golangci.yml forbids %v, the handler masks %v", lint, runtime)
	}
}
