package seller

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestEveryStoresUpdateSetsUpdatedAtExceptTheFirstExposedStamp(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("db", "queries", "*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("找不到 queries：%v", err)
	}
	update := regexp.MustCompile(`(?is)\bupdate\s+(only\s+)?seller\.stores\b[^;]*;`)
	updatedAtAssign := regexp.MustCompile(`(?i)(^|[\s,])updated_at\s*=`)
	setClause := regexp.MustCompile(`(?is)\bset\b(.*?)(?:\bwhere\b|\bfrom\b|\breturning\b|;)`)
	setsUpdatedAt := func(stmt []byte) bool {
		m := setClause.FindSubmatch(stmt)
		return len(m) > 1 && updatedAtAssign.Match(m[1])
	}
	publicAssign := regexp.MustCompile(`(?i)(^|[\s,])(store_name|description|region_code|administrative_area|locality|prize|website_url|logo_key|cover_key)\s*=`)
	publicUpdatedAtAssign := regexp.MustCompile(`(?i)(^|[\s,])public_updated_at\s*=`)
	setsPublicColumn := func(stmt []byte) bool {
		m := setClause.FindSubmatch(stmt)
		return len(m) > 1 && publicAssign.Match(m[1])
	}
	setsPublicUpdatedAt := func(stmt []byte) bool { return publicUpdatedAtAssign.Match(stmt) }
	name := regexp.MustCompile(`(?m)^-- name: (\w+)`)
	seen := 0
	for _, f := range files {
		body, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, loc := range update.FindAllIndex(body, -1) {
			seen++
			names := name.FindAllStringSubmatch(string(body[:loc[0]]), -1)
			if len(names) == 0 {
				t.Fatalf("%s：UPDATE 不在任何 query 裡", f)
			}
			query := names[len(names)-1][1]
			if strings.HasPrefix(query, "StampFirstExposed") {
				continue
			}
			if !setsUpdatedAt(body[loc[0]:loc[1]]) {
				t.Errorf("%s 的 %s 更新了 seller.stores 卻沒有寫 updated_at", f, query)
			}
			if query != "RetireStores" && query != "PurgeStores" && setsPublicColumn(body[loc[0]:loc[1]]) && !setsPublicUpdatedAt(body[loc[0]:loc[1]]) {
				t.Errorf("%s 的 %s 改了公開欄位卻沒有維護 public_updated_at", f, query)
			}
		}
	}
	if seen == 0 {
		t.Error("找不到任何 UPDATE seller.stores：檢查可能指向了錯的目錄")
	}
}
