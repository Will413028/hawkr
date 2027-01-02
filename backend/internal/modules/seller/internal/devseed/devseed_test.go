package devseed

import (
	"context"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestEverySellerTableHasASeedDecision(t *testing.T) {
	kept := []string{"stores", "store_closures", "evidence_snapshots"}
	schema, err := os.ReadFile("../../db/schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for _, m := range regexp.MustCompile(`(?m)^CREATE TABLE seller\.(\w+)`).FindAllStringSubmatch(string(schema), -1) {
		tables = append(tables, m[1])
	}
	if len(tables) < 16 {
		t.Fatalf("只解析出 %d 張表，schema.sql 的格式變了？", len(tables))
	}
	cleared := map[string]bool{}
	for _, stmt := range slices.Concat(clearChildrenSQL, clearMeasureRestrictionsSQL) {
		m := regexp.MustCompile(`^DELETE FROM seller\.(\w+) WHERE `).FindStringSubmatch(stmt)
		if m == nil {
			t.Fatalf("clearChildrenSQL 的語句不是對 seller 表的 DELETE：%s", stmt)
		}
		cleared[m[1]] = true
	}
	for _, name := range tables {
		switch {
		case cleared[name] && slices.Contains(kept, name):
			t.Errorf("seller.%s 同時在清除與保留的清單", name)
		case !cleared[name] && !slices.Contains(kept, name):
			t.Errorf("seller.%s 沒有種子的處理方式：只因使用而存在的店家子列加進 clearChildrenSQL，其餘加進這個測試的 kept", name)
		}
	}
	for name := range cleared {
		if !slices.Contains(tables, name) {
			t.Errorf("clearChildrenSQL 清的 seller.%s 不在 schema.sql", name)
		}
	}
}

func TestDevSeedHasNoMeasureSQLOfItsOwn(t *testing.T) {
	src, err := os.ReadFile("devseed.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, banned := range []string{"m.kind", "kind = 'SUSPENSION'", "m.status = 'ENFORCED'", "created_at <= $", "starts_at <= $"} {
		if strings.Contains(string(src), banned) {
			t.Errorf("devseed.go 不得有自己的措施 SQL：%q", banned)
		}
	}
	if !strings.Contains(string(src), "stint.EffectiveMany") {
		t.Error("種子檢查要用 stint.EffectiveMany 判斷生效中的措施")
	}
}

func TestCheckRefusesAStoreOwnerOutsideTheSeedAccounts(t *testing.T) {
	st := Store{StoreID: idfixture.Store(1009), StoreCode: 9, AccountID: idfixture.Account(9), Name: "n", Address: postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050"}, LogoKey: "k", LogoAssetID: ids.MustParse[ids.AssetID]("0192a000-0000-7000-8000-00000000000a")}
	err := check(context.Background(), nil, []Store{st}, []ids.AccountID{idfixture.Account(4), idfixture.Account(2001)}, time.Now(), Sanctions{})
	if err == nil || !strings.Contains(err.Error(), "不在種子帳號清單內") {
		t.Fatalf("擁有者不在種子帳號清單內時應該回錯誤，got %v", err)
	}
}
