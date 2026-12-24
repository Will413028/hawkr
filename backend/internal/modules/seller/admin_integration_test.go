//go:build integration

package seller_test

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/platform/events"

	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/reveal"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

const closureRowSQL = `SELECT string_agg(r.kind, ',' ORDER BY r.kind, r.source_id),
	(array_agg(r.measure_id ORDER BY r.kind, r.source_id) FILTER (WHERE r.measure_id IS NOT NULL))[1]::text
	FROM seller.store_closures c LEFT JOIN seller.store_closure_reasons r USING (store_id, closed_at)
	WHERE c.store_id = $1`

type closureRow struct {
	by        *string
	measureID *string
}

func (f *fixture) closureOf(t *testing.T, storeID int64) closureRow {
	t.Helper()
	var r closureRow
	ctx := context.Background()
	must(t, f.db.Conn(ctx).QueryRow(ctx, closureRowSQL+" AND c.reopened_at IS NULL GROUP BY c.store_id, c.closed_at", storeID).Scan(&r.by, &r.measureID))
	return r
}

func TestEveryClosePathRecordsWhoClosedTheStore(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	ownerAccount, owner := f.open(t)
	closed, err := sellerfixture.Close(ctx, f.db, f.module, ownerAccount)
	must(t, err)
	if closed.Closure == nil || !slices.Contains(closed.Closure.Reasons, ClosedByOwner) || len(closed.Closure.TerminationMeasureIDs) != 0 {
		t.Fatalf("owner closure=%+v", closed.Closure)
	}
	if row := f.closureOf(t, owner.StoreID); row.by == nil || *row.by != "ACCOUNT_OWNER" || row.measureID != nil {
		t.Fatalf("owner row=%+v", row)
	}

	_, deleted := f.open(t)
	must(t, f.db.InTx(ctx, func(ctx context.Context) error { return f.module.CloseForDeletion(ctx, deleted.StoreID) }))
	if row := f.closureOf(t, deleted.StoreID); row.by == nil || *row.by != "ACCOUNT_DELETION" || row.measureID != nil {
		t.Fatalf("deletion row=%+v", row)
	}
	read, err := f.module.Store(ctx, deleted.StoreID)
	must(t, err)
	if read.Closure == nil || !slices.Contains(read.Closure.Reasons, ClosedByDeletion) {
		t.Fatalf("closure=%+v", read.Closure)
	}
}

func TestTheClosureSurvivesThePIIPurge(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	_, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	f.now = f.now.Add(retention.Period(retention.StoreClosure) + time.Second)
	n, err := f.module.PurgePII(ctx)
	must(t, err)
	if n != 1 {
		t.Fatalf("purged=%d", n)
	}
	read, err := f.module.Store(ctx, s.StoreID)
	must(t, err)
	if read.StoreName != "" || read.Closure == nil || !slices.Contains(read.Closure.Reasons, ClosedByOwner) {
		t.Fatalf("store=%+v closure=%+v", read, read.Closure)
	}
}

func TestClosureSchemaConstraints(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	_, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	measureID := uuid.NewV7().String()
	const current = " WHERE store_id = $1 AND reopened_at IS NULL"
	const reason = "UPDATE seller.store_closure_reasons SET "
	for name, tc := range map[string]struct{ sql, constraint string }{
		"an unknown reason":                    {reason + "kind = 'SOMEONE' WHERE store_id = $1", "store_closure_reasons_kind_check"},
		"the removed admin closer":             {reason + "kind = 'ADMIN' WHERE store_id = $1", "store_closure_reasons_kind_check"},
		"termination without a measure":        {reason + "kind = 'TERMINATION' WHERE store_id = $1", "store_closure_reasons_source_check"},
		"owner with a measure":                 {reason + "source_id = '" + measureID + "' WHERE store_id = $1", "store_closure_reasons_source_check"},
		"a deletion record with a measure":     {reason + "kind = 'ACCOUNT_DELETION', source_id = '" + measureID + "' WHERE store_id = $1", "store_closure_reasons_source_check"},
		"an owner cancelling unshipped orders": {reason + "cancel_unshipped_orders = TRUE WHERE store_id = $1", "store_closure_reasons_cancel_check"},
		"a reopening before the closing":       {"UPDATE seller.store_closures SET reopened_at = closed_at - interval '1 second'" + current, "store_closures_reopened_check"},
		"a second current closure":             {"INSERT INTO seller.store_closures (store_id, closed_at) SELECT store_id, closed_at + interval '1 second' FROM seller.store_closures" + current, "store_closures_current"},
		"a purged store that still has a logo": {"UPDATE seller.stores SET pii_purged_at = now(), store_name = NULL, logo_key = 'x', logo_asset_id = uuidv7() WHERE store_id = $1", "stores_"},
	} {
		_, err := f.db.Conn(ctx).Exec(ctx, tc.sql, s.StoreID)
		wantViolation(t, name, err, tc.constraint)
	}
}

