package app

import (
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
)

func accountSeedSQL(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("../../infra/seed-data/01-account.sql")
	if err != nil {
		t.Fatal(err)
	}
	var code []string
	for _, line := range strings.Split(string(b), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "--") {
			code = append(code, line)
		}
	}
	return strings.Join(code, "\n")
}

func seedTable(t *testing.T, sql, table string) [][]string {
	t.Helper()
	_, rest, ok := strings.Cut(sql, "INSERT INTO "+table+" ")
	if !ok {
		t.Fatalf("01-account.sql 找不到 INSERT INTO %s", table)
	}
	_, rest, ok = strings.Cut(rest, "VALUES")
	if !ok {
		t.Fatalf("01-account.sql 的 %s 沒有 VALUES", table)
	}
	values, _, _ := strings.Cut(rest, ";")
	var rows [][]string
	for _, m := range regexp.MustCompile(`(?m)^\s*\(([^\n]*)\)[,]?\s*$`).FindAllStringSubmatch(values, -1) {
		var cols []string
		for _, c := range strings.Split(m[1], ",") {
			cols = append(cols, strings.Trim(strings.TrimSpace(c), "'"))
		}
		rows = append(rows, cols)
	}
	if len(rows) == 0 {
		t.Fatalf("01-account.sql 的 %s 解析不到任何列", table)
	}
	return rows
}

func mustUUID(t *testing.T, s string) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(strings.Trim(s, "'"))
	if err != nil {
		t.Fatalf("不是 uuid：%q", s)
	}
	return id
}

func mustAccount(t *testing.T, s string) ids.AccountID {
	t.Helper()
	return ids.From[ids.AccountID](mustUUID(t, s))
}

func mustInt(t *testing.T, s string) int64 {
	t.Helper()
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		t.Fatalf("不是數字：%q", s)
	}
	return n
}

func TestDevSeedAccountIDsMatchTheAccountSeed(t *testing.T) {
	rows := seedTable(t, accountSeedSQL(t), "seed_accounts (id, email, seller_store_id)")
	var got []ids.AccountID
	roleStore := map[ids.AccountID]ids.StoreID{}
	for _, r := range rows {
		id := mustAccount(t, r[0])
		got = append(got, id)
		if r[2] != "NULL" {
			roleStore[id] = ids.From[ids.StoreID](mustUUID(t, r[2]))
		}
	}
	want := slices.Clone(devSeedAccountIDs)
	slices.SortFunc(got, ids.AccountID.Compare)
	slices.SortFunc(want, ids.AccountID.Compare)
	if !slices.Equal(got, want) {
		t.Errorf("01-account.sql 的種子帳號 %v 與 devSeedAccountIDs %v 不一致", got, want)
	}
	stores := map[ids.AccountID]ids.StoreID{}
	for _, st := range devSeedStores() {
		stores[st.AccountID] = st.StoreID
	}
	if len(stores) != len(roleStore) {
		t.Fatalf("01 授予 SELLER 的帳號 %v 與 devSeedStores 的店家 %v 不一致", roleStore, stores)
	}
	for account, store := range stores {
		if roleStore[account] != store {
			t.Errorf("帳號 %s：01 的 seller_store_id = %s，devSeedStores 的 store_id = %s", account, roleStore[account], store)
		}
	}
}

func TestEverySeedAccountHasExactlyOneBuyer(t *testing.T) {
	sql := accountSeedSQL(t)
	unclaimed := map[ids.AccountID]bool{}
	for _, r := range seedTable(t, sql, "seed_accounts (id, email, seller_store_id)") {
		unclaimed[mustAccount(t, r[0])] = true
	}
	buyers := map[ids.BuyerID]bool{}
	for _, r := range seedTable(t, sql, "seed_buyers (buyer_id, account_id, display_name, phone, gender, city)") {
		buyerID, accountID := ids.From[ids.BuyerID](mustUUID(t, r[0])), mustAccount(t, r[1])
		if buyers[buyerID] || !unclaimed[accountID] {
			t.Errorf("買家 %s 重複，或帳號 %s 不在種子帳號內、已經有買家", buyerID, accountID)
		}
		buyers[buyerID] = true
		delete(unclaimed, accountID)
	}
	if len(unclaimed) != 0 {
		t.Errorf("沒有買家的種子帳號：%v", unclaimed)
	}
}

