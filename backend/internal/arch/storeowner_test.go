package arch

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestNoQueryReassignsAStoreOwner(t *testing.T) {
	files, err := filepath.Glob("../modules/*/db/queries/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	updates := 0
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		updates += strings.Count(string(raw), "UPDATE seller.stores")
		for _, query := range strings.Split(string(raw), "-- name: ") {
			name, _, _ := strings.Cut(query, " ")
			_, body, _ := strings.Cut(query, "\n")
			if ReassignsStoreOwner(body) {
				t.Errorf("%s：查詢 %s 改了 seller.stores.account_id，payment.accounts.owner_account_id 會過期", file, name)
			}
		}
	}
	if updates == 0 {
		t.Fatal("沒有掃到任何更新 seller.stores 的查詢")
	}
}

func TestNoGoStatementReassignsAStoreOwner(t *testing.T) {
	updates := 0
	err := filepath.WalkDir("..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			sql, err := strconv.Unquote(lit.Value)
			if err != nil {
				t.Errorf("%s：%v", path, err)
				return true
			}
			if storesWrite.MatchString(sql) {
				updates++
			}
			if ReassignsStoreOwner(sql) {
				t.Errorf("%s：SQL 改了 seller.stores.account_id，payment.accounts.owner_account_id 會過期", path)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if updates == 0 {
		t.Fatal("沒有掃到任何更新 seller.stores 的 Go 字串")
	}
}

func TestReassignsStoreOwnerFlagsOnlyAssignments(t *testing.T) {
	for name, tc := range map[string]struct {
		sql  string
		want bool
	}{
		"直接指定":                {"UPDATE seller.stores SET account_id = $2 WHERE store_id = $1;", true},
		"後面的欄位":               {"update seller.stores AS s\nset store_name = $2, account_id=$3\nwhere s.store_id = $1", true},
		"子查詢之後":               {"UPDATE seller.stores SET store_name = (SELECT n FROM t WHERE t.id = 1), account_id = $1", true},
		"欄位清單":                {"UPDATE seller.stores SET (store_name, account_id) = ($1, $2) WHERE store_id = $3", true},
		"upsert":              {"INSERT INTO seller.stores (store_id, account_id) VALUES ($1, $2) ON CONFLICT (store_id) DO UPDATE SET account_id = EXCLUDED.account_id", true},
		"IS DISTINCT FROM 之後": {"UPDATE seller.stores SET public_updated_at = CASE WHEN logo_key IS DISTINCT FROM $2 THEN $3 ELSE public_updated_at END, account_id = $4 WHERE store_id = $1", true},
		"FROM 之後的條件":          {"UPDATE seller.stores AS s SET updated_at = $1 FROM t WHERE s.store_id = t.id AND t.a = 1, account_id = $2", false},
		"WHERE 用帳號":           {"UPDATE seller.stores SET updated_at = $1 WHERE account_id = $2;", false},
		"值讀帳號":                {"UPDATE seller.stores SET updated_by = account_id WHERE store_id = $1", false},
		"別的表":                 {"UPDATE seller.kyc_applications SET account_id = $1 WHERE store_id = $2", false},
		"新增店家":                {"INSERT INTO seller.stores (store_id, account_id) VALUES ($1, $2)", false},
		"註解裡":                 {"UPDATE seller.stores SET updated_at = $1 -- , account_id = $2\nWHERE store_id = $3", false},
		"下一個陳述式不屬於這個":         {"UPDATE seller.stores SET updated_at = $1; UPDATE seller.kyc_applications SET account_id = $2", false},
	} {
		if got := ReassignsStoreOwner(tc.sql); got != tc.want {
			t.Errorf("%s: got %v want %v", name, got, tc.want)
		}
	}
}
