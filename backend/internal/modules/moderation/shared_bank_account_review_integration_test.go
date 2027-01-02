//go:build integration

package moderation

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

const sharedBankKind = "SHARED_BANK_ACCOUNT"

func (f *fixture) sharedBankItems(t *testing.T) []reviewRow {
	t.Helper()
	return f.sharedBankRows(t, f.now)
}

func reviewQueueQuery(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../reviewqueue/db/queries/items.sql")
	must(t, err)
	query := string(raw)
	for from, to := range map[string]string{
		"sqlc.arg(now)": "$1", "sqlc.arg(kinds)": "$2", "sqlc.arg(lim)": "1000",
		"sqlc.narg(after_id)": "NULL", "sqlc.narg(after_due)": "NULL", "sqlc.narg(after_start)": "NULL", "sqlc.narg(after_kind)": "NULL",
	} {
		query = strings.ReplaceAll(query, from, to)
	}
	return query
}

func (f *fixture) sharedBankRows(t *testing.T, at time.Time) []reviewRow {
	t.Helper()
	ctx := context.Background()
	items, err := f.db.Conn(ctx).Query(ctx, reviewQueueQuery(t), at, []string{sharedBankKind})
	must(t, err)
	var out []reviewRow
	queued := []string{}
	for items.Next() {
		var r reviewRow
		var orderNo *string
		must(t, items.Scan(&r.Kind, &r.ItemID, &r.CaseID, &r.InquiryID, &r.AuthorityOrderID, &r.Position, &r.AccountID,
			&r.MeasureID, &r.RequestID, &r.KYCID, &r.MatchReviewID, &orderNo, &r.StoreID, &r.StoreName, &r.Start, &r.Due))
		out = append(out, r)
		queued = append(queued, r.ItemID)
	}
	must(t, items.Err())
	rows, err := f.db.Conn(ctx).Query(ctx, "SELECT id FROM moderation.measures")
	must(t, err)
	measureIDs, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	must(t, err)
	pending := []string{}
	for _, id := range measureIDs {
		accounts, err := store.New(f.db.Conn(ctx)).SharedBankAccountPendingAccounts(ctx, store.SharedBankAccountPendingAccountsParams{At: at, MeasureID: id})
		must(t, err)
		for _, accountID := range accounts {
			pending = append(pending, id.String()+"/"+accountID.String())
		}
	}
	slices.Sort(queued)
	slices.Sort(pending)
	if !slices.Equal(queued, pending) {
		t.Errorf("待辦與措施詳情的成員不一致：待辦 %v，措施詳情 %v", queued, pending)
	}
	slices.SortFunc(out, func(a, b reviewRow) int { return strings.Compare(a.ItemID, b.ItemID) })
	return out
}

func (f *fixture) sanctionedThenShared(t *testing.T) (m Measure, accountO ids.AccountID, sO seller.Store) {
	t.Helper()
	_, sS := f.approvedWithFingerprints(t, fpShared)
	f.tick(time.Hour)
	m = f.terminate(t, sS.StoreID, seller.GroundFraud)
	f.tick(time.Hour)
	accountO, sO = f.approvedWithFingerprints(t, fpShared)
	return m, accountO, sO
}

func TestSharedBankAccountIsQueuedForAFingerprintSyncedAfterTheSanction(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	f.buildModules(t, rotatedMAC(t))
	m, accountO, sO := f.sanctionedThenShared(t)
	f.approvedWithFingerprints(t, fpOther)
	if n := f.fingerprintRows(t, sO.StoreID); n != 2 {
		t.Fatalf("前提：一個 fingerprint 兩把金鑰兩列：%d", n)
	}
	items := f.sharedBankItems(t)
	if len(items) != 1 {
		t.Fatalf("只有共用 fingerprint 的 O 產生一筆，N 的 fingerprint 不同：%+v", items)
	}
	got, start := items[0], f.firstFingerprintAt(t, sO.StoreID)
	if got.ItemID != m.ID.String()+"/"+accountO.String() || got.MeasureID == nil || *got.MeasureID != m.ID || got.AccountID == nil || *got.AccountID != accountO ||
		got.StoreID == nil || *got.StoreID != sO.StoreID || got.StoreName != nil || got.Start == nil || !got.Start.Equal(start) || got.Due == nil || !got.Due.Equal(start.Add(168*time.Hour)) {
		t.Fatalf("列：%+v 預期店家 %s 開始 %s", got, sO.StoreID, start)
	}
	f.tick(time.Hour)
	snap := enabledSnapshot
	snap.BankFingerprints = []string{fpShared}
	f.setPayment(t, sO.StoreID, snap)
	if again := f.sharedBankItems(t); len(again) != 1 || again[0].ItemID != got.ItemID || !again[0].Start.Equal(start) {
		t.Fatalf("重複同步：%+v", again)
	}
}