func wantViolation(t *testing.T, name string, err error, constraint string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || !strings.HasPrefix(pgErr.ConstraintName, constraint) {
		t.Errorf("%s：應該被 %s 擋下，得到 %v", name, constraint, err)
	}
}

func TestClosureMigrationBackfillsStoresClosedBeforeTheRecordExisted(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t)
	files, err := fs.Glob(Migrations(), "*.sql")
	must(t, err)
	at := slices.IndexFunc(files, func(name string) bool { return strings.HasSuffix(name, "_seller_store_closure.sql") })
	if at < 0 {
		t.Fatalf("找不到 store_closure 的 migration：%v", files)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := d.Pool().Exec(ctx, sql, args...)
		must(t, err)
	}
	body := func(name string) string {
		raw, err := fs.ReadFile(Migrations(), name)
		must(t, err)
		return string(raw)
	}
	for _, name := range files[:at] {
		exec(body(name))
	}
	exec("INSERT INTO seller.stores (store_code, account_id, store_name, status, created_at, updated_at) VALUES (2600000001, 11, 'open', 'ACTIVE', now(), now())")
	exec("INSERT INTO seller.stores (store_code, account_id, store_name, status, deleted_at, created_at, updated_at) VALUES (2600000002, 12, 'closed', 'CLOSED', now(), now(), now())")
	exec(body(files[at]))
	var closedBy *string
	must(t, d.Pool().QueryRow(ctx, "SELECT closed_by FROM seller.stores WHERE store_code = 2600000002").Scan(&closedBy))
	if closedBy == nil || *closedBy != "ACCOUNT_OWNER" {
		t.Fatalf("closed store closed_by=%v", closedBy)
	}
	must(t, d.Pool().QueryRow(ctx, "SELECT closed_by FROM seller.stores WHERE store_code = 2600000001").Scan(&closedBy))
	if closedBy != nil {
		t.Fatalf("open store closed_by=%v", closedBy)
	}
	if _, err := d.Pool().Exec(ctx, "UPDATE seller.stores SET closed_by = NULL WHERE store_code = 2600000002"); err == nil {
		t.Fatal("DB accepted a closed store without a closer")
	}
}

func (f *fixture) openAt(t *testing.T, at time.Time, name string) Store {
	t.Helper()
	f.now = at
	in := validApply(f.account(t))
	in.StoreName = name
	s, err := f.module.Apply(context.Background(), in)
	must(t, err)
	return s
}

func storeIDs(items []StoreListItem) []int64 {
	out := make([]int64, len(items))
	for i, item := range items {
		out[i] = item.Store.StoreID
	}
	return out
}

