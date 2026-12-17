package arch

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/money"
)

var currencyCheck = regexp.MustCompile(`CHECK \(currency IN \(([^)]*)\)\)`)

func TestCurrencyChecksListExactlyThePlatformCurrencyTable(t *testing.T) {
	root := moduleRoot(t)
	schemas, err := filepath.Glob(filepath.Join(root, "internal", "modules", "*", "db", "schema.sql"))
	if err != nil {
		t.Fatal(err)
	}
	want := money.Codes()
	found := 0
	for _, path := range schemas {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range currencyCheck.FindAllStringSubmatch(string(data), -1) {
			var got []string
			for _, item := range strings.Split(m[1], ",") {
				got = append(got, strings.Trim(strings.TrimSpace(item), "'"))
			}
			slices.Sort(got)
			if !slices.Equal(got, want) {
				t.Errorf("%s 的幣別 CHECK 是 %v，平台幣別表是 %v", path, got, want)
			}
			found++
		}
	}
	if found != 9 {
		t.Fatalf("只找到 %d 個幣別 CHECK，預期 seller 的 stores、catalog 的 products、product_skus、product_collections 與 coupon 的 coupon_campaigns、procurement 的 request_revisions、rfq_publication_approvals、seller_response_versions、buyer_quote_acceptances 都有", found)
	}
}
