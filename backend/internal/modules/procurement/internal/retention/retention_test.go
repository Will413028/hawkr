package retention

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

var (
	createTable = regexp.MustCompile(`(?s)CREATE TABLE procurement\.(\w+) \((.*?)\n\);`)
	sqlComment  = regexp.MustCompile(`--[^\n]*`)
)

func buyerIDTables(schema string) []string {
	schema = sqlComment.ReplaceAllString(schema, "")
	var out []string
	for _, m := range createTable.FindAllStringSubmatch(schema, -1) {
		for _, line := range strings.Split(m[2], "\n") {
			if f := strings.Fields(line); len(f) > 0 && f[0] == "buyer_id" {
				out = append(out, m[1])
				break
			}
		}
	}
	return out
}

func missing(schema string, covered map[string]string) []string {
	var out []string
	for _, tbl := range buyerIDTables(schema) {
		if _, ok := covered[tbl]; !ok {
			out = append(out, tbl)
		}
	}
	return out
}

func TestRetentionCoversEveryBuyerIdTable(t *testing.T) {
	b, err := os.ReadFile("../../db/schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	if len(buyerIDTables(string(b))) < 5 {
		t.Fatalf("解析不到含 buyer_id 的表：%v", buyerIDTables(string(b)))
	}
	if m := missing(string(b), Covered()); len(m) > 0 {
		t.Fatalf("這些含 buyer_id 的表沒有出現在 retention 的清單（登記步驟，或在 exempt 寫理由）：%v", m)
	}
}

func TestRetentionGuardCatchesAnUnregisteredBuyerIdTable(t *testing.T) {
	schema := "CREATE TABLE procurement.conversations (\n    id UUID,\n    buyer_id BIGINT NOT NULL\n);\n" +
		"CREATE TABLE procurement.brand_new (\n    id UUID,\n    buyer_id BIGINT -- 註解\n);\n" +
		"CREATE TABLE procurement.other (\n    id UUID,\n    note TEXT\n);\n"
	got := missing(schema, Covered())
	if len(got) != 1 || got[0] != "brand_new" {
		t.Fatalf("missing = %v，要剛好是 brand_new", got)
	}
}

func TestExemptionsStateAReason(t *testing.T) {
	for tbl, why := range exempt {
		if strings.TrimSpace(why) == "" {
			t.Errorf("%s 的豁免沒有理由", tbl)
		}
	}
}

func TestRunsAreDeletedBeforeEveryOtherStep(t *testing.T) {
	if len(steps) == 0 || len(steps[0].tables) != 1 || steps[0].tables[0] != "agent_runs" {
		t.Fatalf("第一個步驟要是 agent_runs，實際是 %q", steps[0].name)
	}
}

func TestEraseJobOutlastsTheHideItRunsFirst(t *testing.T) {
	erase, hide := (&eraseBuyerWorker{}).Timeout(nil), (&hideBuyerWorker{}).Timeout(nil)
	if erase <= hide {
		t.Fatalf("清除工作的時限 %v 要比它先做的下架 %v 長", erase, hide)
	}
}