func TestAdminStoresKeysetPagesHaveNoGapsOrDuplicates(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	base := time.Date(2026, 9, 1, 3, 0, 0, 0, time.UTC)
	var created []Store
	for i, offset := range []int{0, 0, 1, 2, 2, 2, 3} {
		created = append(created, f.openAt(t, base.Add(time.Duration(offset)*time.Hour), "店"+string(rune('甲'+i))))
	}
	want := slices.Clone(created)
	slices.SortStableFunc(want, func(a, b Store) int {
		if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
			return c
		}
		return int(b.StoreID - a.StoreID)
	})
	wantIDs := make([]int64, len(want))
	for i, s := range want {
		wantIDs[i] = s.StoreID
	}

	for _, size := range []int32{1, 2, 3, 7, 100} {
		var got []int64
		var after *StoreCursor
		pages := 0
		for {
			page, err := f.module.AdminStores(ctx, StoreListInput{PageSize: size, After: after})
			must(t, err)
			pages++
			got = append(got, storeIDs(page.Items)...)
			if page.Next == nil {
				break
			}
			if len(page.Items) != int(size) {
				t.Fatalf("size %d: a page with a next cursor has %d items", size, len(page.Items))
			}
			after = page.Next
			if pages > 20 {
				t.Fatal("pagination does not terminate")
			}
		}
		if !slices.Equal(got, wantIDs) {
			t.Fatalf("size %d: got %v want %v", size, got, wantIDs)
		}
	}

	first, err := f.module.AdminStores(ctx, StoreListInput{PageSize: 3})
	must(t, err)
	late := f.openAt(t, base.Add(10*time.Hour), "店晚")
	got := storeIDs(first.Items)
	for after := first.Next; after != nil; {
		page, err := f.module.AdminStores(ctx, StoreListInput{PageSize: 3, After: after})
		must(t, err)
		got = append(got, storeIDs(page.Items)...)
		after = page.Next
	}
	if !slices.Equal(got, wantIDs) || slices.Contains(got, late.StoreID) {
		t.Fatalf("got %v want %v (late=%d)", got, wantIDs, late.StoreID)
	}
}

func TestAdminStoresFiltersAndDerivedFields(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.codes = []int64{2600000111, 2600000222, 2600000333, 2600000444}
	at := time.Date(2026, 9, 1, 3, 0, 0, 0, time.UTC)
	farm := f.openAt(t, at, "範例小農")
	other := f.openAt(t, at.Add(time.Hour), "海邊魚鋪")
	_, closing := f.open(t)
	phoneStore := f.openAt(t, at.Add(3*time.Hour), "電話測試店")
	if _, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.stores SET contact_phone = '0222334455' WHERE store_id = $1", phoneStore.StoreID); err != nil {
		t.Fatal(err)
	}
	closer, err := f.module.Store(ctx, closing.StoreID)
	must(t, err)
	_, err = sellerfixture.Close(ctx, f.db, f.module, closer.AccountID)
	must(t, err)
	f.suspend(t, farm.StoreID)

	list := func(in StoreListInput) []StoreListItem {
		t.Helper()
		page, err := f.module.AdminStores(ctx, in)
		must(t, err)
		return page.Items
	}
	idsOf := func(in StoreListInput) []int64 { return storeIDs(list(in)) }

	if got := idsOf(StoreListInput{}); slices.Contains(got, closing.StoreID) || len(got) != 3 {
		t.Fatalf("default=%v", got)
	}
	if got := idsOf(StoreListInput{Statuses: []Status{Closed}}); !slices.Equal(got, []int64{closing.StoreID}) {
		t.Fatalf("closed=%v", got)
	}
	if got := idsOf(StoreListInput{Statuses: []Status{Closed, Active}}); len(got) != 4 {
		t.Fatalf("closed+active=%v", got)
	}
	if got := idsOf(StoreListInput{Statuses: []Status{Closing}}); len(got) != 0 {
		t.Fatalf("pending=%v", got)
	}
	if got := idsOf(StoreListInput{Query: "小農"}); !slices.Equal(got, []int64{farm.StoreID}) {
		t.Fatalf("name=%v", got)
	}
	for _, q := range []string{"0222334", "0222334455"} {
		if got := idsOf(StoreListInput{Query: q}); len(got) != 0 {
			t.Fatalf("contact phone %q matched %v", q, got)
		}
	}
	if got := idsOf(StoreListInput{Query: "2600000222"}); !slices.Equal(got, []int64{other.StoreID}) {
		t.Fatalf("store code=%v", got)
	}
	for _, q := range []string{"%", "_", "小%農", "26000002"} {
		if got := idsOf(StoreListInput{Query: q}); len(got) != 0 {
			t.Fatalf("query %q matched %v", q, got)
		}
	}
	byID := map[int64]StoreListItem{}
	for _, item := range list(StoreListInput{}) {
		byID[item.Store.StoreID] = item
	}
	if !byID[farm.StoreID].Store.Suspended() || byID[other.StoreID].Store.Suspended() {
		t.Fatalf("suspension: %+v", byID)
	}
	for id, item := range byID {
		if item.KYCStatus != nil {
			t.Fatalf("store %d 沒有申請，卻有申請狀態 %s", id, *item.KYCStatus)
		}
	}
	if _, err := f.module.AdminStores(ctx, StoreListInput{Statuses: []Status{"WEIRD"}}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("status: %v", err)
	}
	for _, bad := range []KYCStatus{KYCStatusDraft, KYCStatusSubmitted, "WEIRD"} {
		if _, err := f.module.AdminStores(ctx, StoreListInput{KYCStatus: &bad}); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Fatalf("kyc %s: %v", bad, err)
		}
	}
	if _, err := f.module.AdminStores(ctx, StoreListInput{PageSize: -1}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("page size: %v", err)
	}
}

