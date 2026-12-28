//go:build integration

package moderation

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

type columns map[string]any

func (c columns) with(overrides columns) columns {
	out := maps.Clone(c)
	maps.Copy(out, overrides)
	return out
}

func insertRow(ctx context.Context, tx pgx.Tx, table string, row columns) error {
	names := slices.Sorted(maps.Keys(row))
	places := make([]string, len(names))
	args := make([]any, len(names))
	for i, name := range names {
		places[i], args[i] = "$"+strconv.Itoa(i+1), row[name]
	}
	_, err := tx.Exec(ctx, "INSERT INTO moderation."+table+" ("+strings.Join(names, ", ")+") VALUES ("+strings.Join(places, ", ")+")", args...)
	return err
}

func buyerMeasureRow(at time.Time) columns {
	return columns{
		"id": uuid.NewV7(), "account_id": int64(1), "buyer_id": int64(1), "kind": "WARNING", "basis": "VIOLATION", "lead_finding_id": uuid.NewV7(),
		"statement": "x", "current_revision": 1, "created_by_admin_id": int64(1), "created_at": at, "updated_at": at, "starts_at": at,
	}
}

func buyerViolationRow(at time.Time) columns {
	return columns{
		"id": uuid.NewV7(), "account_id": int64(1), "buyer_id": int64(1), "category": "FRAUD", "severity": "MEDIUM",
		"origin_measure_id": uuid.NewV7(), "created_by_admin_id": int64(1), "created_at": at, "updated_at": at,
	}
}

func assertRows(t *testing.T, f *fixture, table string, cases map[string]struct {
	row        columns
	constraint string
},
) {
	t.Helper()
	ctx := context.Background()
	for name, c := range cases {
		tx, err := f.db.Pool().Begin(ctx)
		must(t, err)
		err = insertRow(ctx, tx, table, c.row)
		_ = tx.Rollback(ctx)
		var pgErr *pgconn.PgError
		switch {
		case c.constraint == "":
			if err != nil {
				t.Errorf("%s：資料庫要接受：%v", name, err)
			}
		case !errors.As(err, &pgErr) || pgErr.ConstraintName != c.constraint:
			t.Errorf("%s：要被 %s 擋下：%v", name, c.constraint, err)
		}
	}
}

func TestMeasureSubjectChecks(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	at := f.now
	later := at.Add(24 * time.Hour)
	buyer := buyerMeasureRow(at)
	_, s := f.open(t)
	existing := f.violate(t, s.StoreID, SeverityLow, MeasureWarning, nil)
	const subject = "measures_subject_check"
	assertRows(t, f, "measures", map[string]struct {
		row        columns
		constraint string
	}{
		"買家警告":         {buyer, ""},
		"買家限制直到解除":     {buyer.with(columns{"kind": "BUYER_RESTRICTION"}), ""},
		"買家限制有期限":      {buyer.with(columns{"kind": "BUYER_RESTRICTION", "ends_at": later}), ""},
		"帳號停權":         {buyer.with(columns{"kind": "ACCOUNT_SUSPENSION", "ends_at": later}), ""},
		"兩種主體":         {buyer.with(columns{"store_id": s.StoreID}), subject},
		"沒有主體":         {buyer.with(columns{"buyer_id": nil}), subject},
		"店家用買家限制":      {buyer.with(columns{"buyer_id": nil, "store_id": s.StoreID, "kind": "BUYER_RESTRICTION"}), subject},
		"店家用帳號停權":      {buyer.with(columns{"buyer_id": nil, "store_id": s.StoreID, "kind": "ACCOUNT_SUSPENSION"}), subject},
		"買家用店家停權":      {buyer.with(columns{"kind": "SUSPENSION", "ends_at": later}), subject},
		"買家用內容下架":      {buyer.with(columns{"kind": "CONTENT_TAKEDOWN"}), subject},
		"買家終止合作":       {buyer.with(columns{"kind": "TERMINATION", "termination_ground": "FRAUD"}), subject},
		"買家有系統建立欄位":    {buyer.with(columns{"created_by_admin_id": nil, "system_cause": "CONTENT_MATCH", "request_id": uuid.NewV7(), "request_hash": make([]byte, 32), "automated_detection": true, "automated_decision": "FULLY"}), subject},
		"買家有連帶撤銷":      {buyer.with(columns{"status": "REVOKED", "revoked_reason": "CASCADED", "revoked_by_admin_id": int64(1), "revoked_at": later, "revoked_cascade_from_measure_id": existing.ID}), subject},
		"買家依據風險類型":     {buyer.with(columns{"basis": "RISK", "lead_finding_id": nil, "risk_ground": "FRAUD", "review_by": later}), "measures_basis_check"},
		"買家取消未出貨訂單":    {buyer.with(columns{"cancel_unshipped_orders": true}), "measures_cancel_unshipped_check"},
		"買家衍生措施沒有衍生種類": {buyer.with(columns{"derived_from_measure_id": existing.ID}), "measures_derivation_check"},
	})
}