func TestSharedBankAccountExistingBeforeTheSanctionIsNotQueued(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	_, sS := f.approvedWithFingerprints(t, fpShared)
	f.tick(time.Hour)
	accountO, _ := f.approvedWithFingerprints(t, fpShared)
	f.tick(time.Hour)
	m := f.terminate(t, sS.StoreID, seller.GroundFraud)
	f.tick(time.Hour)
	if items := f.sharedBankItems(t); len(items) != 0 {
		t.Fatalf("處分建立前就有的 fingerprint：%+v", items)
	}
	linked := f.measureOf(t, m.ID).LinkedAccounts
	if len(linked) != 1 || linked[0].AccountID != accountO || linked[0].SharedBankAccountPending || linked[0].ReviewedAt != nil {
		t.Fatalf("關聯帳號仍列出，但不在待辦：%+v", linked)
	}
}

func TestSharedBankAccountLeavesTheQueueOnlyWhenMarkedReviewedOrNoLongerApplicable(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	m, accountO, _ := f.sanctionedThenShared(t)
	accountN, _ := f.approvedWithFingerprints(t, fpOther)
	if items := f.sharedBankItems(t); len(items) != 1 {
		t.Fatalf("前提：待辦一筆：%+v", items)
	}
	if l := f.measureOf(t, m.ID).LinkedAccounts; len(l) != 1 || !l[0].SharedBankAccountPending || l[0].ReviewedAt != nil {
		t.Fatalf("關聯帳號列要帶在待辦：%+v", l)
	}
	for name, in := range map[string]MarkLinkedAccountReviewedInput{
		"帳號沒有命中":   {Action: "test", MeasureID: m.ID, AccountID: accountN, AdminID: idfixture.Admin(9)},
		"措施不存在":    {Action: "test", MeasureID: ids.New[ids.MeasureID](uuid.NewV7), AccountID: accountO, AdminID: idfixture.Admin(9)},
		"被處分的帳號本身": {Action: "test", MeasureID: m.ID, AccountID: m.AccountID, AdminID: idfixture.Admin(9)},
	} {
		if err := f.module.MarkLinkedAccountReviewed(ctx, in); apperr.KindOf(err) != apperr.KindNotFound {
			t.Errorf("%s：%v", name, err)
		}
	}
	if n := f.countRows(t, "SELECT count(*) FROM moderation.measure_linked_reviews"); n != 0 {
		t.Fatalf("NotFound 不寫入：%d", n)
	}
	f.tick(time.Hour)
	first := f.now
	must(t, f.module.MarkLinkedAccountReviewed(ctx, MarkLinkedAccountReviewedInput{Action: "test", MeasureID: m.ID, AccountID: accountO, AdminID: idfixture.Admin(9)}))
	if items := f.sharedBankItems(t); len(items) != 0 {
		t.Fatalf("標為已檢視後消失：%+v", items)
	}
	f.tick(time.Hour)
	must(t, f.module.MarkLinkedAccountReviewed(ctx, MarkLinkedAccountReviewedInput{Action: "test", MeasureID: m.ID, AccountID: accountO, AdminID: idfixture.Admin(10)}))
	var at time.Time
	var admin ids.AdminID
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT reviewed_at, reviewed_by_admin_id FROM moderation.measure_linked_reviews WHERE measure_id = $1 AND account_id = $2", m.ID, accountO).Scan(&at, &admin))
	if !at.Equal(first) || admin != idfixture.Admin(9) {
		t.Fatalf("重複標記不改原來的時間與管理員：%s %s，預期 %s %s", at, admin, first, idfixture.Admin(9))
	}
	l := f.measureOf(t, m.ID).LinkedAccounts
	if len(l) != 1 || l[0].SharedBankAccountPending || l[0].ReviewedAt == nil || !l[0].ReviewedAt.Equal(first) {
		t.Fatalf("已檢視的關聯帳號列：%+v", l)
	}
}

func TestSharedBankAccountDisappearsWhenTheSanctionIsRevokedOrTheHitAccountIsSanctioned(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	m, _, sO := f.sanctionedThenShared(t)
	if items := f.sharedBankItems(t); len(items) != 1 {
		t.Fatalf("前提：待辦一筆：%+v", items)
	}
	own := f.suspend(t, sO.StoreID)
	if items := f.sharedBankItems(t); len(items) != 0 {
		t.Fatalf("命中的帳號自己被處分時不列：%+v", items)
	}
	f.revoke(t, own)
	if items := f.sharedBankItems(t); len(items) != 1 {
		t.Fatalf("它的處分撤銷後回到待辦（還沒檢視）：%+v", items)
	}
	f.revoke(t, m)
	if items := f.sharedBankItems(t); len(items) != 0 {
		t.Fatalf("處分撤銷後消失：%+v", items)
	}
}