func TestAdminStoresFilterByKYCStatusAndShowTheFlow(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, noApplication := f.open(t)
	accountDraft, draftOnly := f.open(t)
	f.savedDraft(t, kycDraft(accountDraft))
	_, submittedStore, _ := f.submitted(t)
	_, approvedStore, toApprove := f.submitted(t)
	must(t, approve(f, toApprove))

	list := func(status KYCStatus) map[int64]*KYCStatus {
		t.Helper()
		page, err := f.module.AdminStores(ctx, StoreListInput{KYCStatus: &status})
		must(t, err)
		out := map[int64]*KYCStatus{}
		for _, item := range page.Items {
			out[item.Store.StoreID] = item.KYCStatus
		}
		return out
	}
	awaiting, err := f.module.AdminStores(ctx, StoreListInput{KYCAwaitingReview: true})
	must(t, err)
	if len(awaiting.Items) != 1 || awaiting.Items[0].Store.StoreID != submittedStore.StoreID || awaiting.Items[0].KYCStatus == nil || *awaiting.Items[0].KYCStatus != KYCStatusSubmitted {
		t.Fatalf("awaiting review=%+v", awaiting.Items)
	}
	if got := list(KYCStatusApproved); len(got) != 1 || got[approvedStore.StoreID] == nil || *got[approvedStore.StoreID] != KYCStatusApproved {
		t.Fatalf("approved=%v", got)
	}
	if got := list(KYCStatusRejected); len(got) != 0 {
		t.Fatalf("rejected=%v", got)
	}
	page, err := f.module.AdminStores(ctx, StoreListInput{})
	must(t, err)
	statuses := map[int64]*KYCStatus{}
	for _, item := range page.Items {
		statuses[item.Store.StoreID] = item.KYCStatus
	}
	if statuses[noApplication.StoreID] != nil || statuses[draftOnly.StoreID] == nil || *statuses[draftOnly.StoreID] != KYCStatusDraft ||
		statuses[submittedStore.StoreID] == nil || *statuses[submittedStore.StoreID] != KYCStatusSubmitted {
		t.Fatalf("statuses=%v", statuses)
	}
}

func TestAdminStoreStats(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	taipeiSep30 := time.Date(2026, 9, 30, 15, 59, 59, 0, time.UTC)
	taipeiOct1 := time.Date(2026, 9, 30, 16, 0, 0, 0, time.UTC)
	f.openAt(t, taipeiSep30, "九月的店")
	f.openAt(t, taipeiOct1, "十月的店一")
	f.openAt(t, taipeiOct1.Add(10*24*time.Hour), "十月的店二")
	closedAccount, _ := f.open(t)
	f.now = taipeiOct1.Add(time.Hour)
	_, err := sellerfixture.Close(ctx, f.db, f.module, closedAccount)
	must(t, err)
	_, _, _ = f.submitted(t)
	_, _, toApprove := f.submitted(t)
	must(t, approve(f, toApprove))
	_, _, toReject := f.submitted(t)
	_, err = f.module.RejectKYC(ctx, RejectKYCInput{ApplicationID: toReject.ID, ExpectedVersion: toReject.Version, AdminID: 9, Issues: anIssue(), Reason: "照片不清楚"})
	must(t, err)
	accountDraft, _ := f.open(t)
	f.savedDraft(t, kycDraft(accountDraft))

	f.now = time.Date(2026, 10, 20, 4, 0, 0, 0, time.UTC)
	stats, err := f.module.AdminStoreStats(ctx)
	must(t, err)
	if want := (StoreStats{Total: 7, KYCAwaitingReview: 1, KYCApproved: 1, KYCRejected: 1, NewThisMonth: 6}); stats != want {
		t.Fatalf("stats=%+v want=%+v", stats, want)
	}
	f.now = taipeiSep30
	stats, err = f.module.AdminStoreStats(ctx)
	must(t, err)
	if stats.NewThisMonth != 1 {
		t.Fatalf("September: %+v", stats)
	}
}