func TestViolationSubjectChecks(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	at := f.now
	buyer := buyerViolationRow(at)
	hidden := buyer.with(columns{"origin_measure_id": nil, "hide_owner_kind": "SOCIAL", "hide_id": uuid.NewV7()})
	_, s := f.open(t)
	existing := f.violate(t, s.StoreID, SeverityLow, MeasureWarning, nil)
	assertRows(t, f, "violations", map[string]struct {
		row        columns
		constraint string
	}{
		"買家由措施建立":   {buyer, ""},
		"買家由隱藏建立":   {hidden, ""},
		"兩種主體":      {buyer.with(columns{"store_id": s.StoreID}), "violations_subject_check"},
		"沒有主體":      {buyer.with(columns{"buyer_id": nil}), "violations_subject_check"},
		"沒有措施也沒有隱藏": {buyer.with(columns{"origin_measure_id": nil}), "violations_origin_check"},
		"措施與隱藏都有":   {hidden.with(columns{"origin_measure_id": uuid.NewV7()}), "violations_origin_check"},
		"隱藏只有種類":    {buyer.with(columns{"hide_owner_kind": "SOCIAL"}), "violations_hide_check"},
		"隱藏只有編號":    {hidden.with(columns{"hide_owner_kind": nil}), "violations_hide_check"},
		"不認得的隱藏擁有者": {hidden.with(columns{"hide_owner_kind": "CATALOG"}), "violations_hide_check"},
		"店家有隱藏":     {hidden.with(columns{"buyer_id": nil, "store_id": s.StoreID}), "violations_hide_check"},
		"買家認定加重":    {buyer.with(columns{"severity": "HIGH", "escalated_from": "MEDIUM"}), "violations_buyer_check"},
		"買家認定連帶撤銷":  {buyer.with(columns{"status": "REVOKED", "revoked_reason": "CASCADED", "revoked_by_admin_id": int64(1), "revoked_at": at, "revoked_cascade_from_measure_id": existing.ID}), "violations_buyer_check"},
	})

	ctx := context.Background()
	tx, err := f.db.Pool().Begin(ctx)
	must(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	must(t, insertRow(ctx, tx, "violations", hidden))
	var pgErr *pgconn.PgError
	if err := insertRow(ctx, tx, "violations", hidden.with(columns{"id": uuid.NewV7()})); !errors.As(err, &pgErr) || pgErr.ConstraintName != "violations_hide_key" {
		t.Errorf("同一筆隱藏只能有一筆認定：%v", err)
	}
}

func (f *fixture) insertBuyerWarning(t *testing.T, accountID int64, findings int) (uuid.UUID, []uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	tx, err := f.db.Pool().Begin(ctx)
	must(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	measureID := uuid.NewV7()
	ids := make([]uuid.UUID, findings)
	for i := range ids {
		ids[i] = uuid.NewV7()
	}
	must(t, insertRow(ctx, tx, "measures", buyerMeasureRow(f.now).with(columns{"id": measureID, "account_id": accountID, "lead_finding_id": ids[0]})))
	must(t, insertRow(ctx, tx, "measure_revisions", columns{"measure_id": measureID, "revision": 1, "statement": "x", "admin_id": int64(1), "created_at": f.now}))
	for _, id := range ids {
		must(t, insertRow(ctx, tx, "violations", buyerViolationRow(f.now).with(columns{"id": id, "account_id": accountID, "origin_measure_id": measureID})))
		must(t, insertRow(ctx, tx, "measure_findings", columns{"measure_id": measureID, "violation_id": id}))
	}
	must(t, insertRow(ctx, tx, "measure_requests", columns{
		"id": uuid.NewV7(), "measure_id": measureID, "kind": "APPEAL", "state": "PENDING", "reason": "x", "revision": 1, "submitted_at": f.now, "basis": "VIOLATION",
	}))
	must(t, tx.Commit(ctx))
	return measureID, ids
}

func TestBuyerSubjectRowsAreInvisibleToStoreMeasures(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	buyerMeasure, buyerFindings := f.insertBuyerWarning(t, accountID, 2)
	f.now = f.now.Add(time.Hour)

	m := f.violate(t, s.StoreID, SeverityMedium, MeasureWarning, nil)
	if v := m.Findings[0]; v.Severity != SeverityMedium || v.EscalatedFrom != nil {
		t.Fatalf("買家認定不能算進店家的累犯加重：%+v", v)
	}
	mine, err := f.module.AccountMeasures(ctx, AccountMeasureListInput{AccountID: accountID, PageSize: 10})
	must(t, err)
	admin, err := f.module.AdminMeasures(ctx, AdminMeasureListInput{AccountID: accountID, PageSize: 10})
	must(t, err)
	if len(mine.Items) != 1 || mine.Items[0].ID != m.ID {
		t.Errorf("賣家清單只有店家措施：%+v", mine.Items)
	}
	listed := func(page MeasurePage) []uuid.UUID {
		out := make([]uuid.UUID, len(page.Items))
		for i, item := range page.Items {
			out[i] = item.ID
		}
		return out
	}
	if got := listed(admin); !sameIDSet(got, []uuid.UUID{m.ID, buyerMeasure}) {
		t.Errorf("後台的帳號查詢兩種都回：%v", got)
	}
	for _, tc := range []struct {
		kind MeasureSubjectKind
		want uuid.UUID
	}{{SubjectStore, m.ID}, {SubjectBuyer, buyerMeasure}} {
		for name, in := range map[string]AdminMeasureListInput{
			"全部":  {AccountID: accountID, PageSize: 10},
			"收件匣": {AccountID: accountID, PageSize: 10, RequestState: new(RequestPending)},
		} {
			in.SubjectKind = &tc.kind
			page, err := f.module.AdminMeasures(ctx, in)
			must(t, err)
			var want []uuid.UUID
			if name == "全部" || tc.kind == SubjectBuyer {
				want = []uuid.UUID{tc.want}
			}
			if got := listed(page); !sameIDSet(got, want) {
				t.Errorf("%s %s = %v，期望 %v", name, tc.kind, got, want)
			}
		}
	}
	violations, err := f.module.AdminViolations(ctx, ViolationListInput{AccountID: accountID, PageSize: 10})
	must(t, err)
	if len(violations.Items) != 1 || violations.Items[0].ID != m.Findings[0].ID {
		t.Errorf("認定清單只有店家認定：%+v", violations.Items)
	}
	if _, err := f.module.AccountMeasure(ctx, accountID, buyerMeasure); apperr.KindOf(err) != apperr.KindNotFound {
		t.Errorf("賣家讀不到同一個帳號的買家措施：%v", err)
	}
	if got, err := f.module.Measure(ctx, buyerMeasure); err != nil || got.BuyerID <= 0 || got.StoreID != 0 {
		t.Errorf("後台讀到的買家措施 = %+v, %v", got, err)
	}
	if _, err := f.module.CreateMeasure(ctx, CreateMeasureInput{Action: "test",
		AdminID: 7, StoreID: s.StoreID, Kind: MeasureWarning, Statement: "警告", Note: "內部紀錄",
		Violation: &ViolationBasis{CitedFindingIDs: buyerFindings[:1], Finding: &NewFinding{Category: policy.MisleadingInfo, Severity: SeverityLow}},
	}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Errorf("店家措施不能引用買家認定：%v", err)
	}
	if n := f.countRows(t, `SELECT count(*) FROM moderation.review_measure_appeal($1) WHERE measure_id = $2`, f.now, buyerMeasure); n != 1 {
		t.Errorf("待辦要列買家措施的申覆：%d", n)
	}
	if n := f.countRows(t, `SELECT count(*) FROM moderation.pub_pending_linked_accounts($1, 999999, false, $2)`, buyerMeasure, f.now.Add(time.Hour)); n != 0 {
		t.Errorf("銀行帳號命中不含買家措施：%d", n)
	}
}