func TestSharedBankAccountStoreIsTheSameAsTheLinkedAccountRow(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, sS := f.approvedWithFingerprints(t, fpShared)
	f.tick(time.Hour)
	m := f.terminate(t, sS.StoreID, seller.GroundFraud)
	f.tick(time.Hour)
	accountO, firstStint := f.approvedWithFingerprints(t, fpShared)
	f.tick(time.Hour)
	_, err := sellerfixture.Close(ctx, f.db, f.seller, accountO)
	must(t, err)
	second, err := f.seller.Apply(ctx, validApply(accountO))
	must(t, err)
	f.setContact(t, second.StoreID)
	items := f.sharedBankItems(t)
	linked := f.measureOf(t, m.ID).LinkedAccounts
	if len(items) != 1 || len(linked) != 1 {
		t.Fatalf("items=%+v linked=%+v", items, linked)
	}
	if second.StoreID == firstStint.StoreID || items[0].StoreID == nil || *items[0].StoreID != second.StoreID || linked[0].StoreID != second.StoreID {
		t.Fatalf("待辦的店家 %s、關聯帳號的店家 %s，預期都是最近的 stint %s（不是 %s）", ptrStr(items[0].StoreID), linked[0].StoreID, second.StoreID, firstStint.StoreID)
	}
}

func TestSharedBankAccountHitBeforeTheSanctionStaysOutWhenLaterRowsAppear(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	snap := enabledSnapshot
	snap.BankFingerprints = []string{fpShared}
	_, sS := f.approvedWithFingerprints(t, fpShared)
	f.tick(time.Hour)
	accountO, sO := f.approvedWithFingerprints(t, fpShared)
	if n := f.fingerprintRows(t, sO.StoreID); n != 1 {
		t.Fatalf("前提：輪替前 O 一把金鑰一列：%d", n)
	}
	f.tick(time.Hour)
	f.buildModules(t, rotatedMAC(t))
	f.setPayment(t, sS.StoreID, snap)
	if n := f.fingerprintRows(t, sS.StoreID); n != 2 {
		t.Fatalf("前提：S 兩把金鑰兩列：%d", n)
	}
	f.tick(time.Hour)
	m := f.terminate(t, sS.StoreID, seller.GroundFraud)
	f.tick(time.Hour)
	if items := f.sharedBankItems(t); len(items) != 0 {
		t.Fatalf("前提：處分前已命中的不進待辦：%+v", items)
	}
	f.setPayment(t, sO.StoreID, snap)
	if n := f.fingerprintRows(t, sO.StoreID); n != 2 {
		t.Fatalf("前提：處分之後 O 補上新金鑰的一列：%d", n)
	}
	var created time.Time
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT created_at FROM moderation.measures WHERE id = $1", m.ID).Scan(&created))
	var early, late int64
	must(t, f.db.Conn(ctx).QueryRow(ctx, `SELECT count(*) FILTER (WHERE created_at <= $3), count(*) FILTER (WHERE created_at > $3)
		FROM seller.measure_identity_hits($4) WHERE measure_id = $1 AND account_id = $2 AND field = 'BANK_FINGERPRINT'`, m.ID, accountO, created, f.now).Scan(&early, &late))
	if early < 1 || late < 1 {
		t.Fatalf("前提不成立：O 在處分之後的命中列應有早於或等於處分建立的 >=1 列與晚於它的 >=1 列，實際 early=%d late=%d", early, late)
	}
	if items := f.sharedBankItems(t); len(items) != 0 {
		t.Fatalf("最早的命中早於處分建立，較晚多出的列不讓這一對進待辦：%+v", items)
	}
}

func TestSharedBankAccountStoreIsTheLastCreatedStintNotTheLargestID(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, sS := f.approvedWithFingerprints(t, fpShared)
	f.tick(time.Hour)
	f.terminate(t, sS.StoreID, seller.GroundFraud)
	f.tick(time.Hour)
	accountO, smallerID := f.approvedWithFingerprints(t, fpShared)
	f.tick(time.Hour)
	_, err := sellerfixture.Close(ctx, f.db, f.seller, accountO)
	must(t, err)
	f.tick(-24 * time.Hour)
	largerID, err := f.seller.Apply(ctx, validApply(accountO))
	must(t, err)
	f.setContact(t, largerID.StoreID)
	f.tick(24 * time.Hour)
	items := f.sharedBankItems(t)
	if len(items) != 1 || items[0].StoreID == nil || *items[0].StoreID != smallerID.StoreID {
		t.Fatalf("待辦指向最近建立的 stint %s（較小的 ID），不是 %s：%+v", smallerID.StoreID, largerID.StoreID, items)
	}
}
