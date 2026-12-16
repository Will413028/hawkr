package delegation

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestOnlyFinishWritesEndedAt(t *testing.T) {
	files, err := filepath.Glob("db/queries/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("找不到查詢檔：%v", err)
	}
	finishWrites := false
	assign := regexp.MustCompile(`(?m)^\s*(SET\s+)?ended_at\s*=`)
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, block := range strings.Split(string(raw), "-- name: ")[1:] {
			name, body, _ := strings.Cut(block, " ")
			if name == "FinishDelegationSessions" && assign.MatchString(body) {
				finishWrites = true
			}
			if assign.MatchString(body) && name != "FinishDelegationSessions" {
				t.Errorf("%s 的 %s 寫了 ended_at：結束只能經 FinishDelegationSessions（單一轉移點，結束摘要才恰好一則）", f, name)
			}
		}
	}
	if !finishWrites {
		t.Error("FinishDelegationSessions 沒有寫 ended_at，守門失效")
	}
}
