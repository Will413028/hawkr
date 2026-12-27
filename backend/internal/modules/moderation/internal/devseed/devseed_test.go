package devseed

import (
	"os"
	"regexp"
	"slices"
	"testing"
)

func TestEveryModerationTableHasASeedDecision(t *testing.T) {
	kept := []string{"cases", "reports", "report_submissions", "submission_evidence", "report_requests", "reporter_daily_counts"}
	schema, err := os.ReadFile("../../db/schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for _, m := range regexp.MustCompile(`(?m)^CREATE TABLE moderation\.(\w+)`).FindAllStringSubmatch(string(schema), -1) {
		tables = append(tables, m[1])
	}
	if len(tables) < 32 {
		t.Fatalf("只解析出 %d 張表，schema.sql 的格式變了？", len(tables))
	}
	cleared := map[string]bool{}
	for _, stmt := range clearSQL {
		m := regexp.MustCompile(`^DELETE FROM moderation\.(\w+) WHERE `).FindStringSubmatch(stmt)
		if m == nil {
			t.Fatalf("clearSQL 的語句不是對 moderation 表的 DELETE：%s", stmt)
		}
		cleared[m[1]] = true
	}
	for _, name := range tables {
		switch {
		case cleared[name] && slices.Contains(kept, name):
			t.Errorf("moderation.%s 同時在清除與保留的清單", name)
		case !cleared[name] && !slices.Contains(kept, name):
			t.Errorf("moderation.%s 沒有種子的處理方式：只因使用而存在的店家子列加進 clearSQL，其餘加進這個測試的 kept", name)
		}
	}
	for name := range cleared {
		if !slices.Contains(tables, name) {
			t.Errorf("clearSQL 清的 moderation.%s 不在 schema.sql", name)
		}
	}
}
