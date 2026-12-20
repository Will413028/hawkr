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

var settlementCurrencyCheck = regexp.MustCompile(`settlement_currency IN \(([^)]*)\)`)

func parseCurrencyList(list string) []string {
	var got []string
	for _, item := range strings.Split(list, ",") {
		got = append(got, strings.Trim(strings.TrimSpace(item), "'"))
	}
	slices.Sort(got)
	return got
}

func TestCurrencyChecksListExactlyThePlatformCurrencyTable(t *testing.T) {
	root := moduleRoot(t)
	schemas, err := filepath.Glob(filepath.Join(root, "internal", "modules", "*", "db", "schema.sql"))
	if err != nil {
		t.Fatal(err)
	}
	want := money.Codes()
	wantBooking := money.BookingCodes()
	found := 0
	foundSettlement := 0
	for _, path := range schemas {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range currencyCheck.FindAllStringSubmatch(string(data), -1) {
			got := parseCurrencyList(m[1])
			if !slices.Equal(got, want) {
				t.Errorf("%s 的幣別 CHECK 是 %v，平台幣別表是 %v", path, got, want)
			}
			found++
		}
		for _, m := range settlementCurrencyCheck.FindAllStringSubmatch(string(data), -1) {
			got := parseCurrencyList(m[1])
			if !slices.Equal(got, wantBooking) {
				t.Errorf("%s 的入帳幣別 CHECK 是 %v，記帳幣別表是 %v", path, got, wantBooking)
			}
			foundSettlement++
		}
	}
	if found != 14 {
		t.Fatalf("只找到 %d 個幣別 CHECK，預期 seller 的 stores、shipping_rates、catalog 的 products、product_skus、product_collections 與 coupon 的 coupon_campaigns、payment 的 payments、procurement 的 request_revisions、rfq_publication_approvals、seller_response_versions、buyer_quote_acceptances、review 的 reviews、crm 的 customers、ordering 的 orders 都有", found)
	}
	if foundSettlement != 1 {
		t.Fatalf("入帳幣別 CHECK 找到 %d 個，預期 payment 的 payments 有 1 個", foundSettlement)
	}
}

func TestLegacyPaymentServerExistsOnlyWhileThePlatformHasOneCurrency(t *testing.T) {
	dir := filepath.Join(moduleRoot(t), "internal", "legacy", "paymentserver")
	info, err := os.Stat(dir)
	if os.IsNotExist(err) {
		return
	}
	if err != nil || !info.IsDir() {
		t.Fatalf("stat %s: %v", dir, err)
	}
	if codes := money.Codes(); len(codes) != 1 {
		t.Fatalf("legacy paymentserver 的金額介面只能表示一種整數幣別，幣別表現在有 %v；加第二個幣別之前要先刪除 %s", codes, dir)
	}
}
