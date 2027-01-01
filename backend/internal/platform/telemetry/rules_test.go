package telemetry_test

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/Will413028/hawkr/backend/internal/platform/telemetry"
)

type ruleFile struct {
	Groups []struct {
		Rules []struct {
			UID  string `yaml:"uid"`
			Data []struct {
				DatasourceUID string `yaml:"datasourceUid"`
				Model         struct {
					Expr string `yaml:"expr"`
				} `yaml:"model"`
			} `yaml:"data"`
		} `yaml:"rules"`
	} `yaml:"groups"`
}

func ruleExpressions(t *testing.T) map[string]string {
	t.Helper()
	raw, err := os.ReadFile("../../../deploy/grafana/hawkr-rules.yml")
	if err != nil {
		t.Fatal(err)
	}
	var f ruleFile
	if err := yaml.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, g := range f.Groups {
		for _, r := range g.Rules {
			if _, dup := out[r.UID]; dup {
				t.Errorf("uid %s 重複", r.UID)
			}
			for _, d := range r.Data {
				if d.DatasourceUID == "prometheus" {
					out[r.UID] = d.Model.Expr
				}
			}
			if out[r.UID] == "" {
				t.Errorf("%s 沒有 prometheus 查詢", r.UID)
			}
		}
	}
	if len(out) == 0 {
		t.Fatal("沒有任何告警規則")
	}
	return out
}

func prometheusNames(m telemetry.Metric) []string {
	name := strings.ReplaceAll(m.Name, ".", "_")
	if m.Unit == "s" {
		name += "_seconds"
	}
	if m.Counter {
		return []string{name + "_total"}
	}
	if m.Histogram {
		return []string{name + "_bucket", name + "_count", name + "_sum"}
	}
	return []string{name}
}

var (
	notMetricNames = regexp.MustCompile(`\{[^}]*\}|\[[^\]]*\]|[A-Za-z_]\w*\s*\(|\b(and|or|unless)\b|\b\d[\w.]*`)
	groupingClause = regexp.MustCompile(`\b(by|without|on|ignoring)\s*\([^)]*\)`)
	identifier     = regexp.MustCompile(`[A-Za-z_:][\w:]*`)
)

func TestAlertRulesOnlyUseRegisteredMetrics(t *testing.T) {
	var known []string
	for _, m := range telemetry.Metrics() {
		known = append(known, prometheusNames(m)...)
	}
	for uid, expr := range ruleExpressions(t) {
		names := identifier.FindAllString(notMetricNames.ReplaceAllString(groupingClause.ReplaceAllString(expr, " "), " "), -1)
		if len(names) == 0 {
			t.Errorf("%s 沒有引用任何指標：%s", uid, expr)
		}
		for _, n := range names {
			if !slices.Contains(known, n) {
				t.Errorf("%s 引用了沒有註冊的指標 %s", uid, n)
			}
		}
	}
}

func TestBurnRateRulesShareOneObjective(t *testing.T) {
	objective := regexp.MustCompile(`\(1 - (0\.\d+)\)`)
	found := map[string]int{}
	for uid, expr := range ruleExpressions(t) {
		for prefix, want := range map[string]string{"hawkr-availability-": "0.995", "hawkr-latency-": "0.95"} {
			if !strings.HasPrefix(uid, prefix) {
				continue
			}
			found[prefix]++
			matches := objective.FindAllStringSubmatch(expr, -1)
			if len(matches) != 2 {
				t.Errorf("%s 的長短兩個視窗都要由 SLO 算門檻：%s", uid, expr)
			}
			for _, m := range matches {
				if m[1] != want {
					t.Errorf("%s 的 SLO 是 %s，預期 %s", uid, m[1], want)
				}
			}
		}
	}
	if found["hawkr-availability-"] != 3 || found["hawkr-latency-"] != 2 {
		t.Errorf("燒率規則數 %v，預期可用性 3 條、延遲 2 條", found)
	}
}

func TestAlertRulesSelectTheProcessThatSendsTheMetric(t *testing.T) {
	for uid, expr := range ruleExpressions(t) {
		job := `job="hawkr/hawkr-serve"`
		if strings.Contains(expr, "hawkr_jobs_") {
			job = `job="hawkr/hawkr-worker"`
		}
		selectors := regexp.MustCompile(`\{[^}]*\}`).FindAllString(expr, -1)
		if len(selectors) == 0 {
			t.Errorf("%s 沒有選擇器", uid)
		}
		for _, s := range selectors {
			if !strings.Contains(s, job) {
				t.Errorf("%s 的選擇器 %s 要含 %s", uid, s, job)
			}
		}
	}
}
