package retention

import (
	"os"
	"regexp"
	"slices"
	"testing"
)

func unregistered(schema string, covered map[string]string) []string {
	var out []string
	for _, m := range regexp.MustCompile(`CREATE TABLE assistant\.(\w+)`).FindAllStringSubmatch(schema, -1) {
		if _, ok := covered[m[1]]; !ok {
			out = append(out, m[1])
		}
	}
	return out
}

func TestEveryTableIsDeletedOrExempted(t *testing.T) {
	b, err := os.ReadFile("../../db/schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	if got := unregistered(string(b), map[string]string{}); len(got) < 4 {
		t.Fatalf("解析不到表：%v", got)
	}
	if m := unregistered(string(b), Covered()); len(m) > 0 {
		t.Fatalf("這些表沒有出現在 retention 的清單（登記步驟，或在 exempt 寫理由）：%v", m)
	}
}

func TestGuardCatchesAnUnregisteredTable(t *testing.T) {
	got := unregistered("CREATE TABLE assistant.sessions (\n);\nCREATE TABLE assistant.brand_new (\n);\n", Covered())
	if !slices.Equal(got, []string{"brand_new"}) {
		t.Fatalf("unregistered = %v，要剛好是 brand_new", got)
	}
}