func TestAccountSeedNeverDeletesAndCreatesNoLoginIdentities(t *testing.T) {
	sql := accountSeedSQL(t)
	if m := regexp.MustCompile(`(?i)\b(DELETE\s+FROM|TRUNCATE)`).FindString(sql); m != "" {
		t.Errorf("01-account.sql 不該刪除資料（%q）：種子是冪等 upsert", m)
	}
	if regexp.MustCompile(`(?i)INSERT\s+INTO\s+identity\.account_identities`).MatchString(sql) {
		t.Error("01-account.sql 不該插入 identity.account_identities")
	}
}

func TestAccountSeedAddressesMatchTheBuyerModule(t *testing.T) {
	sql := accountSeedSQL(t)
	n := regexp.MustCompile(`max_addresses CONSTANT INT := (\d+);`).FindStringSubmatch(sql)
	if len(n) != 2 || n[1] != strconv.Itoa(buyer.MaxAddresses) {
		t.Errorf("01-account.sql 的 max_addresses %v 與買家模組的 MaxAddresses %d 不一致", n, buyer.MaxAddresses)
	}
	buyers := map[ids.BuyerID]bool{}
	for _, r := range seedTable(t, sql, "seed_buyers (buyer_id, account_id, display_name, phone, gender, city)") {
		buyers[ids.From[ids.BuyerID](mustUUID(t, r[0]))] = true
	}
	defaults := map[ids.BuyerID]int{}
	for _, r := range seedTable(t, sql, "seed_addresses (address_id, buyer_id, receiver_name, receiver_phone, region_code, postal_code, administrative_area, locality, address_line1, is_default)") {
		serial, ok := strings.CutPrefix(r[0], "019a0000-0000-7000-8000-")
		if _, err := uuid.Parse(r[0]); err != nil || !ok {
			t.Errorf("種子地址 %s 不是固定前綴的 UUIDv7", r[0])
		}
		buyer := ids.From[ids.BuyerID](mustUUID(t, r[1]))
		buyerSerial, fixed := strings.CutPrefix(buyer.String(), "019a0000-0000-7000-8000-")
		if !fixed {
			t.Errorf("種子買家 %s 不是固定前綴的 UUIDv7", buyer)
		}
		id, buyerNumber := mustInt(t, strings.TrimLeft(serial, "0")), mustInt(t, strings.TrimLeft(buyerSerial, "0"))
		if !buyers[buyer] || id/100 != buyerNumber {
			t.Errorf("種子地址 %d 的買家 %s 不在種子買家內或不符 address_id = buyer_id * 100 + 序號", id, buyer)
		}
		if suffix := id % 100; suffix < 1 || suffix > 99 {
			t.Errorf("種子地址 %d 的序號 %d 不在 1..99", id, suffix)
		}
		normalized, err := postaladdr.Normalize(postaladdr.Address{RegionCode: r[4], PostalCode: r[5], AdministrativeArea: r[6], Locality: r[7], Lines: []string{r[8]}}, postaladdr.ForShipping(), "address")
		if err != nil || normalized.PostalCode != r[5] {
			t.Errorf("種子地址 %d 不是 postaladdr 正規化後的值：%+v %v", id, normalized, err)
		}
		if r[9] == "true" {
			defaults[buyer]++
		}
	}
	for buyer, n := range defaults {
		if n > 1 {
			t.Errorf("種子買家 %s 有 %d 個預設地址，每個買家最多一個", buyer, n)
		}
	}
}