func TestStoreKYC(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, none := f.open(t)
	draftAccount, draft := f.open(t)
	f.savedDraft(t, kycDraft(draftAccount))
	submittedAccount, submittedStore, submitted := f.submitted(t)

	if _, ok, err := f.module.StoreKYC(ctx, none.StoreID); err != nil || ok {
		t.Fatalf("no application: ok=%v err=%v", ok, err)
	}
	if _, ok, err := f.module.StoreKYC(ctx, draft.StoreID); err != nil || ok {
		t.Fatalf("draft: ok=%v err=%v", ok, err)
	}
	got, ok, err := f.module.StoreKYC(ctx, submittedStore.StoreID)
	must(t, err)
	if !ok || got.ID != submitted.ID || got.Status != KYCStatusSubmitted || got.SubmittedAt == nil || got.StoreID != submittedStore.StoreID || got.AccountID != submittedAccount {
		t.Fatalf("got=%+v ok=%v", got, ok)
	}
	if _, err := f.module.CancelKYC(ctx, CancelKYCInput{AccountID: submittedAccount, ExpectedVersion: submitted.Version}); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := f.module.StoreKYC(ctx, submittedStore.StoreID); err != nil || ok {
		t.Fatalf("cancelled: ok=%v err=%v", ok, err)
	}
	if _, _, err := f.module.StoreKYC(ctx, 987654); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("missing store: %v", err)
	}
	if _, _, err := f.module.StoreKYC(ctx, 0); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("zero store: %v", err)
	}
}

func (f *fixture) approvedWith(t *testing.T) (int64, Store) {
	t.Helper()
	accountID, s, submitted := f.submitted(t)
	must(t, approve(f, submitted))
	return accountID, s
}

func listIDs(t *testing.T, f *fixture, in StoreListInput) []int64 {
	t.Helper()
	var out []int64
	for {
		page, err := f.module.AdminStores(context.Background(), in)
		must(t, err)
		out = append(out, storeIDs(page.Items)...)
		if page.Next == nil {
			slices.Sort(out)
			return out
		}
		in.After = page.Next
	}
}

func TestAdminStoresKYCFilterOnlyMatchesTheCurrentApplication(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	resubmittedAccount, resubmitted, first := f.submitted(t)
	_, err := f.module.CancelKYC(ctx, CancelKYCInput{AccountID: resubmittedAccount, ExpectedVersion: first.Version})
	must(t, err)
	again := f.savedDraft(t, kycDraft(resubmittedAccount))
	if again.ID == first.ID {
		t.Fatal("重建的申請應該是新的一列")
	}
	_, err = f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: resubmittedAccount, ExpectedVersion: again.Version})
	must(t, err)
	cancelledAccount, cancelledOnly, toCancel := f.submitted(t)
	_, err = f.module.CancelKYC(ctx, CancelKYCInput{AccountID: cancelledAccount, ExpectedVersion: toCancel.Version})
	must(t, err)

	for _, status := range []KYCStatus{KYCStatusCancelled, KYCStatusDraft, KYCStatusSubmitted, "WEIRD"} {
		if _, err := f.module.AdminStores(ctx, StoreListInput{KYCStatus: &status}); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Fatalf("filter %s: %v", status, err)
		}
	}
	if got := listIDs(t, f, StoreListInput{KYCAwaitingReview: true}); !slices.Equal(got, []int64{resubmitted.StoreID}) {
		t.Fatalf("submitted=%v want=%v", got, resubmitted.StoreID)
	}
	approved, rejected := KYCStatusApproved, KYCStatusRejected
	for _, status := range []*KYCStatus{&approved, &rejected} {
		if got := listIDs(t, f, StoreListInput{KYCStatus: status}); len(got) != 0 {
			t.Fatalf("%s=%v", *status, got)
		}
	}
	page, err := f.module.AdminStores(ctx, StoreListInput{})
	must(t, err)
	for _, item := range page.Items {
		if item.Store.StoreID == cancelledOnly.StoreID && item.KYCStatus != nil {
			t.Fatalf("a store with only a cancelled application has no application status, got %s", *item.KYCStatus)
		}
	}
}

func TestAdminStoresFilterByAccountAndSuspension(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	boundAccount, bound := f.approvedWith(t)
	_, second := f.approvedWith(t)
	_, third := f.approvedWith(t)
	_, none := f.open(t)

	if got := listIDs(t, f, StoreListInput{AccountID: &boundAccount}); !slices.Equal(got, []int64{bound.StoreID}) {
		t.Fatalf("account=%v", got)
	}
	_, err := sellerfixture.Close(ctx, f.db, f.module, boundAccount)
	must(t, err)
	reopened, err := f.module.Apply(ctx, validApply(boundAccount))
	must(t, err)
	if got := listIDs(t, f, StoreListInput{AccountID: &boundAccount}); !slices.Equal(got, []int64{reopened.StoreID}) {
		t.Fatalf("current only=%v", got)
	}
	if got := listIDs(t, f, StoreListInput{AccountID: &boundAccount, Statuses: []Status{Active, Closed}}); len(got) != 2 {
		t.Fatalf("with closed=%v", got)
	}
	for _, bad := range []int64{0, -1} {
		if _, err := f.module.AdminStores(ctx, StoreListInput{AccountID: &bad}); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Fatalf("account %d: %v", bad, err)
		}
	}
	other := int64(987654)
	if got := listIDs(t, f, StoreListInput{AccountID: &other}); len(got) != 0 {
		t.Fatalf("other account=%v", got)
	}

	yes, no := true, false
	check := func(label string, want []int64) {
		t.Helper()
		got := listIDs(t, f, StoreListInput{Suspended: &yes})
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("%s: suspended=%v want=%v", label, got, want)
		}
		rest := listIDs(t, f, StoreListInput{Suspended: &no})
		if len(got)+len(rest) != len(listIDs(t, f, StoreListInput{})) {
			t.Fatalf("%s: suspended %v + not suspended %v 不等於全部", label, got, rest)
		}
		for _, id := range append(slices.Clone(got), rest...) {
			s, err := f.module.Store(ctx, id)
			must(t, err)
			if s.Suspended() != slices.Contains(got, id) {
				t.Fatalf("%s: store %d suspended=%v 與篩選不一致", label, id, s.Suspended())
			}
		}
	}
	check("nobody", nil)
	rec := f.suspend(t, second.StoreID)
	check("risk suspension", []int64{second.StoreID})
	_, err = f.lift(ctx, rec)
	must(t, err)
	check("ended", nil)
	ends := f.now.Add(48 * time.Hour)
	f.violate(t, third.StoreID, SeverityHigh, MeasureSuspension, &ends)
	check("violation suspension", []int64{third.StoreID})
	f.now = ends.Add(time.Second)
	check("violation suspension expired", nil)
	f.suspend(t, none.StoreID)
	check("risk suspension again", []int64{none.StoreID})
}

func TestStoresByIDsKeepsRequestOrderDedupesAndFailsOnAMissingID(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, a := f.open(t)
	_, b := f.open(t)
	ownerAccount, closing := f.open(t)
	_, err := sellerfixture.Close(ctx, f.db, f.module, ownerAccount)
	must(t, err)

	got, err := f.module.StoresByIDs(ctx, []int64{b.StoreID, closing.StoreID, a.StoreID, b.StoreID})
	must(t, err)
	order := make([]int64, len(got))
	for i, s := range got {
		order[i] = s.StoreID
	}
	if !slices.Equal(order, []int64{b.StoreID, closing.StoreID, a.StoreID}) {
		t.Fatalf("request order, duplicates once, closed store included: %v", order)
	}
	if got[1].Closure == nil {
		t.Fatalf("the closed store keeps its closure: %+v", got[1])
	}

	if _, err := f.module.StoresByIDs(ctx, []int64{a.StoreID, 999999999}); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("a missing id fails the whole batch: %v", err)
	}
	if out, err := f.module.StoresByIDs(ctx, nil); err != nil || len(out) != 0 {
		t.Fatalf("empty input: %v %v", out, err)
	}
	if _, err := f.module.StoresByIDs(ctx, []int64{0}); err == nil {
		t.Fatal("a non-positive id is rejected")
	}
}

func TestAdminRevealContactWritesOneRecordWithoutContactDataOrReturnsNothing(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, opened := f.open(t)
	if _, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.stores SET contact_name = '王小明', contact_mobile = '0912345678', contact_phone = '0222334455' WHERE store_id = $1", opened.StoreID); err != nil {
		t.Fatal(err)
	}
	audit := adminaudit.New(f.db, time.Now)
	actor := adminaudit.Actor{AdminID: 9, Action: "reveal"}
	grounds := reveal.ContactGrounds{Reason: reveal.ContactReasonReviewFollowUp}
	records := func() []adminaudit.Record {
		t.Helper()
		got, err := audit.List(ctx, adminaudit.Filter{TargetType: "store"})
		must(t, err)
		return got
	}

	refused, err := f.module.AdminRevealContact(ctx, actor, opened.StoreID, reveal.ContactGrounds{})
	if apperr.KindOf(err) != apperr.KindInvalidInput || refused.ContactName != nil || len(records()) != 0 {
		t.Fatalf("no reason = %+v, %v, %v", refused, err, records())
	}
	got, err := f.module.AdminRevealContact(ctx, actor, opened.StoreID, grounds)
	must(t, err)
	if got.ContactName == nil || *got.ContactName != "王小明" || *got.ContactMobile != "0912345678" || *got.ContactPhone != "0222334455" {
		t.Fatalf("revealed = %+v", got)
	}
	logged := records()
	if len(logged) != 1 || logged[0].TargetID != strconv.FormatInt(opened.StoreID, 10) || logged[0].AdminID != 9 {
		t.Fatalf("records = %+v", logged)
	}
	for _, private := range []string{"王小明", "0912345678", "0222334455"} {
		if strings.Contains(string(logged[0].Detail), private) {
			t.Fatalf("detail carries %s: %s", private, logged[0].Detail)
		}
	}
	failed, err := f.module.AdminRevealContact(ctx, adminaudit.Actor{Action: "reveal"}, opened.StoreID, grounds)
	if err == nil || failed.ContactName != nil {
		t.Fatalf("unrecorded reveal = %+v, %v", failed, err)
	}
	_, err = f.module.AdminRevealContact(ctx, actor, opened.StoreID+999, grounds)
	if apperr.KindOf(err) != apperr.KindNotFound || len(records()) != 1 {
		t.Fatalf("missing store = %v, records %v", err, records())
	}
}

func TestDeletingAnAccountWhoseStoreIsAlreadyClosingAddsTheReasonOnceWithoutReannouncingTheClosing(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	account, s := f.open(t)
	var reasons []ClosedBy
	events.Subscribe(f.bus, func(_ context.Context, e StoreClosing) error {
		reasons = append(reasons, e.Reason)
		return nil
	})
	added := record[StoreClosingReasonAdded](f)
	_, err := f.module.CloseCurrent(ctx, account)
	must(t, err)
	for range 2 {
		must(t, f.db.InTx(ctx, func(ctx context.Context) error { return f.module.BeginDeletion(ctx, s.StoreID) }))
	}
	var kinds []ClosedBy
	for _, e := range added.all() {
		kinds = append(kinds, e.Reason)
	}
	if !slices.Equal(reasons, []ClosedBy{ClosedByOwner}) || !slices.Equal(kinds, []ClosedBy{ClosedByOwner, ClosedByDeletion}) {
		t.Fatalf("StoreClosing=%v added=%v", reasons, kinds)
	}
	read, err := f.module.Store(ctx, s.StoreID)
	must(t, err)
	if len(read.ClosingReasons) != 2 || WithdrawableByOwner(read.Status, read.ClosingReasons) {
		t.Fatalf("closing reasons=%+v", read.ClosingReasons)
	}
}
