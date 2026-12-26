//go:build integration

package seller_test

import (
	"context"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
)

func TestMeasureCascadeMigrationBackfillsReachableRevocationHistory(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t)
	must(t, migrate.InstallExtensions(ctx, d))
	files, err := fs.Glob(Migrations(), "*.sql")
	must(t, err)
	target := slices.IndexFunc(files, func(name string) bool { return strings.HasSuffix(name, "_b4_5g1c_1.sql") })
	if target < 0 {
		t.Fatalf("找不到 g1c1 migration：%v", files)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := d.Pool().Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range files[:target] {
		body, err := fs.ReadFile(Migrations(), name)
		must(t, err)
		exec(string(body))
	}
	var storeID int64
	must(t, d.Pool().QueryRow(ctx, `INSERT INTO seller.stores (store_code, account_id, store_name, created_at, updated_at)
		VALUES (2600000601, 8601, 'migration fixture', '2026-10-01T00:00:00Z', '2026-10-01T00:00:00Z') RETURNING store_id`).Scan(&storeID))
	conn, err := d.Pool().Acquire(ctx)
	must(t, err)
	defer conn.Release()
	_, err = conn.Exec(ctx, "BEGIN")
	must(t, err)
	committed := false
	defer func() {
		if !committed {
			if _, err := conn.Exec(context.Background(), "ROLLBACK"); err != nil {
				t.Errorf("rollback migration fixture: %v", err)
			}
		}
	}()
	at := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	later := at.Add(time.Hour)
	ids := make(map[string]uuid.UUID)
	for _, name := range []string{"root", "linked1", "linked2", "origin1", "origin2", "findingCascade"} {
		ids[name] = uuid.NewV7()
	}
	insertMeasure := `INSERT INTO seller.measures (id, account_id, store_id, kind, basis, lead_finding_id, statement_to_seller,
		status, version, current_revision, created_by_admin_id, created_at, updated_at, revoked_reason, revoked_by_admin_id,
		revoked_at, starts_at, termination_ground, source_measure_id, automated)
		VALUES ($1, 8601, $2, $3, $4, $5, 'migration fixture', $6, 1, 1, 7, $7, $7, $8, $9, $10, $7, $11, $12, false)`
	insertRevision := `INSERT INTO seller.measure_revisions (measure_id, revision, statement_to_seller, admin_id, created_at) VALUES ($1, 1, 'migration fixture', 7, $2)`
	for _, row := range []struct {
		name, kind, basis, status string
		lead                      *uuid.UUID
		reason                    *string
		revokedAt                 *time.Time
		ground                    *string
		source                    *uuid.UUID
	}{
		{name: "root", kind: "TERMINATION", basis: "CONTRACT", status: "REVOKED", reason: strPtr("OTHER"), revokedAt: &at, ground: strPtr("FRAUD")},
		{name: "linked1", kind: "TERMINATION", basis: "CONTRACT", status: "REVOKED", reason: strPtr("SOURCE_REVOKED"), revokedAt: &at, ground: strPtr("LINKED_ACCOUNT"), source: uuidPtr(ids, "root")},
		{name: "linked2", kind: "TERMINATION", basis: "CONTRACT", status: "REVOKED", reason: strPtr("SOURCE_REVOKED"), revokedAt: &at, ground: strPtr("LINKED_ACCOUNT"), source: uuidPtr(ids, "linked1")},
		{name: "origin1", kind: "WARNING", basis: "VIOLATION", status: "REVOKED", lead: uuidPtr(ids, "origin1"), reason: strPtr("OTHER"), revokedAt: &at},
		{name: "origin2", kind: "WARNING", basis: "VIOLATION", status: "REVOKED", lead: uuidPtr(ids, "origin2"), reason: strPtr("OTHER"), revokedAt: &later},
		{name: "findingCascade", kind: "WARNING", basis: "VIOLATION", status: "REVOKED", lead: uuidPtr(ids, "findingCascade"), reason: strPtr("FINDING_REVOKED"), revokedAt: &at},
	} {
		var lead any
		if row.lead != nil {
			lead = *row.lead
		}
		var revokedAt any
		if row.revokedAt != nil {
			revokedAt = *row.revokedAt
		}
		var reason any
		if row.reason != nil {
			reason = *row.reason
		}
		var ground any
		if row.ground != nil {
			ground = *row.ground
		}
		var source any
		if row.source != nil {
			source = *row.source
		}
		_, err = conn.Exec(ctx, insertMeasure, ids[row.name], storeID, row.kind, row.basis, lead, row.status, at, reason, int64(7), revokedAt, ground, source)
		must(t, err)
		_, err = conn.Exec(ctx, insertRevision, ids[row.name], at)
		must(t, err)
	}
	for _, row := range []struct {
		name, status, reason string
		origin               string
		revokedAt            time.Time
	}{
		{name: "origin1", status: "REVOKED", reason: "OTHER", origin: "origin1", revokedAt: at},
		{name: "origin2", status: "REVOKED", reason: "OTHER", origin: "origin2", revokedAt: later},
		{name: "findingCascade", status: "REVOKED", reason: "OTHER", origin: "findingCascade", revokedAt: at},
	} {
		_, err = conn.Exec(ctx, `INSERT INTO seller.violations (id, store_id, account_id, origin_measure_id, category, severity,
			status, created_by_admin_id, created_at, updated_at, revoked_reason, revoked_by_admin_id, revoked_at)
			VALUES ($1, $2, 8601, $3, 'FRAUD', 'LOW', $4, 7, $5, $5, $6, 7, $7)`,
			ids[row.name], storeID, ids[row.origin], row.status, at, row.reason, row.revokedAt)
		must(t, err)
	}
	for _, pair := range [][2]string{{"origin1", "origin1"}, {"origin2", "origin2"}, {"findingCascade", "findingCascade"}, {"findingCascade", "origin1"}, {"findingCascade", "origin2"}} {
		_, err = conn.Exec(ctx, "INSERT INTO seller.measure_findings (measure_id, violation_id) VALUES ($1, $2)", ids[pair[0]], ids[pair[1]])
		must(t, err)
	}
	_, err = conn.Exec(ctx, "COMMIT")
	must(t, err)
	committed = true
	body, err := fs.ReadFile(Migrations(), files[target])
	must(t, err)
	exec(string(body))
	for _, name := range []string{"linked1", "linked2"} {
		var got uuid.UUID
		must(t, d.Pool().QueryRow(ctx, "SELECT revoked_cascade_from_measure_id FROM seller.measures WHERE id = $1", ids[name]).Scan(&got))
		if got != ids["root"] {
			t.Errorf("%s root = %s, want %s", name, got, ids["root"])
		}
	}
	var got uuid.UUID
	must(t, d.Pool().QueryRow(ctx, "SELECT revoked_cascade_from_measure_id FROM seller.measures WHERE id = $1", ids["findingCascade"]).Scan(&got))
	if got != ids["origin1"] {
		t.Fatalf("finding cascade root = %s, want timestamp-matched origin %s", got, ids["origin1"])
	}
}

func strPtr(s string) *string { return &s }

func uuidPtr(ids map[string]uuid.UUID, name string) *uuid.UUID {
	id := ids[name]
	return &id
}

func TestRegistrationChecksMigrationBackfillsSubmissionSeqOfExistingApplications(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t)
	files, err := fs.Glob(Migrations(), "*.sql")
	must(t, err)
	at := slices.IndexFunc(files, func(name string) bool { return strings.HasSuffix(name, "_kyc_registration_checks.sql") })
	if at < 0 {
		t.Fatalf("找不到 kyc_registration_checks 的 migration：%v", files)
	}
	last := files[at]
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
	statuses := []string{"DRAFT", "SUBMITTED", "APPROVED", "REJECTED", "CANCELLED"}
	for i, status := range statuses {
		exec("INSERT INTO seller.stores (store_code, account_id, store_name, created_at, updated_at) VALUES ($1, $2, 'x', now(), now())", 2600000100+i, 500+i)
		exec(`INSERT INTO seller.kyc_applications (
				application_id, store_id, status, seller_type, real_name, english_name, bank_name, bank_code, bank_account_enc, bank_account_hash,
				bank_account_hash_key, contact_email, contact_phone, id_card_no_enc, id_card_hash, id_card_hash_key,
				submitted_at, decided_at, created_at, updated_at)
			SELECT uuidv7(), store_id, $1::text, 'INDIVIDUAL', '王小明', 'Wang', '臺灣銀行', '004', '\x01', decode(repeat('ab', 32), 'hex'),
				'k', 'owner@example.com', '0912345678', '\x02', decode(repeat('cd', 32), 'hex'), 'k',
				CASE WHEN $1::text IN ('DRAFT', 'CANCELLED') THEN NULL ELSE now() END,
				CASE WHEN $1::text IN ('APPROVED', 'REJECTED') THEN now() END, now(), now()
			FROM seller.stores WHERE store_code = $2`, status, 2600000100+i)
	}
	exec(body(last))
	for _, status := range statuses {
		want := int64(1)
		if status == "DRAFT" || status == "CANCELLED" {
			want = 0
		}
		var got int64
		must(t, d.Pool().QueryRow(ctx, "SELECT submission_seq FROM seller.kyc_applications WHERE status = $1", status).Scan(&got))
		if got != want {
			t.Errorf("%s 的 submission_seq=%d，預期 %d", status, got, want)
		}
	}
	exec(`INSERT INTO seller.kyc_registration_checks (check_id, application_id, seq, request_kind, requested_at, submission_seq)
		SELECT uuidv7(), application_id, 1, 'SUBMIT', now(), submission_seq FROM seller.kyc_applications WHERE status = 'APPROVED'`)
	if _, err := d.Pool().Exec(ctx, `INSERT INTO seller.kyc_registration_checks (check_id, application_id, seq, request_kind, requested_at, submission_seq)
		SELECT uuidv7(), application_id, 1, 'SUBMIT', now(), submission_seq FROM seller.kyc_applications WHERE status = 'DRAFT'`); err == nil {
		t.Error("草稿的輪次是 0，查詢列的 submission_seq 必須 ≥ 1")
	}
}

func TestKYCCompanyTypeDropMigrationCleansExistingRows(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t)
	files, err := fs.Glob(Migrations(), "*.sql")
	must(t, err)
	at := slices.IndexFunc(files, func(name string) bool { return strings.HasSuffix(name, "_kyc_company_type_drop.sql") })
	if at < 0 {
		t.Fatalf("找不到 kyc_company_type_drop 的 migration：%v", files)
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
	exec("INSERT INTO seller.stores (store_code, account_id, store_name, created_at, updated_at) VALUES (2600000200, 600, 'x', now(), now())")
	exec(`INSERT INTO seller.kyc_applications (application_id, store_id, status, seller_type, company_type, company_name, created_at, updated_at)
		SELECT '0199aaaa-0000-7000-8000-000000000001', store_id, 'DRAFT', 'COMPANY', '有限公司', '範例小農有限公司', now(), now()
		FROM seller.stores WHERE store_code = 2600000200`)
	exec(`INSERT INTO seller.kyc_registration_checks (check_id, application_id, seq, request_kind, requested_at, submission_seq, outcome, queried_at,
			tax_id, name, address_text, status, status_text, mismatched_fields, unverifiable_fields)
		VALUES ('0199aaaa-0000-7000-8000-000000000002', '0199aaaa-0000-7000-8000-000000000001', 1, 'SUBMIT', now(), 1, 'FOUND', now(),
			'33330333', '範例小農有限公司', '臺北市', 'ACTIVE', '核准設立',
			ARRAY['business.company_type', 'business.company_name'], ARRAY['business.company_address'])`)
	exec(`INSERT INTO seller.kyc_registration_checks (check_id, application_id, seq, request_kind, requested_at, submission_seq, outcome, queried_at,
			tax_id, name, address_text, status, status_text, mismatched_fields, unverifiable_fields)
		VALUES ('0199aaaa-0000-7000-8000-000000000003', '0199aaaa-0000-7000-8000-000000000001', 2, 'SUBMIT', now(), 1, 'FOUND', now(),
			'33330333', '範例小農有限公司', '臺北市', 'ACTIVE', '核准設立',
			ARRAY['business.company_register_date'], ARRAY['business.company_type'])`)
	exec(`INSERT INTO seller.kyc_reviews (review_id, application_id, action, reviewer_admin_id, reason, required_fields, decided_at)
		VALUES (uuidv7(), '0199aaaa-0000-7000-8000-000000000001', 'REJECT', 1, '補件', ARRAY['business.company_type', 'business.tax_id'], now())`)

	exec(body(files[at]))

	var mismatched, unverifiable []string
	must(t, d.Pool().QueryRow(ctx, "SELECT mismatched_fields, unverifiable_fields FROM seller.kyc_registration_checks WHERE seq = 1").Scan(&mismatched, &unverifiable))
	if !slices.Equal(mismatched, []string{"business.company_name"}) || !slices.Equal(unverifiable, []string{"business.company_address"}) {
		t.Errorf("seq 1 的比對欄位 mismatched=%v unverifiable=%v", mismatched, unverifiable)
	}
	must(t, d.Pool().QueryRow(ctx, "SELECT mismatched_fields, unverifiable_fields FROM seller.kyc_registration_checks WHERE seq = 2").Scan(&mismatched, &unverifiable))
	if !slices.Equal(mismatched, []string{"business.company_register_date"}) || len(unverifiable) != 0 {
		t.Errorf("seq 2 的比對欄位 mismatched=%v unverifiable=%v", mismatched, unverifiable)
	}
	var required []string
	must(t, d.Pool().QueryRow(ctx, "SELECT required_fields FROM seller.kyc_reviews").Scan(&required))
	if !slices.Equal(required, []string{"business.tax_id"}) {
		t.Errorf("退回要補的欄位 %v，預期只剩 business.tax_id", required)
	}
	var columns int
	must(t, d.Pool().QueryRow(ctx, "SELECT count(*) FROM information_schema.columns WHERE table_schema = 'seller' AND table_name = 'kyc_applications' AND column_name = 'company_type'").Scan(&columns))
	if columns != 0 {
		t.Error("kyc_applications.company_type 應已刪除")
	}
	if _, err := d.Pool().Exec(ctx, "UPDATE seller.kyc_registration_checks SET mismatched_fields = ARRAY['business.company_type'] WHERE seq = 2"); err == nil {
		t.Error("比對欄位不可再出現 business.company_type")
	}
}

func TestContactToStoreMigrationDropsTheOldCopiesAndTightensTheChecks(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t)
	files, err := fs.Glob(Migrations(), "*.sql")
	must(t, err)
	at := slices.IndexFunc(files, func(name string) bool { return strings.HasSuffix(name, "_seller_contact_to_store.sql") })
	if at < 0 {
		t.Fatalf("找不到 seller_contact_to_store 的 migration：%v", files)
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
	exec("INSERT INTO seller.stores (store_code, account_id, store_name, created_at, updated_at) VALUES (2600000301, 701, 'x', now(), now())")
	exec(`INSERT INTO seller.kyc_applications (application_id, store_id, status, seller_type, real_name, contact_email, contact_phone, created_at, updated_at)
		SELECT '0199bbbb-0000-7000-8000-000000000001', store_id, 'CANCELLED', 'INDIVIDUAL', '王小明', 'app@example.com', '0911111111', now(), now()
		FROM seller.stores WHERE store_code = 2600000301`)
	exec(`INSERT INTO seller.payuni_registrations (store_id, mer_id, application_id, contact_name, contact_mobile, mer_email, mer_tel, created_at, updated_at)
		SELECT store_id, 'HAWK2600000301', '0199bbbb-0000-7000-8000-000000000001', '副本', '0922222222', 'reg@example.com', '0299999999', now(), now()
		FROM seller.stores WHERE store_code = 2600000301`)
	exec(`INSERT INTO seller.kyc_reviews (review_id, application_id, action, reviewer_admin_id, reason, required_fields, decided_at)
		VALUES (uuidv7(), '0199bbbb-0000-7000-8000-000000000001', 'REJECT', 1, '補件', ARRAY['contact_email', 'real_name', 'contact_phone'], now())`)

	exec(body(files[at]))

	var name, mobile, email *string
	must(t, d.Pool().QueryRow(ctx, "SELECT contact_name, contact_mobile, support_email FROM seller.stores WHERE store_code = 2600000301").Scan(&name, &mobile, &email))
	if name != nil || mobile != nil || email != nil {
		t.Errorf("店家的新欄位應該是 NULL：%v %v %v", name, mobile, email)
	}
	var required []string
	must(t, d.Pool().QueryRow(ctx, "SELECT required_fields FROM seller.kyc_reviews").Scan(&required))
	if !slices.Equal(required, []string{"real_name"}) {
		t.Errorf("退回要補的欄位 %v，預期只剩 real_name", required)
	}
	var columns int
	must(t, d.Pool().QueryRow(ctx, `SELECT count(*) FROM information_schema.columns WHERE table_schema = 'seller' AND (
		(table_name = 'kyc_applications' AND column_name IN ('contact_email', 'contact_phone')) OR
		(table_name = 'payuni_registrations' AND column_name IN ('contact_name', 'contact_mobile', 'contact_tel', 'mer_email', 'mer_tel', 'version')))`).Scan(&columns))
	if columns != 0 {
		t.Errorf("舊的聯絡欄位還在：%d 欄", columns)
	}
	for name, q := range map[string]string{
		"聯絡人超過 20 字":  "UPDATE seller.stores SET contact_name = repeat('字', 21) WHERE store_code = 2600000301",
		"聯絡手機是市話":     "UPDATE seller.stores SET contact_mobile = '0229010572' WHERE store_code = 2600000301",
		"客服信箱沒有網域":    "UPDATE seller.stores SET support_email = 'user@localhost' WHERE store_code = 2600000301",
		"客服信箱超過 50 字": "UPDATE seller.stores SET support_email = repeat('a', 42) || '@example.com' WHERE store_code = 2600000301",
	} {
		if _, err := d.Pool().Exec(ctx, q); err == nil {
			t.Errorf("%s：新的 CHECK 沒有擋下", name)
		}
	}
	exec("UPDATE seller.stores SET support_email = repeat('a', 38) || '@example.com' WHERE store_code = 2600000301")
}

func TestKYCReviewIssuesMigrationKeepsReviewsAndDropsRequiredFields(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t)
	files, err := fs.Glob(Migrations(), "*.sql")
	must(t, err)
	at := slices.IndexFunc(files, func(name string) bool { return strings.HasSuffix(name, "_kyc_review_issues.sql") })
	if at < 1 {
		t.Fatalf("找不到 kyc_review_issues 的 migration：%v", files)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := d.Pool().Exec(ctx, sql, args...)
		must(t, err)
	}
	for _, name := range files[:at] {
		raw, err := fs.ReadFile(Migrations(), name)
		must(t, err)
		exec(string(raw))
	}
	exec("INSERT INTO seller.stores (store_code, account_id, store_name, created_at, updated_at) VALUES (2600000401, 801, 'x', now(), now())")
	exec(`INSERT INTO seller.kyc_applications (application_id, store_id, status, seller_type, real_name, created_at, updated_at)
		SELECT '0199cccc-0000-7000-8000-000000000001', store_id, 'DRAFT', 'INDIVIDUAL', '王小明', now(), now()
		FROM seller.stores WHERE store_code = 2600000401`)
	exec(`INSERT INTO seller.kyc_reviews (review_id, application_id, action, reviewer_admin_id, reason, required_fields, decided_at)
		VALUES ('0199cccc-0000-7000-8000-000000000002', '0199cccc-0000-7000-8000-000000000001', 'REJECT', 1, '補件', ARRAY['bank_book'], now())`)

	raw, err := fs.ReadFile(Migrations(), files[at])
	must(t, err)
	exec(string(raw))

	var reason string
	var note *string
	must(t, d.Pool().QueryRow(ctx, "SELECT reason, internal_note FROM seller.kyc_reviews").Scan(&reason, &note))
	if reason != "補件" || note != nil {
		t.Errorf("審核紀錄 reason=%q internal_note=%v", reason, note)
	}
	var columns, issues int
	must(t, d.Pool().QueryRow(ctx, "SELECT count(*) FROM information_schema.columns WHERE table_schema = 'seller' AND table_name = 'kyc_reviews' AND column_name = 'required_fields'").Scan(&columns))
	must(t, d.Pool().QueryRow(ctx, "SELECT count(*) FROM seller.kyc_review_issues").Scan(&issues))
	if columns != 0 || issues != 0 {
		t.Errorf("required_fields 欄位 %d 個、問題 %d 筆，預期都是 0", columns, issues)
	}
	exec(`INSERT INTO seller.kyc_review_issues (issue_id, review_id, position, field, code, message)
		VALUES (uuidv7(), '0199cccc-0000-7000-8000-000000000002', 0, 'bank_book', 'MISSING', '請補存摺')`)
}

func TestRegistryDeadlineMigrationBackfillsExistingChecks(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t)
	files, err := fs.Glob(Migrations(), "*.sql")
	must(t, err)
	at := slices.IndexFunc(files, func(name string) bool { return strings.HasSuffix(name, "_kyc_registry_deadline.sql") })
	if at < 0 {
		t.Fatalf("找不到 kyc_registry_deadline 的 migration：%v", files)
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
	exec("INSERT INTO seller.stores (store_code, account_id, store_name, created_at, updated_at) VALUES (2600000300, 900, 'x', now(), now())")
	exec(`INSERT INTO seller.kyc_applications (
			application_id, store_id, status, seller_type, real_name, english_name, bank_name, bank_code, bank_account_enc, bank_account_hash,
			bank_account_hash_key, id_card_no_enc, id_card_hash, id_card_hash_key,
			submitted_at, submission_seq, created_at, updated_at)
		SELECT uuidv7(), store_id, 'SUBMITTED', 'INDIVIDUAL', '王小明', 'Wang', '臺灣銀行', '004', '\x01', decode(repeat('ab', 32), 'hex'),
			'k', '\x02', decode(repeat('cd', 32), 'hex'), 'k', now(), 1, now(), now()
		FROM seller.stores WHERE store_code = 2600000300`)
	exec(`INSERT INTO seller.kyc_registration_checks (check_id, application_id, seq, request_kind, requested_at, submission_seq)
		SELECT uuidv7(), application_id, 1, 'SUBMIT', timestamptz '2026-10-01 00:00:00+00', 1 FROM seller.kyc_applications`)
	exec(`INSERT INTO seller.kyc_registration_checks (check_id, application_id, seq, request_kind, requested_at, submission_seq, outcome, queried_at)
		SELECT uuidv7(), application_id, 2, 'SUBMIT', timestamptz '2026-10-02 00:00:00+00', 1, 'UNAVAILABLE', timestamptz '2026-10-02 00:10:00+00' FROM seller.kyc_applications`)
	exec(body(files[at]))
	var wrong int
	must(t, d.Pool().QueryRow(ctx, "SELECT count(*) FROM seller.kyc_registration_checks WHERE deadline_at <> requested_at + interval '15 minutes'").Scan(&wrong))
	if wrong != 0 {
		t.Errorf("%d 列的 deadline_at 不是 requested_at 加 15 分鐘", wrong)
	}
	if _, err := d.Pool().Exec(ctx, `INSERT INTO seller.kyc_registration_checks (check_id, application_id, seq, request_kind, requested_at, submission_seq)
		SELECT uuidv7(), application_id, 3, 'SUBMIT', now(), 1 FROM seller.kyc_applications`); err == nil {
		t.Error("沒有 deadline_at 的插入必須被擋下")
	}
	if _, err := d.Pool().Exec(ctx, `INSERT INTO seller.kyc_registration_checks (check_id, application_id, seq, request_kind, requested_at, deadline_at, submission_seq)
		SELECT uuidv7(), application_id, 3, 'SUBMIT', now(), now(), 1 FROM seller.kyc_applications`); err == nil {
		t.Error("deadline_at 必須晚於 requested_at")
	}
	var index string
	must(t, d.Pool().QueryRow(ctx, "SELECT indexdef FROM pg_indexes WHERE schemaname = 'seller' AND indexname = 'kyc_registration_checks_pending'").Scan(&index))
	if !strings.Contains(index, "deadline_at") || !strings.Contains(index, "PENDING") {
		t.Errorf("index=%s", index)
	}
}

func TestViolationNotesRevisionsMigrationBackfillsFromTheChangeRecords(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t)
	files, err := fs.Glob(Migrations(), "*.sql")
	must(t, err)
	at := slices.IndexFunc(files, func(name string) bool { return strings.HasSuffix(name, "_seller_violation_notes_revisions.sql") })
	if at < 0 {
		t.Fatalf("找不到 seller_violation_notes_revisions 的 migration：%v", files)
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
	ts := func(day, hour int) time.Time { return time.Date(2026, 10, day, hour, 0, 0, 0, time.UTC) }
	ids := map[string]uuid.UUID{}
	violation := func(name string, store int64, version int64, description, statement string, endsAt time.Time, appeal string) {
		t.Helper()
		id := uuid.NewV7()
		ids[name] = id
		exec("INSERT INTO seller.stores (store_code, account_id, store_name, created_at, updated_at) VALUES ($1, $2, 'x', now(), now())", 2700000000+store, 700+store)
		exec(`INSERT INTO seller.violations (id, store_id, category, severity, penalty, description, statement_to_seller, version, created_by_admin_id, created_at, updated_at)
			SELECT $1, store_id, 'FRAUD', 'HIGH', 'SUSPENSION', $2, $3, $4, 5, $5, $5 FROM seller.stores WHERE store_code = $6`,
			id, description, statement, version, ts(1, 0), 2700000000+store)
		exec(`INSERT INTO seller.suspensions (suspension_id, store_id, suspended_by_admin_id, suspended_at, source, violation_id, ends_at)
			SELECT uuidv7(), store_id, 5, $2, 'VIOLATION', $1, $3 FROM seller.stores WHERE store_code = $4`, id, ts(1, 0), endsAt, 2700000000+store)
		switch appeal {
		case "PENDING":
			exec("UPDATE seller.violations SET appeal_status = 'PENDING', appeal_reason = 'r', appeal_submitted_at = $2 WHERE id = $1", id, ts(3, 0))
		case "REJECTED":
			exec(`UPDATE seller.violations SET appeal_status = 'REJECTED', appeal_reason = 'r', appeal_submitted_at = $2, appeal_decision_reason = 'no',
				appeal_decided_by_admin_id = 6, appeal_decided_at = $3 WHERE id = $1`, id, ts(3, 0), ts(4, 0))
		case "REJECTED_THEN_REVOKED":
			exec(`UPDATE seller.violations SET appeal_status = 'REJECTED', appeal_reason = 'r', appeal_submitted_at = $2, appeal_decision_reason = 'no',
				appeal_decided_by_admin_id = 6, appeal_decided_at = $3, status = 'REVOKED', revoked_reason = 'OTHER', revoked_by_admin_id = 6, revoked_at = $4
				WHERE id = $1`, id, ts(3, 0), ts(4, 0), ts(6, 0))
		case "ACCEPTED":
			exec(`UPDATE seller.violations SET appeal_status = 'ACCEPTED', appeal_reason = 'r', appeal_submitted_at = $2, appeal_decision_reason = 'yes',
				appeal_decided_by_admin_id = 6, appeal_decided_at = $3, status = 'REVOKED', revoked_reason = 'APPEAL_ACCEPTED', revoked_by_admin_id = 6, revoked_at = $3
				WHERE id = $1`, id, ts(3, 0), ts(4, 0))
		case "REVOKED_NO_APPEAL":
			exec(`UPDATE seller.violations SET status = 'REVOKED', revoked_reason = 'OTHER', revoked_by_admin_id = 6, revoked_at = $2 WHERE id = $1`, id, ts(6, 0))
		}
	}
	change := func(name string, version int64, admin int64, changedAt time.Time, descriptionBefore, statementBefore *string, endsBefore, endsAfter *time.Time) {
		t.Helper()
		exec(`INSERT INTO seller.violation_changes (change_id, violation_id, version, admin_id, changed_at, description_before, statement_before, ends_at_before, ends_at_after)
			VALUES (uuidv7(), $1, $2, $3, $4, $5, $6, $7, $8)`, ids[name], version, admin, changedAt, descriptionBefore, statementBefore, endsBefore, endsAfter)
	}
	text := func(s string) *string { return &s }
	pt := func(v time.Time) *time.Time { return &v }
	e0, e1 := ts(20, 0), ts(25, 0)

	violation("never", 1, 1, "d0", "s0", e0, "")
	violation("before", 2, 4, "d1", "s1", e1, "PENDING")
	change("before", 2, 11, ts(2, 1), nil, text("s0"), pt(e0), pt(e1))
	change("before", 3, 12, ts(2, 2), text("d0"), nil, nil, nil)
	violation("after", 3, 6, "d2", "s2", e1, "REJECTED")
	change("after", 2, 11, ts(2, 1), nil, text("s0"), nil, nil)
	change("after", 5, 13, ts(5, 1), nil, text("s1"), pt(e0), pt(e1))
	change("after", 6, 14, ts(5, 2), text("d0"), nil, nil, nil)
	violation("notes", 4, 3, "d2", "s0", e0, "")
	change("notes", 2, 15, ts(2, 3), text("d0"), nil, nil, nil)
	change("notes", 3, 16, ts(2, 4), text("d1"), nil, nil, nil)
	violation("revoked", 5, 5, "d0", "s1", e0, "REJECTED_THEN_REVOKED")
	change("revoked", 2, 11, ts(2, 1), nil, text("s0"), nil, nil)

	violation("accepted", 6, 4, "d0", "s1", e0, "ACCEPTED")
	change("accepted", 2, 11, ts(2, 1), nil, text("s0"), nil, nil)
	violation("direct", 7, 3, "d0", "s1", e0, "REVOKED_NO_APPEAL")
	change("direct", 2, 11, ts(2, 1), nil, text("s0"), nil, nil)

	exec(body(files[at]))

	type revision struct {
		n         int32
		statement string
		ends      time.Time
		admin     int64
		at        time.Time
	}
	type note struct {
		body  string
		admin int64
		at    time.Time
	}
	for name, want := range map[string]struct {
		current int32
		appeal  *int32
		revs    []revision
		notes   []note
	}{
		"never": {1, nil, []revision{{1, "s0", e0, 5, ts(1, 0)}}, []note{{"d0", 5, ts(1, 0)}}},
		"before": {2, ptr(int32(2)),
			[]revision{{1, "s0", e0, 5, ts(1, 0)}, {2, "s1", e1, 11, ts(2, 1)}},
			[]note{{"d0", 5, ts(1, 0)}, {"d1", 12, ts(2, 2)}}},
		"after": {3, ptr(int32(2)),
			[]revision{{1, "s0", e0, 5, ts(1, 0)}, {2, "s1", e0, 11, ts(2, 1)}, {3, "s2", e1, 13, ts(5, 1)}},
			[]note{{"d0", 5, ts(1, 0)}, {"d2", 14, ts(5, 2)}}},
		"notes": {1, nil, []revision{{1, "s0", e0, 5, ts(1, 0)}},
			[]note{{"d0", 5, ts(1, 0)}, {"d1", 15, ts(2, 3)}, {"d2", 16, ts(2, 4)}}},
		"revoked":  {2, ptr(int32(2)), []revision{{1, "s0", e0, 5, ts(1, 0)}, {2, "s1", e0, 11, ts(2, 1)}}, []note{{"d0", 5, ts(1, 0)}}},
		"accepted": {2, ptr(int32(2)), []revision{{1, "s0", e0, 5, ts(1, 0)}, {2, "s1", e0, 11, ts(2, 1)}}, []note{{"d0", 5, ts(1, 0)}}},
		"direct":   {2, nil, []revision{{1, "s0", e0, 5, ts(1, 0)}, {2, "s1", e0, 11, ts(2, 1)}}, []note{{"d0", 5, ts(1, 0)}}},
	} {
		id := ids[name]
		var current int32
		var appeal *int32
		must(t, d.Pool().QueryRow(ctx, "SELECT current_revision, appeal_revision FROM seller.violations WHERE id = $1", id).Scan(&current, &appeal))
		if current != want.current || (appeal == nil) != (want.appeal == nil) || (appeal != nil && *appeal != *want.appeal) {
			t.Errorf("%s：current=%d appeal=%v，預期 %d %v", name, current, appeal, want.current, want.appeal)
		}
		rows, err := d.Pool().Query(ctx, "SELECT revision, statement_to_seller, sanction_ends_at, admin_id, created_at FROM seller.violation_revisions WHERE violation_id = $1 ORDER BY revision", id)
		must(t, err)
		var gotRevs []revision
		for rows.Next() {
			var r revision
			must(t, rows.Scan(&r.n, &r.statement, &r.ends, &r.admin, &r.at))
			r.ends, r.at = r.ends.UTC(), r.at.UTC()
			gotRevs = append(gotRevs, r)
		}
		must(t, rows.Err())
		if !slices.Equal(gotRevs, want.revs) {
			t.Errorf("%s 的版本：\n got %+v\nwant %+v", name, gotRevs, want.revs)
		}
		rows, err = d.Pool().Query(ctx, "SELECT body, admin_id, created_at FROM seller.violation_notes WHERE violation_id = $1 ORDER BY created_at, note_id", id)
		must(t, err)
		var gotNotes []note
		for rows.Next() {
			var n note
			must(t, rows.Scan(&n.body, &n.admin, &n.at))
			n.at = n.at.UTC()
			gotNotes = append(gotNotes, n)
		}
		must(t, rows.Err())
		if !slices.Equal(gotNotes, want.notes) {
			t.Errorf("%s 的註記：\n got %+v\nwant %+v", name, gotNotes, want.notes)
		}
	}
	var tables int
	must(t, d.Pool().QueryRow(ctx, "SELECT count(*) FROM information_schema.tables WHERE table_schema = 'seller' AND table_name = 'violation_changes'").Scan(&tables))
	if tables != 0 {
		t.Error("violation_changes 應該已經刪除")
	}
}

func TestViolationNotesRevisionsMigrationRefusesVersionsItCannotExplain(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t)
	files, err := fs.Glob(Migrations(), "*.sql")
	must(t, err)
	at := slices.IndexFunc(files, func(name string) bool { return strings.HasSuffix(name, "_seller_violation_notes_revisions.sql") })
	if at < 0 {
		t.Fatalf("找不到 seller_violation_notes_revisions 的 migration：%v", files)
	}
	exec := func(sql string, args ...any) error {
		_, err := d.Pool().Exec(ctx, sql, args...)
		return err
	}
	body := func(name string) string {
		raw, err := fs.ReadFile(Migrations(), name)
		must(t, err)
		return string(raw)
	}
	for _, name := range files[:at] {
		must(t, exec(body(name)))
	}
	at0 := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	ids := map[string]uuid.UUID{}
	violation := func(name string, store, version int64) {
		t.Helper()
		id := uuid.NewV7()
		ids[name] = id
		must(t, exec("INSERT INTO seller.stores (store_code, account_id, store_name, created_at, updated_at) VALUES ($1, $2, 'x', now(), now())", 2800000000+store, 800+store))
		must(t, exec(`INSERT INTO seller.violations (id, store_id, category, severity, penalty, description, statement_to_seller, version, created_by_admin_id, created_at, updated_at)
			SELECT $1, store_id, 'FRAUD', 'HIGH', 'WARNING', 'd', 's', $2, 5, $3, $3 FROM seller.stores WHERE store_code = $4`, id, version, at0, 2800000000+store))
	}
	violation("explained", 1, 2)
	must(t, exec(`INSERT INTO seller.violation_changes (change_id, violation_id, version, admin_id, changed_at, statement_before) VALUES (uuidv7(), $1, 2, 11, $2, 's0')`, ids["explained"], at0))
	violation("gap", 2, 3)
	must(t, exec(`INSERT INTO seller.violation_changes (change_id, violation_id, version, admin_id, changed_at, statement_before) VALUES (uuidv7(), $1, 2, 11, $2, 's0')`, ids["gap"], at0))
	violation("bare", 3, 2)

	err = exec(body(files[at]))
	if err == nil {
		t.Fatal("有無法解釋的版本時 migration 必須失敗")
	}
	for _, want := range []string{ids["gap"].String(), ids["bare"].String()} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("錯誤訊息要列出無法解釋的違規 %s：%v", want, err)
		}
	}
	if strings.Contains(err.Error(), ids["explained"].String()) {
		t.Errorf("解釋得了的違規不該被列出：%v", err)
	}
	var tables int
	must(t, d.Pool().QueryRow(ctx, "SELECT count(*) FROM information_schema.tables WHERE table_schema = 'seller' AND table_name IN ('violation_revisions', 'violation_notes')").Scan(&tables))
	var changes int
	must(t, d.Pool().QueryRow(ctx, "SELECT count(*) FROM seller.violation_changes").Scan(&changes))
	if tables != 0 || changes != 2 {
		t.Errorf("失敗的 migration 不能留下任何東西：tables=%d violation_changes=%d", tables, changes)
	}
}

func beforeMeasuresMigration(t *testing.T) (*db.DB, func() error) {
	t.Helper()
	d := pg.NewDB(t)
	files, err := fs.Glob(Migrations(), "*.sql")
	must(t, err)
	at := slices.IndexFunc(files, func(name string) bool { return strings.HasSuffix(name, "_seller_measures.sql") })
	if at < 1 {
		t.Fatalf("找不到 seller_measures 的 migration：%v", files)
	}
	body := func(name string) string {
		raw, err := fs.ReadFile(Migrations(), name)
		must(t, err)
		return string(raw)
	}
	for _, name := range files[:at] {
		if _, err := d.Pool().Exec(context.Background(), body(name)); err != nil {
			t.Fatal(err)
		}
	}
	return d, func() error {
		_, err := d.Pool().Exec(context.Background(), body(files[at]))
		return err
	}
}

type legacyViolation struct {
	name, penalty, status string
	storeID               int64
	version               int64
	revision              int32
	escalated             bool
	revokedReason         string
	appeal                string
	appealRevision        int32
	decisionReason        *string
	sanctionEnds          *time.Time
	sanctionLifted        bool
	statements            []string
	endsPerRevision       []*time.Time
	evidence              int
	identities            int
}

func insertLegacyViolation(t *testing.T, d *db.DB, id uuid.UUID, c legacyViolation, at func(day, hour int) time.Time) {
	t.Helper()
	ctx := context.Background()
	tx, err := d.Pool().Begin(ctx)
	must(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := tx.Exec(ctx, sql, args...)
		must(t, err)
	}
	severity, escalatedFrom := "LOW", (*string)(nil)
	if c.escalated {
		severity, escalatedFrom = "HIGH", ptr("MEDIUM")
	}
	var revoked, revokedBy, revokedAt any
	if c.revokedReason != "" {
		revoked, revokedBy, revokedAt = c.revokedReason, int64(6), at(6, 0)
	}
	var appealStatus, appealReason, appealSubmitted, appealDecided, appealDecidedBy, appealRevision, decision any
	if c.appeal != "" {
		appealStatus, appealReason, appealSubmitted, appealRevision = c.appeal, "我的申訴", at(3, 0), c.appealRevision
		if c.appeal != "PENDING" {
			appealDecided, appealDecidedBy = at(4, 0), int64(6)
			decision = c.decisionReason
		}
	}
	exec(`INSERT INTO seller.violations (id, store_id, category, severity, escalated_from, penalty, status, version, current_revision, created_by_admin_id, created_at, updated_at,
		revoked_reason, revoked_by_admin_id, revoked_at, appeal_status, appeal_reason, appeal_submitted_at, appeal_decision_reason, appeal_decided_by_admin_id, appeal_decided_at, appeal_revision)
		VALUES ($1, $2, 'FRAUD', $3, $4, $5, $6, $7, $8, 5, $9, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)`,
		id, c.storeID, severity, escalatedFrom, c.penalty, c.status, c.version, c.revision, at(1, 0),
		revoked, revokedBy, revokedAt, appealStatus, appealReason, appealSubmitted, decision, appealDecidedBy, appealDecided, appealRevision)
	for i, statement := range c.statements {
		exec(`INSERT INTO seller.violation_revisions (violation_id, revision, statement_to_seller, sanction_ends_at, admin_id, created_at) VALUES ($1, $2, $3, $4, $5, $6)`,
			id, i+1, statement, c.endsPerRevision[i], int64(5+i), at(1+i, 1))
	}
	exec(`INSERT INTO seller.violation_notes (note_id, violation_id, admin_id, body, created_at) VALUES (uuidv7(), $1, 5, $2, $3)`, id, "內部註記 "+c.name, at(1, 2))
	var suspensionID uuid.UUID
	if c.penalty == "SUSPENSION" {
		suspensionID = uuid.NewV7()
		var lifted, liftedBy any
		if c.sanctionLifted {
			lifted, liftedBy = at(6, 0), int64(6)
		}
		exec(`INSERT INTO seller.suspensions (suspension_id, store_id, account_id, source, violation_id, suspended_by_admin_id, suspended_at, ends_at, lifted_at, lifted_by_admin_id)
			SELECT $1, $2, account_id, 'VIOLATION', $3, 5, $4, $5, $6, $7 FROM seller.stores WHERE store_id = $2`, suspensionID, c.storeID, id, at(1, 0), c.sanctionEnds, lifted, liftedBy)
		for i := range c.identities {
			exec(`INSERT INTO seller.suspension_identities (suspension_id, kind, key_id, hash) VALUES ($1, $2, 'k1', decode(repeat($3, 32), 'hex'))`,
				suspensionID, []string{"ID_CARD", "BANK_ACCOUNT", "TAX_ID"}[i], fmt.Sprintf("%02x", i+1))
		}
	}
	for i := range c.evidence {
		exec(`INSERT INTO seller.appeal_evidence (violation_id, position, asset_id, object_key) VALUES ($1, $2, $3, $4)`, id, i, fmt.Sprintf("asset-%d", i), fmt.Sprintf("secure/%d", i))
	}
	if c.evidence > 1 {
		exec(`INSERT INTO seller.evidence_accesses (access_id, violation_id, position, admin_id, accessed_at) VALUES (uuidv7(), $1, 1, 9, $2)`, id, at(5, 0))
	}
	must(t, tx.Commit(ctx))
}

func TestMeasuresMigrationBackfillsViolationsOneToOneWithTheirIDs(t *testing.T) {
	t.Parallel()
	d, apply := beforeMeasuresMigration(t)
	ctx := context.Background()
	at := func(day, hour int) time.Time { return time.Date(2026, 10, day, hour, 0, 0, 0, time.UTC) }
	ends0, ends1 := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2030, 2, 1, 0, 0, 0, 0, time.UTC)
	if _, err := d.Pool().Exec(ctx, "INSERT INTO seller.stores (store_code, account_id, store_name, created_at, updated_at) VALUES (2800000001, 801, 'a', now(), now()), (2800000002, 802, 'b', now(), now())"); err != nil {
		t.Fatal(err)
	}
	var store1, store2 int64
	must(t, d.Pool().QueryRow(ctx, "SELECT store_id FROM seller.stores WHERE store_code = 2800000001").Scan(&store1))
	must(t, d.Pool().QueryRow(ctx, "SELECT store_id FROM seller.stores WHERE store_code = 2800000002").Scan(&store2))
	if _, err := d.Pool().Exec(ctx, "INSERT INTO seller.suspension_periods (store_id, started_at) VALUES ($1, $2)", store2, at(1, 0)); err != nil {
		t.Fatal(err)
	}
	cases := []legacyViolation{
		{name: "warning", penalty: "WARNING", status: "ENFORCED", storeID: store1, version: 1, revision: 1, statements: []string{"警告的理由"}, endsPerRevision: []*time.Time{nil}},
		{name: "active", penalty: "SUSPENSION", status: "ENFORCED", storeID: store1, version: 3, revision: 2, appeal: "PENDING", appealRevision: 2, sanctionEnds: &ends1,
			statements: []string{"第一版", "第二版"}, endsPerRevision: []*time.Time{&ends0, &ends1}, evidence: 2, identities: 2},
		{name: "revoked", penalty: "SUSPENSION", status: "REVOKED", storeID: store2, version: 2, revision: 1, revokedReason: "ADMIN_CORRECTION", sanctionEnds: &ends0, sanctionLifted: true,
			statements: []string{"撤銷的理由"}, endsPerRevision: []*time.Time{&ends0}},
		{name: "accepted", penalty: "SUSPENSION", status: "REVOKED", storeID: store2, version: 3, revision: 1, revokedReason: "APPEAL_ACCEPTED", appeal: "ACCEPTED", appealRevision: 1,
			sanctionEnds: &ends0, sanctionLifted: true, statements: []string{"接受申訴的理由"}, endsPerRevision: []*time.Time{&ends0}},
		{name: "rejected", penalty: "SUSPENSION", status: "ENFORCED", storeID: store2, version: 3, revision: 1, appeal: "REJECTED", appealRevision: 1, decisionReason: ptr("證據不足"),
			sanctionEnds: &ends1, statements: []string{"駁回的理由"}, endsPerRevision: []*time.Time{&ends1}},
		{name: "escalated", penalty: "WARNING", status: "ENFORCED", storeID: store2, version: 1, revision: 1, escalated: true, statements: []string{"升級的理由"}, endsPerRevision: []*time.Time{nil}},
	}
	ids := map[string]uuid.UUID{}
	for _, c := range cases {
		ids[c.name] = uuid.NewV7()
		insertLegacyViolation(t, d, ids[c.name], c, at)
	}
	must(t, apply())

	for _, c := range cases {
		id := ids[c.name]
		var kind, basis, status string
		var lead, origin uuid.UUID
		var version int64
		var current int32
		var account, findingAccount int64
		var createdAt, updatedAt time.Time
		var revoked *string
		var reviewBy, riskGround *string
		must(t, d.Pool().QueryRow(ctx, `SELECT m.kind, m.basis, m.status, m.lead_finding_id, m.version, m.current_revision, m.account_id, m.created_at, m.updated_at, m.revoked_reason, m.review_by::text, m.risk_ground,
			v.origin_measure_id, v.account_id FROM seller.measures m JOIN seller.violations v ON v.id = m.id WHERE m.id = $1`, id).
			Scan(&kind, &basis, &status, &lead, &version, &current, &account, &createdAt, &updatedAt, &revoked, &reviewBy, &riskGround, &origin, &findingAccount))
		if kind != c.penalty || basis != "VIOLATION" || status != c.status || lead != id || origin != id || version != c.version || current != c.revision ||
			!createdAt.Equal(at(1, 0)) || !updatedAt.Equal(at(1, 0)) || reviewBy != nil || riskGround != nil || account != findingAccount || (c.revokedReason == "") != (revoked == nil) ||
			(revoked != nil && *revoked != c.revokedReason) {
			t.Errorf("%s：kind=%s basis=%s status=%s lead=%v origin=%v version=%d revision=%d account=%d/%d revoked=%v", c.name, kind, basis, status, lead, origin, version, current, account, findingAccount, revoked)
		}
		if n := countOf(t, d, "SELECT count(*) FROM seller.measure_findings WHERE measure_id = $1 AND violation_id = $1", id); n != 1 {
			t.Errorf("%s：measure_findings=%d", c.name, n)
		}
		last := len(c.statements) - 1
		var currentStatement string
		var currentEnds *time.Time
		must(t, d.Pool().QueryRow(ctx, "SELECT statement_to_seller, ends_at FROM seller.measures WHERE id = $1", id).Scan(&currentStatement, &currentEnds))
		if currentStatement != c.statements[last] || (currentEnds == nil) != (c.endsPerRevision[last] == nil) || (currentEnds != nil && !currentEnds.Equal(*c.endsPerRevision[last])) {
			t.Errorf("%s：measures 的目前值 %s %v 不是最後一版 %s %v", c.name, currentStatement, currentEnds, c.statements[last], c.endsPerRevision[last])
		}
		rows, err := d.Pool().Query(ctx, "SELECT revision, statement_to_seller, ends_at FROM seller.measure_revisions WHERE measure_id = $1 ORDER BY revision", id)
		must(t, err)
		i := 0
		for rows.Next() {
			var n int32
			var statement string
			var ends *time.Time
			must(t, rows.Scan(&n, &statement, &ends))
			if int(n) != i+1 || statement != c.statements[i] || (ends == nil) != (c.endsPerRevision[i] == nil) || (ends != nil && !ends.Equal(*c.endsPerRevision[i])) {
				t.Errorf("%s 第 %d 版：%s %v", c.name, n, statement, ends)
			}
			i++
		}
		rows.Close()
		if i != len(c.statements) {
			t.Errorf("%s：版本數 %d", c.name, i)
		}
		if n := countOf(t, d, "SELECT count(*) FROM seller.measure_notes WHERE measure_id = $1 AND body = $2", id, "內部註記 "+c.name); n != 1 {
			t.Errorf("%s：註記=%d", c.name, n)
		}
		var state, reason string
		var decisionReason *string
		var decidedBy *int64
		var revision int32
		err = d.Pool().QueryRow(ctx, "SELECT state, reason, decision_reason, decided_by_admin_id, revision FROM seller.measure_requests WHERE id = $1 AND measure_id = $1 AND kind = 'APPEAL'", id).Scan(&state, &reason, &decisionReason, &decidedBy, &revision)
		if c.appeal == "" {
			if err == nil {
				t.Errorf("%s：沒有申訴卻有請求", c.name)
			}
			continue
		}
		must(t, err)
		want := c.decisionReason
		if c.appeal == "ACCEPTED" {
			want = ptr("（裁定時未記錄理由）")
		}
		if state != c.appeal || reason != "我的申訴" || revision != c.appealRevision || (want == nil) != (decisionReason == nil) || (want != nil && *want != *decisionReason) {
			t.Errorf("%s：請求 state=%s reason=%s revision=%d decision=%v", c.name, state, reason, revision, decisionReason)
		}
		if c.appeal == "PENDING" && decidedBy != nil || c.appeal != "PENDING" && (decidedBy == nil || *decidedBy != 6) {
			t.Errorf("%s：裁定者=%v", c.name, decidedBy)
		}
	}
	active := ids["active"]
	if n := countOf(t, d, "SELECT count(*) FROM seller.measure_request_evidence WHERE request_id = $1", active); n != 2 {
		t.Errorf("佐證改掛請求：%d", n)
	}
	if n := countOf(t, d, "SELECT count(*) FROM seller.evidence_accesses WHERE request_id = $1 AND position = 1 AND admin_id = 9", active); n != 1 {
		t.Errorf("讀取紀錄改指請求：%d", n)
	}
	if n := countOf(t, d, "SELECT count(*) FROM seller.measure_identities WHERE measure_id = $1", active); n != 2 {
		t.Errorf("身分快照改掛措施：%d", n)
	}
	if n := countOf(t, d, "SELECT count(*) FROM seller.suspension_periods WHERE store_id = $1 AND ended_at IS NULL", store2); n != 1 {
		t.Errorf("停權期間不動：%d", n)
	}
	if n := countOf(t, d, `SELECT count(*) FROM seller.measures m
		WHERE m.status = 'ENFORCED' AND m.kind = 'SUSPENSION' AND m.created_at <= now() AND (m.ends_at IS NULL OR m.ends_at > now())`); n != 2 {
		t.Errorf("生效中的停權=%d，預期 active 與 rejected", n)
	}
	for _, table := range []string{"suspensions", "suspension_identities", "violation_revisions", "violation_notes", "appeal_evidence"} {
		if n := countOf(t, d, "SELECT count(*) FROM information_schema.tables WHERE table_schema = 'seller' AND table_name = $1", table); n != 0 {
			t.Errorf("舊的表 %s 還在", table)
		}
	}
	if n := countOf(t, d, "SELECT count(*) FROM information_schema.columns WHERE table_schema = 'seller' AND table_name = 'violations' AND column_name IN ('penalty', 'version', 'current_revision', 'appeal_status', 'appeal_reason')"); n != 0 {
		t.Errorf("violations 還留著措施與申訴的欄位：%d", n)
	}
}

func countOf(t *testing.T, d *db.DB, sql string, args ...any) int64 {
	t.Helper()
	var n int64
	must(t, d.Pool().QueryRow(context.Background(), sql, args...).Scan(&n))
	return n
}

func TestMeasuresMigrationRefusesAdminSuspensionRowsAndListsTheirIDs(t *testing.T) {
	t.Parallel()
	d, apply := beforeMeasuresMigration(t)
	ctx := context.Background()
	at := func(day, hour int) time.Time { return time.Date(2026, 10, day, hour, 0, 0, 0, time.UTC) }
	if _, err := d.Pool().Exec(ctx, "INSERT INTO seller.stores (store_code, account_id, store_name, created_at, updated_at) VALUES (2800000011, 811, 'a', now(), now())"); err != nil {
		t.Fatal(err)
	}
	var storeID int64
	must(t, d.Pool().QueryRow(ctx, "SELECT store_id FROM seller.stores WHERE store_code = 2800000011").Scan(&storeID))
	active, lifted := uuid.NewV7(), uuid.NewV7()
	for _, row := range []struct {
		id     uuid.UUID
		lifted bool
	}{{active, false}, {lifted, true}} {
		var liftedAt, liftedBy any
		if row.lifted {
			liftedAt, liftedBy = at(3, 0), int64(6)
		}
		if _, err := d.Pool().Exec(ctx, `INSERT INTO seller.suspensions (suspension_id, store_id, account_id, source, reason, suspended_by_admin_id, suspended_at, lifted_at, lifted_by_admin_id)
			VALUES ($1, $2, 811, 'ADMIN', 'POLICY_VIOLATION', 5, $3, $4, $5)`, row.id, storeID, at(1, 0), liftedAt, liftedBy); err != nil {
			t.Fatal(err)
		}
	}
	err := apply()
	if err == nil || !strings.Contains(err.Error(), active.String()) || !strings.Contains(err.Error(), lifted.String()) {
		t.Fatalf("migration 要失敗並列出每一個管理員停權列的 ID：%v", err)
	}
	if countOf(t, d, "SELECT count(*) FROM information_schema.tables WHERE table_schema = 'seller' AND table_name = 'measures'") != 0 ||
		countOf(t, d, "SELECT count(*) FROM seller.suspensions") != 2 {
		t.Fatal("失敗的 migration 不能留下任何改動")
	}
	if _, err := d.Pool().Exec(ctx, "DELETE FROM seller.suspensions"); err != nil {
		t.Fatal(err)
	}
	if err := apply(); err != nil {
		t.Fatalf("清掉管理員停權列之後可以重跑：%v", err)
	}
}

func TestMeasuresMigrationRefusesViolationsWhoseSanctionDoesNotMatch(t *testing.T) {
	t.Parallel()
	d, apply := beforeMeasuresMigration(t)
	ctx := context.Background()
	at := func(day, hour int) time.Time { return time.Date(2026, 10, day, hour, 0, 0, 0, time.UTC) }
	ends0, ends1 := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2030, 2, 1, 0, 0, 0, 0, time.UTC)
	if _, err := d.Pool().Exec(ctx, "INSERT INTO seller.stores (store_code, account_id, store_name, created_at, updated_at) VALUES (2800000021, 821, 'a', now(), now())"); err != nil {
		t.Fatal(err)
	}
	var storeID int64
	must(t, d.Pool().QueryRow(ctx, "SELECT store_id FROM seller.stores WHERE store_code = 2800000021").Scan(&storeID))
	good := uuid.NewV7()
	insertLegacyViolation(t, d, good, legacyViolation{name: "good", penalty: "SUSPENSION", status: "ENFORCED", storeID: storeID, version: 1, revision: 1,
		sanctionEnds: &ends0, statements: []string{"x"}, endsPerRevision: []*time.Time{&ends0}}, at)
	bad := map[string]uuid.UUID{"結束時間不一致": uuid.NewV7(), "撤銷了卻沒解除": uuid.NewV7(), "停權沒有處分": uuid.NewV7(), "警告卻有處分": uuid.NewV7(), "停權沒有結束時間": uuid.NewV7()}
	insertLegacyViolation(t, d, bad["結束時間不一致"], legacyViolation{name: "a", penalty: "SUSPENSION", status: "ENFORCED", storeID: storeID, version: 1, revision: 1,
		sanctionEnds: &ends1, statements: []string{"x"}, endsPerRevision: []*time.Time{&ends0}}, at)
	insertLegacyViolation(t, d, bad["撤銷了卻沒解除"], legacyViolation{name: "b", penalty: "SUSPENSION", status: "REVOKED", revokedReason: "OTHER", storeID: storeID, version: 2, revision: 1,
		sanctionEnds: &ends0, statements: []string{"x"}, endsPerRevision: []*time.Time{&ends0}}, at)
	insertLegacyViolation(t, d, bad["停權沒有處分"], legacyViolation{name: "c", penalty: "WARNING", status: "ENFORCED", storeID: storeID, version: 1, revision: 1,
		statements: []string{"x"}, endsPerRevision: []*time.Time{nil}}, at)
	if _, err := d.Pool().Exec(ctx, "UPDATE seller.violations SET penalty = 'SUSPENSION' WHERE id = $1", bad["停權沒有處分"]); err != nil {
		t.Fatal(err)
	}
	insertLegacyViolation(t, d, bad["警告卻有處分"], legacyViolation{name: "d", penalty: "SUSPENSION", status: "ENFORCED", storeID: storeID, version: 1, revision: 1,
		sanctionEnds: &ends0, statements: []string{"x"}, endsPerRevision: []*time.Time{&ends0}}, at)
	if _, err := d.Pool().Exec(ctx, "UPDATE seller.violations SET penalty = 'WARNING' WHERE id = $1", bad["警告卻有處分"]); err != nil {
		t.Fatal(err)
	}
	insertLegacyViolation(t, d, bad["停權沒有結束時間"], legacyViolation{name: "e", penalty: "SUSPENSION", status: "ENFORCED", storeID: storeID, version: 1, revision: 1,
		sanctionEnds: &ends0, statements: []string{"x"}, endsPerRevision: []*time.Time{nil}}, at)
	err := apply()
	if err == nil {
		t.Fatal("對不上的違規必須讓 migration 失敗")
	}
	for name, id := range bad {
		if !strings.Contains(err.Error(), id.String()) {
			t.Errorf("%s：錯誤沒有列出 %s：%v", name, id, err)
		}
	}
	if strings.Contains(err.Error(), good.String()) {
		t.Errorf("一致的違規不該被列出：%v", err)
	}
	if countOf(t, d, "SELECT count(*) FROM information_schema.tables WHERE table_schema = 'seller' AND table_name = 'measures'") != 0 {
		t.Fatal("失敗的 migration 不能留下任何改動")
	}
}

func TestMeasuresMigrationRefusesWarningWhoseCurrentRevisionHasAnEndTime(t *testing.T) {
	t.Parallel()
	d, apply := beforeMeasuresMigration(t)
	ctx := context.Background()
	at := func(day, hour int) time.Time { return time.Date(2026, 10, day, hour, 0, 0, 0, time.UTC) }
	ends := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := d.Pool().Exec(ctx, "INSERT INTO seller.stores (store_code, account_id, store_name, created_at, updated_at) VALUES (2800000031, 831, 'a', now(), now())"); err != nil {
		t.Fatal(err)
	}
	var storeID int64
	must(t, d.Pool().QueryRow(ctx, "SELECT store_id FROM seller.stores WHERE store_code = 2800000031").Scan(&storeID))
	good, bad := uuid.NewV7(), uuid.NewV7()
	insertLegacyViolation(t, d, good, legacyViolation{name: "good", penalty: "WARNING", status: "ENFORCED", storeID: storeID, version: 1, revision: 1,
		statements: []string{"x"}, endsPerRevision: []*time.Time{nil}}, at)
	insertLegacyViolation(t, d, bad, legacyViolation{name: "bad", penalty: "WARNING", status: "ENFORCED", storeID: storeID, version: 1, revision: 1,
		statements: []string{"x"}, endsPerRevision: []*time.Time{&ends}}, at)
	if n := countOf(t, d, "SELECT count(*) FROM seller.suspensions WHERE violation_id = $1", bad); n != 0 {
		t.Fatalf("這個案例不該有處分列：%d", n)
	}
	err := apply()
	if err == nil || !strings.Contains(err.Error(), bad.String()) {
		t.Fatalf("警告的目前版本有結束時間必須讓 migration 失敗並列出 ID：%v", err)
	}
	if strings.Contains(err.Error(), good.String()) {
		t.Errorf("一致的警告不該被列出：%v", err)
	}
}

func TestRemediationMigrationBackfillsBasisAndCloseCause(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t)
	files, err := fs.Glob(Migrations(), "*.sql")
	must(t, err)
	at := slices.IndexFunc(files, func(name string) bool { return strings.HasSuffix(name, "_seller_measure_remediation.sql") })
	if at < 1 {
		t.Fatalf("找不到 seller_measure_remediation 的 migration：%v", files)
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
	exec("INSERT INTO seller.stores (store_code, account_id, store_name, created_at, updated_at) VALUES (2600000400, 901, 'x', now(), now())")
	tx, err := d.Pool().Begin(ctx)
	must(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	for _, id := range []string{"00000000-0000-7000-8000-000000000001", "00000000-0000-7000-8000-000000000002"} {
		for _, sql := range []string{
			`INSERT INTO seller.measures (id, account_id, store_id, kind, basis, risk_ground, review_by, statement_to_seller, current_revision, created_by_admin_id, created_at, updated_at)
				SELECT $1::uuid, account_id, store_id, 'SUSPENSION', 'RISK', 'FRAUD', now() + interval '7 days', 's', 1, 1, now() - interval '1 hour', now() - interval '1 hour'
				FROM seller.stores WHERE store_code = 2600000400`,
			`INSERT INTO seller.measure_revisions (measure_id, revision, statement_to_seller, admin_id, created_at) VALUES ($1, 1, 's', 1, now() - interval '1 hour')`,
		} {
			_, err := tx.Exec(ctx, sql, id)
			must(t, err)
		}
	}
	for _, sql := range []string{
		`INSERT INTO seller.violations (id, store_id, account_id, category, severity, status, origin_measure_id, created_by_admin_id, created_at, updated_at)
			SELECT '00000000-0000-7000-8000-000000000003'::uuid, store_id, account_id, 'FRAUD', 'LOW', 'ENFORCED', '00000000-0000-7000-8000-000000000003'::uuid, 1, now() - interval '1 hour', now() - interval '1 hour'
			FROM seller.stores WHERE store_code = 2600000400`,
		`INSERT INTO seller.measures (id, account_id, store_id, kind, basis, lead_finding_id, statement_to_seller, ends_at, current_revision, created_by_admin_id, created_at, updated_at)
			SELECT '00000000-0000-7000-8000-000000000003'::uuid, account_id, store_id, 'SUSPENSION', 'VIOLATION', '00000000-0000-7000-8000-000000000003'::uuid, 's',
			       now() + interval '10 days', 1, 1, now() - interval '1 hour', now() - interval '1 hour'
			FROM seller.stores WHERE store_code = 2600000400`,
		`INSERT INTO seller.measure_findings (measure_id, violation_id) VALUES ('00000000-0000-7000-8000-000000000003', '00000000-0000-7000-8000-000000000003')`,
		`INSERT INTO seller.measure_revisions (measure_id, revision, statement_to_seller, ends_at, admin_id, created_at)
			VALUES ('00000000-0000-7000-8000-000000000003', 1, 's', now() + interval '10 days', 1, now() - interval '1 hour')`,
	} {
		_, err := tx.Exec(ctx, sql)
		must(t, err)
	}
	must(t, tx.Commit(ctx))
	exec(`INSERT INTO seller.measure_requests (id, measure_id, kind, state, reason, revision, submitted_at)
		VALUES (uuidv7(), '00000000-0000-7000-8000-000000000001', 'APPEAL', 'PENDING', 'r', 1, now() - interval '30 minutes')`)
	exec(`INSERT INTO seller.measure_requests (id, measure_id, kind, state, reason, revision, submitted_at, decision_reason, decided_by_admin_id, decided_at)
		VALUES (uuidv7(), '00000000-0000-7000-8000-000000000003', 'APPEAL', 'REJECTED', 'r', 1, now() - interval '30 minutes', 'x', 5, now() - interval '10 minutes')`)
	exec(`INSERT INTO seller.measure_requests (id, measure_id, kind, state, reason, revision, submitted_at, decided_by_admin_id, decided_at)
		VALUES (uuidv7(), '00000000-0000-7000-8000-000000000002', 'APPEAL', 'CLOSED', 'r', 1, now() - interval '30 minutes', 5, now() - interval '10 minutes')`)
	exec(body(files[at]))
	rows, err := d.Pool().Query(ctx, "SELECT state, basis, close_cause FROM seller.measure_requests ORDER BY state, basis")
	must(t, err)
	defer rows.Close()
	type row struct {
		state, basis string
		cause        *string
	}
	var got []row
	for rows.Next() {
		var r row
		must(t, rows.Scan(&r.state, &r.basis, &r.cause))
		got = append(got, r)
	}
	must(t, rows.Err())
	if len(got) != 3 || got[0].state != "CLOSED" || got[0].basis != "RISK" || got[0].cause == nil || *got[0].cause != "REVOKED" ||
		got[1].state != "PENDING" || got[1].basis != "RISK" || got[1].cause != nil ||
		got[2].state != "REJECTED" || got[2].basis != "VIOLATION" || got[2].cause != nil {
		t.Fatalf("rows=%+v", got)
	}
	exec(`UPDATE seller.measure_requests SET state = 'REJECTED', decision_reason = 'x', decided_by_admin_id = 5, decided_at = now() WHERE state = 'PENDING'`)
	exec(`INSERT INTO seller.measure_requests (id, measure_id, kind, state, reason, revision, submitted_at, basis)
		VALUES (uuidv7(), '00000000-0000-7000-8000-000000000001', 'REMEDIATION', 'PENDING', 'r', 1, now(), 'RISK')`)
}

func TestTerminationMigrationRefusesAdminClosedStoresAndBackfillsStartsAt(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t)
	files, err := fs.Glob(Migrations(), "*.sql")
	must(t, err)
	at := slices.IndexFunc(files, func(name string) bool { return strings.HasSuffix(name, "_seller_termination.sql") })
	if at < 1 {
		t.Fatalf("找不到 seller_termination 的 migration：%v", files)
	}
	exec := func(sql string, args ...any) error {
		_, err := d.Pool().Exec(ctx, sql, args...)
		return err
	}
	body := func(name string) string {
		raw, err := fs.ReadFile(Migrations(), name)
		must(t, err)
		return string(raw)
	}
	for _, name := range files[:at] {
		must(t, exec(body(name)))
	}
	must(t, exec(`INSERT INTO seller.stores (store_code, account_id, store_name, created_at, updated_at) VALUES (2600000500, 911, 'open', now(), now())`))
	must(t, exec(`INSERT INTO seller.stores (store_code, account_id, store_name, status, deleted_at, closed_by, created_at, updated_at)
		VALUES (2600000501, 912, 'owner', 'CLOSED', now(), 'ACCOUNT_OWNER', now(), now())`))
	must(t, exec(`INSERT INTO seller.stores (store_code, account_id, store_name, status, deleted_at, closed_by, closed_by_admin_id, close_reason, created_at, updated_at)
		VALUES (2600000502, 913, 'admin', 'CLOSED', now(), 'ADMIN', 9, '違規經營', now(), now())`))
	var adminStore int64
	must(t, d.Pool().QueryRow(ctx, "SELECT store_id FROM seller.stores WHERE store_code = 2600000502").Scan(&adminStore))
	tx, err := d.Pool().Begin(ctx)
	must(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	for _, sql := range []string{
		`INSERT INTO seller.measures (id, account_id, store_id, kind, basis, risk_ground, review_by, statement_to_seller, current_revision, created_by_admin_id, created_at, updated_at)
			SELECT '00000000-0000-7000-8000-000000000011'::uuid, account_id, store_id, 'SUSPENSION', 'RISK', 'FRAUD', now() + interval '7 days', 's', 1, 1, now() - interval '3 hours', now() - interval '3 hours'
			FROM seller.stores WHERE store_code = 2600000500`,
		`INSERT INTO seller.measure_revisions (measure_id, revision, statement_to_seller, admin_id, created_at) VALUES ('00000000-0000-7000-8000-000000000011', 1, 's', 1, now() - interval '3 hours')`,
	} {
		_, err := tx.Exec(ctx, sql)
		must(t, err)
	}
	must(t, tx.Commit(ctx))
	err = exec(body(files[at]))
	if err == nil || !strings.Contains(err.Error(), "closed_by = ADMIN") || !strings.Contains(err.Error(), strconv.FormatInt(adminStore, 10)) {
		t.Fatalf("管理員關店的列要讓 migration 失敗並列出 store_id %d：%v", adminStore, err)
	}
	must(t, exec(`DELETE FROM seller.stores WHERE store_id = $1`, adminStore))
	must(t, exec(body(files[at])))
	var startsAt, createdAt time.Time
	must(t, d.Pool().QueryRow(ctx, "SELECT starts_at, created_at FROM seller.measures WHERE id = '00000000-0000-7000-8000-000000000011'").Scan(&startsAt, &createdAt))
	if !startsAt.Equal(createdAt) {
		t.Fatalf("starts_at=%v created_at=%v：既有的措施建立即生效", startsAt, createdAt)
	}
	var closedBy *string
	must(t, d.Pool().QueryRow(ctx, "SELECT closed_by FROM seller.stores WHERE store_code = 2600000501").Scan(&closedBy))
	if closedBy == nil || *closedBy != "ACCOUNT_OWNER" {
		t.Fatalf("賣家自己關的店不動：%v", closedBy)
	}
	for _, column := range []string{"closed_by_admin_id", "close_reason"} {
		var n int
		must(t, d.Pool().QueryRow(ctx, "SELECT count(*) FROM information_schema.columns WHERE table_schema='seller' AND table_name='stores' AND column_name=$1", column).Scan(&n))
		if n != 0 {
			t.Errorf("stores.%s 應該已刪除", column)
		}
	}
	if err := exec(`UPDATE seller.stores SET closed_by = 'ADMIN' WHERE store_code = 2600000501`); err == nil {
		t.Fatal("ADMIN 已不是合法的關店原因")
	}
	if err := exec(`INSERT INTO seller.measure_revisions (measure_id, revision, statement_to_seller, admin_id, system_cause, created_at)
		VALUES ('00000000-0000-7000-8000-000000000011', 2, 's', NULL, NULL, now())`); err == nil {
		t.Fatal("沒有管理員也沒有系統原因的版本要被擋下")
	}
}

func TestStoreClosuresMigrationBackfillsTheCurrentClosure(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t)
	files, err := fs.Glob(Migrations(), "*.sql")
	must(t, err)
	at := slices.IndexFunc(files, func(name string) bool { return strings.HasSuffix(name, "_seller_store_closures_single_record.sql") })
	if at < 1 {
		t.Fatalf("找不到 store_closures 的 migration：%v", files)
	}
	exec := func(sql string, args ...any) error {
		_, err := d.Pool().Exec(ctx, sql, args...)
		return err
	}
	body := func(name string) string {
		raw, err := fs.ReadFile(Migrations(), name)
		must(t, err)
		return string(raw)
	}
	for _, name := range files[:at] {
		must(t, exec(body(name)))
	}
	closedAt := time.Date(2026, 10, 1, 3, 0, 0, 0, time.UTC)
	must(t, exec(`INSERT INTO seller.stores (store_code, account_id, store_name, created_at, updated_at) VALUES (2600000600, 921, 'open', now(), now())`))
	must(t, exec(`INSERT INTO seller.stores (store_code, account_id, store_name, status, deleted_at, closed_by, created_at, updated_at)
		VALUES (2600000601, 922, 'owner', 'CLOSED', $1, 'ACCOUNT_OWNER', now(), now())`, closedAt))
	must(t, exec(`INSERT INTO seller.stores (store_code, account_id, store_name, status, deleted_at, closed_by, created_at, updated_at)
		VALUES (2600000602, 923, 'deletion', 'CLOSED', $1, 'ACCOUNT_DELETION', now(), now())`, closedAt.Add(time.Hour)))
	must(t, exec(`INSERT INTO seller.store_closures (store_id, closed_at, closed_by, reopened_at)
		SELECT store_id, $1, 'ACCOUNT_OWNER', $2 FROM seller.stores WHERE store_code = 2600000601`, closedAt.Add(-48*time.Hour), closedAt.Add(-24*time.Hour)))
	must(t, exec(body(files[at])))
	type row struct {
		code     int64
		closedAt time.Time
		by       string
		reopened *time.Time
	}
	rows, err := d.Pool().Query(ctx, `SELECT s.store_code, c.closed_at, c.closed_by, c.reopened_at FROM seller.store_closures c JOIN seller.stores s USING (store_id) ORDER BY s.store_code, c.closed_at`)
	must(t, err)
	defer rows.Close()
	var got []row
	for rows.Next() {
		var r row
		must(t, rows.Scan(&r.code, &r.closedAt, &r.by, &r.reopened))
		got = append(got, r)
	}
	must(t, rows.Err())
	if len(got) != 3 ||
		got[0].code != 2600000601 || !got[0].closedAt.Equal(closedAt.Add(-48*time.Hour)) || got[0].reopened == nil ||
		got[1].code != 2600000601 || !got[1].closedAt.Equal(closedAt) || got[1].by != "ACCOUNT_OWNER" || got[1].reopened != nil ||
		got[2].code != 2600000602 || !got[2].closedAt.Equal(closedAt.Add(time.Hour)) || got[2].by != "ACCOUNT_DELETION" || got[2].reopened != nil {
		t.Fatalf("closures=%+v", got)
	}
	for _, column := range []string{"deleted_at", "closed_by", "closed_by_measure_id"} {
		var n int
		must(t, d.Pool().QueryRow(ctx, "SELECT count(*) FROM information_schema.columns WHERE table_schema='seller' AND table_name='stores' AND column_name=$1", column).Scan(&n))
		if n != 0 {
			t.Errorf("stores.%s 應該已刪除", column)
		}
	}
	if err := exec(`INSERT INTO seller.store_closures (store_id, closed_at, closed_by) SELECT store_id, now(), 'ACCOUNT_OWNER' FROM seller.stores WHERE store_code = 2600000601`); err == nil {
		t.Fatal("一個 stint 同時只能有一筆目前的關店紀錄")
	}
}

func TestKYCIdentityHashesMigrationBackfillsTheStoredHashes(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t)
	files, err := fs.Glob(Migrations(), "*.sql")
	must(t, err)
	at := slices.IndexFunc(files, func(name string) bool { return strings.HasSuffix(name, "_kyc_identity_hashes.sql") })
	if at < 1 {
		t.Fatalf("找不到 kyc_identity_hashes 的 migration：%v", files)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := d.Pool().Exec(ctx, sql, args...)
		must(t, err)
	}
	for _, name := range files[:at] {
		raw, err := fs.ReadFile(Migrations(), name)
		must(t, err)
		exec(string(raw))
	}
	exec("INSERT INTO seller.stores (store_code, account_id, store_name, created_at, updated_at) VALUES (2600000610, 931, 'x', now(), now())")
	exec(`INSERT INTO seller.kyc_applications (
			application_id, store_id, status, seller_type, real_name, english_name, bank_name, bank_code, bank_account_enc, bank_account_hash,
			bank_account_hash_key, id_card_no_enc, id_card_hash, id_card_hash_key, submitted_at, submission_seq, created_at, updated_at)
		SELECT uuidv7(), store_id, 'SUBMITTED', 'INDIVIDUAL', '王小明', 'Wang', '臺灣銀行', '004', '\x01', decode(repeat('ab', 32), 'hex'),
			'k1', '\x02', decode(repeat('cd', 32), 'hex'), 'k2', now(), 1, now(), now()
		FROM seller.stores WHERE store_code = 2600000610`)
	raw, err := fs.ReadFile(Migrations(), files[at])
	must(t, err)
	exec(string(raw))
	rows, err := d.Pool().Query(ctx, `SELECT field, key_id, encode(hash, 'hex') FROM seller.kyc_identity_hashes ORDER BY field`)
	must(t, err)
	defer rows.Close()
	var got []string
	for rows.Next() {
		var field, key, hash string
		must(t, rows.Scan(&field, &key, &hash))
		got = append(got, field+"/"+key+"/"+hash[:4])
	}
	must(t, rows.Err())
	if want := []string{"BANK_ACCOUNT/k1/abab", "ID_CARD_NO/k2/cdcd"}; !slices.Equal(got, want) {
		t.Fatalf("hashes=%v want %v", got, want)
	}
}

func TestPaymentOnboardingSquashedMigrationDeletesRetiredRowsAndKeepsTheRest(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t)
	files, err := fs.Glob(Migrations(), "*.sql")
	must(t, err)
	at := slices.IndexFunc(files, func(name string) bool { return strings.HasSuffix(name, "_seller_payment_onboarding_drop_objects.sql") })
	if at < 1 {
		t.Fatalf("找不到 seller_payment_onboarding_drop_objects 的 migration：%v", files)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := d.Pool().Exec(ctx, sql, args...)
		must(t, err)
	}
	apply := func(names []string) {
		t.Helper()
		for _, name := range names {
			raw, err := fs.ReadFile(Migrations(), name)
			must(t, err)
			exec(string(raw))
		}
	}
	apply(files[:at])
	exec("INSERT INTO seller.stores (store_code, account_id, store_name, created_at, updated_at) VALUES (2600000710, 941, 'x', now(), now())")
	exec(`INSERT INTO seller.kyc_applications (application_id, store_id, status, seller_type, real_name, created_at, updated_at)
		SELECT '0199dddd-0000-7000-8000-000000000001', store_id, 'DRAFT', 'INDIVIDUAL', '王小明', now(), now() FROM seller.stores WHERE store_code = 2600000710`)
	for _, slot := range []string{"ID_CARD_FRONT", "ID_CARD_BACK", "BANK_BOOK", "COMPANY_DOCUMENT"} {
		exec(`INSERT INTO seller.kyc_documents (application_id, slot, position, asset_id, object_key) VALUES ('0199dddd-0000-7000-8000-000000000001', $1, 0, $2, 'secure/k')`, slot, "asset-"+slot)
	}
	exec(`INSERT INTO seller.kyc_reviews (review_id, application_id, action, reviewer_admin_id, reason, decided_at) VALUES
		('0199dddd-0000-7000-8000-000000000010', '0199dddd-0000-7000-8000-000000000001', 'SUBMIT', NULL, NULL, now()),
		('0199dddd-0000-7000-8000-000000000002', '0199dddd-0000-7000-8000-000000000001', 'REJECT', 1, '補件', now()),
		('0199dddd-0000-7000-8000-000000000011', '0199dddd-0000-7000-8000-000000000001', 'REBIND', 1, NULL, now())`)
	for i, field := range []string{"real_name", "bank_book", "product_type", "business.tax_id"} {
		exec(`INSERT INTO seller.kyc_review_issues (issue_id, review_id, position, field, code, message) VALUES (uuidv7(), '0199dddd-0000-7000-8000-000000000002', $1, $2, 'MISSING', 'x')`, i, field)
	}
	exec(`INSERT INTO seller.kyc_review_issues (issue_id, review_id, position, field, code, message) VALUES (uuidv7(), '0199dddd-0000-7000-8000-000000000011', 0, 'product_type', 'MISSING', 'x')`)
	exec(`INSERT INTO seller.agreement_acceptances (store_id, kind, version, account_id, accepted_at, submission_review_id)
		SELECT store_id, k.kind, 'v1', account_id, now(), k.review_id::uuid
		FROM seller.stores, (VALUES
			('SELLER_TERMS', NULL),
			('KYC_PRIVACY_NOTICE', '0199dddd-0000-7000-8000-000000000010'),
			('PAYUNI_TERMS', '0199dddd-0000-7000-8000-000000000010')
		) AS k(kind, review_id) WHERE store_code = 2600000710`)
	exec(`INSERT INTO seller.agreement_acceptances (store_id, kind, version, account_id, accepted_at, submission_review_id)
		SELECT store_id, 'KYC_PRIVACY_NOTICE', 'v1', account_id, now(), '0199dddd-0000-7000-8000-000000000011' FROM seller.stores WHERE store_code = 2600000710`)
	for _, field := range []string{"ID_CARD_NO", "REP_ID_CARD_NO", "BANK_ACCOUNT", "TAX_ID"} {
		exec(`INSERT INTO seller.account_identity_hashes (source_store_id, field, key_id, hash, account_id, created_at)
			SELECT store_id, $1, 'k1', sha256(convert_to($1::text, 'UTF8')), account_id, now() FROM seller.stores WHERE store_code = 2600000710`, field)
	}
	tx, err := d.Pool().Begin(ctx)
	must(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	for _, stmt := range []string{
		`INSERT INTO seller.measures (id, account_id, store_id, kind, basis, risk_ground, review_by, statement_to_seller, current_revision, created_by_admin_id, created_at, updated_at, starts_at)
		SELECT '0199dddd-0000-7000-8000-000000000004', account_id, store_id, 'SUSPENSION', 'RISK', 'FRAUD', now() + interval '1 day', 'x', 1, 1, now(), now(), now() FROM seller.stores WHERE store_code = 2600000710`,
		`INSERT INTO seller.measure_revisions (measure_id, revision, statement_to_seller, admin_id, created_at) VALUES ('0199dddd-0000-7000-8000-000000000004', 1, 'x', 1, now())`,
	} {
		_, err := tx.Exec(ctx, stmt)
		must(t, err)
	}
	must(t, tx.Commit(ctx))
	for _, kind := range []string{"ID_CARD", "TAX_ID", "BANK_ACCOUNT"} {
		exec(`INSERT INTO seller.measure_identities (measure_id, kind, key_id, hash) VALUES ('0199dddd-0000-7000-8000-000000000004', $1, 'k1', sha256(convert_to($1::text, 'UTF8')))`, kind)
	}
	exec(`INSERT INTO seller.kyc_reveals (reveal_id, application_id, admin_id, reason, revealed_at, expires_at)
		VALUES ('0199dddd-0000-7000-8000-000000000003', '0199dddd-0000-7000-8000-000000000001', 9, '核對', now(), now() + interval '15 minutes')`)
	exec(`INSERT INTO seller.kyc_document_accesses (access_id, application_id, reveal_id, slot, position, asset_id, accessed_at)
		VALUES (uuidv7(), '0199dddd-0000-7000-8000-000000000001', '0199dddd-0000-7000-8000-000000000003', 'ID_CARD_FRONT', 0, 'asset-ID_CARD_FRONT', now())`)

	until := slices.IndexFunc(files, func(name string) bool { return strings.HasSuffix(name, "_seller_restrictions_drop_objects.sql") })
	apply(files[at:until])

	count := func(sql string, args ...any) int {
		t.Helper()
		var n int
		must(t, d.Pool().QueryRow(ctx, sql, args...).Scan(&n))
		return n
	}
	column := func(sql string) []string {
		t.Helper()
		var out []string
		rows, err := d.Pool().Query(ctx, sql)
		must(t, err)
		defer rows.Close()
		for rows.Next() {
			var v string
			must(t, rows.Scan(&v))
			out = append(out, v)
		}
		must(t, rows.Err())
		return out
	}
	if got := column(`SELECT (asset_id = md5('asset-COMPANY_DOCUMENT')::uuid)::text FROM seller.kyc_documents`); !slices.Equal(got, []string{"true"}) {
		t.Errorf("只剩公司文件：%v", got)
	}
	if got := column(`SELECT field FROM seller.kyc_review_issues ORDER BY position`); !slices.Equal(got, []string{"product_type", "business.tax_id"}) {
		t.Errorf("留下仍有效欄位的退回問題，重新綁定審核的問題隨審核刪除：%v", got)
	}
	if got := column(`SELECT action FROM seller.kyc_reviews ORDER BY action`); !slices.Equal(got, []string{"REJECT", "SUBMIT"}) {
		t.Errorf("重新綁定的審核紀錄刪掉，其餘留下：%v", got)
	}
	if got := column(`SELECT kind FROM seller.agreement_acceptances ORDER BY kind`); !slices.Equal(got, []string{"KYC_PRIVACY_NOTICE", "SELLER_TERMS"}) {
		t.Errorf("收款商條款的同意與掛在重新綁定審核上的同意刪掉，其餘留下：%v", got)
	}
	if got := column(`SELECT field FROM seller.account_identity_hashes ORDER BY field`); !slices.Equal(got, []string{"TAX_ID"}) {
		t.Errorf("防詐保存在舊欄位裡只留統編：%v", got)
	}
	if got := column(`SELECT kind FROM seller.measure_identities ORDER BY kind`); !slices.Equal(got, []string{"BANK_ACCOUNT", "TAX_ID"}) {
		t.Errorf("措施的身分快照刪掉 ID_CARD，留下統編與銀行帳號：%v", got)
	}
	if n := count(`SELECT count(*) FROM seller.kyc_applications`); n != 1 {
		t.Errorf("申請本身留下：%d", n)
	}
	if n := count(`SELECT count(*) FROM seller.kyc_document_accesses`); n != 0 {
		t.Errorf("舊的讀取紀錄掛在被刪的授權上，清空：%d", n)
	}
	if n := count(`SELECT count(*) FROM information_schema.tables WHERE table_schema = 'seller' AND table_name IN ('kyc_reveals', 'kyc_identity_hashes')`); n != 0 {
		t.Errorf("授權表與申請的 hash 表應該刪除：%d", n)
	}
	if n := count(`SELECT count(*) FROM information_schema.columns WHERE table_schema = 'seller' AND table_name = 'kyc_applications' AND column_name IN ('real_name', 'id_card_no_enc', 'bank_account_enc', 'tax_id_hash')`); n != 0 {
		t.Errorf("被刪的欄位：%d", n)
	}
	if _, err := d.Pool().Exec(ctx, `INSERT INTO seller.kyc_documents (application_id, position, asset_id, object_key) VALUES ('0199dddd-0000-7000-8000-000000000001', 0, uuidv7(), 'secure/d')`); err == nil {
		t.Error("主鍵是 (申請, 位置)，同位置第二張應該被擋下")
	}
	exec(`INSERT INTO seller.kyc_document_accesses (access_id, application_id, admin_id, position, asset_id, accessed_at) VALUES (uuidv7(), '0199dddd-0000-7000-8000-000000000001', 9, 0, uuidv7(), now())`)
	if _, err := d.Pool().Exec(ctx, `INSERT INTO seller.kyc_review_issues (issue_id, review_id, position, field, code, message) VALUES (uuidv7(), '0199dddd-0000-7000-8000-000000000002', 9, 'real_name', 'MISSING', 'x')`); err == nil {
		t.Error("被刪的欄位不能再當退回的欄位")
	}
	if _, err := d.Pool().Exec(ctx, `INSERT INTO seller.kyc_reviews (review_id, application_id, action, reviewer_admin_id, decided_at) VALUES (uuidv7(), '0199dddd-0000-7000-8000-000000000001', 'REBIND', 1, now())`); err == nil {
		t.Error("REBIND 不再是審核動作")
	}
}

func TestPolicyCategoryMigrationRenamesTheValueAndRefusesOtherFindings(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t)
	files, err := fs.Glob(Migrations(), "*.sql")
	must(t, err)
	at := slices.IndexFunc(files, func(name string) bool { return strings.HasSuffix(name, "_seller_policy_category.sql") })
	if at < 1 {
		t.Fatalf("找不到 seller_policy_category 的 migration：%v", files)
	}
	exec := func(sql string, args ...any) error {
		_, err := d.Pool().Exec(ctx, sql, args...)
		return err
	}
	body := func(name string) string {
		raw, err := fs.ReadFile(Migrations(), name)
		must(t, err)
		return string(raw)
	}
	for _, name := range files[:at] {
		must(t, exec(body(name)))
	}
	must(t, exec("INSERT INTO seller.stores (store_code, account_id, store_name, created_at, updated_at) VALUES (2600000700, 941, 'x', now(), now())"))
	must(t, exec("ALTER TABLE seller.violations DROP CONSTRAINT violations_origin_measure_fkey"))
	report := func(buyer int64, category string) {
		t.Helper()
		must(t, exec(`INSERT INTO seller.reports (id, store_id, category, description, reporter_buyer_id, created_at, updated_at)
			SELECT uuidv7(), store_id, $2, 'x', $1, now(), now() FROM seller.stores WHERE store_code = 2600000700`, buyer, category))
	}
	finding := func(id, category string) {
		t.Helper()
		must(t, exec(`INSERT INTO seller.violations (id, store_id, account_id, category, severity, origin_measure_id, created_by_admin_id, created_at, updated_at)
			SELECT $1::uuid, s.store_id, s.account_id, $2, 'LOW', uuidv7(), 7, now(), now() FROM seller.stores s WHERE s.store_code = 2600000700`, id, category))
	}
	report(1, "UNAUTHORIZED_SALE")
	report(2, "FRAUD")
	report(3, "OTHER")
	finding("0199aaaa-0000-7000-8000-000000000001", "UNAUTHORIZED_SALE")
	finding("0199aaaa-0000-7000-8000-000000000002", "FRAUD")
	otherFinding := "0199aaaa-0000-7000-8000-000000000003"
	finding(otherFinding, "OTHER")

	err = exec(body(files[at]))
	if err == nil {
		t.Fatal("有類別是 OTHER 的認定時 migration 必須失敗")
	}
	if !strings.Contains(err.Error(), otherFinding) {
		t.Errorf("錯誤訊息要列出類別是 OTHER 的認定 %s：%v", otherFinding, err)
	}
	for _, unrelated := range []string{"0199aaaa-0000-7000-8000-000000000001", "0199aaaa-0000-7000-8000-000000000002"} {
		if strings.Contains(err.Error(), unrelated) {
			t.Errorf("類別不是 OTHER 的認定不該被列出：%v", err)
		}
	}
	if n := countOf(t, d, "SELECT count(*) FROM seller.reports WHERE category = 'UNAUTHORIZED_SALE'") + countOf(t, d, "SELECT count(*) FROM seller.violations WHERE category = 'UNAUTHORIZED_SALE'"); n != 2 {
		t.Fatalf("失敗的 migration 不能改任何列：UNAUTHORIZED_SALE 剩 %d 列，預期 2 列", n)
	}

	must(t, exec("DELETE FROM seller.violations WHERE id = $1::uuid", otherFinding))
	must(t, exec(body(files[at])))
	for _, table := range []string{"reports", "violations"} {
		var renamed, old int64
		must(t, d.Pool().QueryRow(ctx, "SELECT count(*) FILTER (WHERE category = 'UNLICENSED_SALE'), count(*) FILTER (WHERE category = 'UNAUTHORIZED_SALE') FROM seller."+table).Scan(&renamed, &old))
		if renamed != 1 || old != 0 {
			t.Errorf("%s：UNLICENSED_SALE=%d UNAUTHORIZED_SALE=%d，預期 1 與 0", table, renamed, old)
		}
		if n := countOf(t, d, "SELECT count(*) FROM seller."+table+" WHERE category = 'FRAUD'"); n != 1 {
			t.Errorf("%s：FRAUD 的列不能被動到：%d", table, n)
		}
	}
	if n := countOf(t, d, "SELECT count(*) FROM seller.reports WHERE category = 'OTHER'"); n != 1 {
		t.Errorf("通報的 OTHER 要保留：%d", n)
	}

	for name, tt := range map[string]struct {
		sql      string
		accepted bool
	}{
		"通報可以是 IP_INFRINGEMENT":    {"INSERT INTO seller.reports (id, store_id, category, description, reporter_buyer_id, created_at, updated_at) SELECT uuidv7(), store_id, 'IP_INFRINGEMENT', 'x', 9, now(), now() FROM seller.stores", true},
		"通報不能是 PLATFORM_ABUSE":     {"INSERT INTO seller.reports (id, store_id, category, description, reporter_buyer_id, created_at, updated_at) SELECT uuidv7(), store_id, 'PLATFORM_ABUSE', 'x', 9, now(), now() FROM seller.stores", false},
		"通報不能再是 UNAUTHORIZED_SALE": {"INSERT INTO seller.reports (id, store_id, category, description, reporter_buyer_id, created_at, updated_at) SELECT uuidv7(), store_id, 'UNAUTHORIZED_SALE', 'x', 9, now(), now() FROM seller.stores", false},
		"認定可以是 PLATFORM_ABUSE":     {"INSERT INTO seller.violations (id, store_id, account_id, category, severity, origin_measure_id, created_by_admin_id, created_at, updated_at) SELECT uuidv7(), store_id, account_id, 'PLATFORM_ABUSE', 'LOW', uuidv7(), 7, now(), now() FROM seller.stores", true},
		"認定不能是 OTHER":              {"INSERT INTO seller.violations (id, store_id, account_id, category, severity, origin_measure_id, created_by_admin_id, created_at, updated_at) SELECT uuidv7(), store_id, account_id, 'OTHER', 'LOW', uuidv7(), 7, now(), now() FROM seller.stores", false},
		"認定不能再是 UNAUTHORIZED_SALE": {"INSERT INTO seller.violations (id, store_id, account_id, category, severity, origin_measure_id, created_by_admin_id, created_at, updated_at) SELECT uuidv7(), store_id, account_id, 'UNAUTHORIZED_SALE', 'LOW', uuidv7(), 7, now(), now() FROM seller.stores", false},
	} {
		if err := exec(tt.sql); (err == nil) != tt.accepted {
			t.Errorf("%s：err=%v", name, err)
		}
	}
}

type beforeReportCasesDB struct {
	t     *testing.T
	d     *db.DB
	apply func() error
	buyer int64
}

const (
	reportCasesStoreA = 2600000801
	reportCasesStoreB = 2600000802
)

func beforeReportCases(t *testing.T) *beforeReportCasesDB {
	t.Helper()
	files, err := fs.Glob(Migrations(), "*.sql")
	must(t, err)
	at := slices.IndexFunc(files, func(name string) bool { return strings.HasSuffix(name, "_seller_report_cases.sql") })
	if at < 1 {
		t.Fatalf("找不到 seller_report_cases 的 migration：%v", files)
	}
	body := func(name string) string {
		raw, err := fs.ReadFile(Migrations(), name)
		must(t, err)
		return string(raw)
	}
	b := &beforeReportCasesDB{t: t, d: pg.NewDB(t)}
	for _, name := range files[:at] {
		must(t, b.exec(body(name)))
	}
	must(t, b.exec("INSERT INTO seller.stores (store_code, account_id, store_name, created_at, updated_at) VALUES (2600000801, 951, 'x', now(), now()), (2600000802, 952, 'x', now(), now())"))
	b.apply = func() error { return b.exec(body(files[at])) }
	return b
}

func (b *beforeReportCasesDB) exec(sql string, args ...any) error {
	_, err := b.d.Pool().Exec(context.Background(), sql, args...)
	return err
}

func reportCasesTime(hour int) time.Time {
	return time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(hour) * time.Hour)
}

type legacyReport struct {
	ID           string
	Store        int64
	Category     string
	Status       string
	Severity     string
	AckHour      int
	AckBy        int64
	ResolvedHour int
	ResolvedBy   int64
	Note         string
	FDA          string
	FDAHour      int
	FDABy        int64
	UpdatedHour  int
}

func (b *beforeReportCasesDB) insert(r legacyReport) {
	b.t.Helper()
	b.buyer++
	hour := func(h int) *time.Time {
		if h == 0 {
			return nil
		}
		v := reportCasesTime(h)
		return &v
	}
	text := func(s string) *string {
		if s == "" {
			return nil
		}
		return &s
	}
	num := func(n int64) *int64 {
		if n == 0 {
			return nil
		}
		return &n
	}
	var investigating *time.Time
	if r.Status == "INVESTIGATING" || r.Status == "VERIFIED" {
		investigating = hour(r.AckHour + 1)
	}
	var channel, reference *string
	if ch, ref, ok := strings.Cut(r.FDA, "/"); ok {
		channel, reference = text(ch), text(ref)
	}
	updated := r.UpdatedHour
	if updated == 0 {
		updated = 1
	}
	must(b.t, b.exec(`INSERT INTO seller.reports (id, store_id, category, description, reporter_buyer_id, status, severity,
			acknowledged_at, acknowledged_by_admin_id, investigating_at, resolved_at, resolved_by_admin_id, resolution_note,
			fda_reported_at, fda_channel, fda_reference_no, fda_reported_by_admin_id, created_at, updated_at)
		SELECT $1::uuid, store_id, $3::text, 'x', $4::bigint, $5::text, $6::text,
			$7::timestamptz, $8::bigint, $9::timestamptz, $10::timestamptz, $11::bigint, $12::text,
			$13::timestamptz, $14::text, $15::text, $16::bigint, $17::timestamptz, $18::timestamptz
		FROM seller.stores WHERE store_code = $2::bigint`,
		r.ID, r.Store, r.Category, 1000+b.buyer, r.Status, text(r.Severity),
		hour(r.AckHour), num(r.AckBy), investigating, hour(r.ResolvedHour), num(r.ResolvedBy), text(r.Note),
		hour(r.FDAHour), channel, reference, num(r.FDABy), reportCasesTime(1), reportCasesTime(updated)))
}

func TestReportCasesMigrationMapsEveryStatus(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	b := beforeReportCases(t)
	const A, B = reportCasesStoreA, reportCasesStoreB
	id := func(n int) string { return fmt.Sprintf("0199cccc-0000-7000-8000-%012d", n) }
	for _, r := range []legacyReport{
		{ID: id(1), Store: A, Category: "FRAUD", Status: "PENDING"},
		{ID: id(2), Store: A, Category: "FRAUD", Status: "PENDING", Severity: "LOW", AckHour: 10, AckBy: 12, UpdatedHour: 20},
		{ID: id(3), Store: A, Category: "FRAUD", Status: "INVESTIGATING", Severity: "HIGH", AckHour: 10, AckBy: 11, UpdatedHour: 30},
		{ID: id(4), Store: A, Category: "FRAUD", Status: "PENDING", Severity: "MEDIUM", AckHour: 15, AckBy: 13, UpdatedHour: 25},
		{ID: id(5), Store: A, Category: "OTHER", Status: "PENDING", Severity: "MEDIUM", AckHour: 10, AckBy: 14},
		{ID: id(6), Store: A, Category: "OTHER", Status: "INVESTIGATING", Severity: "HIGH", AckHour: 11, AckBy: 14},
		{ID: id(7), Store: A, Category: "FRAUD", Status: "VERIFIED", Severity: "CRITICAL", AckHour: 5, AckBy: 15, ResolvedHour: 40, ResolvedBy: 21, Note: "v1"},
		{ID: id(8), Store: A, Category: "FRAUD", Status: "VERIFIED", Severity: "LOW", AckHour: 6, AckBy: 16, ResolvedHour: 41, ResolvedBy: 22},
		{ID: id(9), Store: A, Category: "FRAUD", Status: "DISMISSED", Severity: "LOW", AckHour: 7, AckBy: 17, ResolvedHour: 42, ResolvedBy: 23, Note: "d1"},
		{ID: id(10), Store: A, Category: "COUNTERFEIT", Status: "DISMISSED", ResolvedHour: 43, ResolvedBy: 24},
		{ID: id(11), Store: A, Category: "FOOD_SAFETY", Status: "INVESTIGATING", Severity: "HIGH", AckHour: 8, AckBy: 18, FDA: "HOTLINE_1919/F-1", FDAHour: 9, FDABy: 31, UpdatedHour: 50},
		{ID: id(12), Store: A, Category: "FOOD_SAFETY", Status: "PENDING", Severity: "LOW", AckHour: 9, AckBy: 19, UpdatedHour: 45},
		{ID: id(13), Store: A, Category: "FOOD_SAFETY", Status: "VERIFIED", Severity: "MEDIUM", AckHour: 3, AckBy: 20, ResolvedHour: 44, ResolvedBy: 25, Note: "v3", FDA: "ONLINE_FORM/F-2", FDAHour: 4, FDABy: 32},
		{ID: id(14), Store: B, Category: "FRAUD", Status: "PENDING", Severity: "MEDIUM", AckHour: 12, AckBy: 26},
		{ID: id(15), Store: B, Category: "PROHIBITED_GOODS", Status: "PENDING"},
	} {
		b.insert(r)
	}
	tx, err := b.d.Pool().Begin(ctx)
	must(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	for _, sql := range []string{
		`INSERT INTO seller.measures (id, account_id, store_id, kind, basis, risk_ground, review_by, statement_to_seller, starts_at, current_revision, created_by_admin_id, created_at, updated_at)
			SELECT '0199cccc-0000-7000-8000-00000000f001'::uuid, account_id, store_id, 'SUSPENSION', 'RISK', 'FRAUD', now() + interval '7 days', 's', now() - interval '1 hour', 1, 1, now() - interval '1 hour', now() - interval '1 hour'
			FROM seller.stores WHERE store_code = 2600000801`,
		`INSERT INTO seller.measure_revisions (measure_id, revision, statement_to_seller, admin_id, created_at) VALUES ('0199cccc-0000-7000-8000-00000000f001', 1, 's', 1, now() - interval '1 hour')`,
	} {
		_, err := tx.Exec(ctx, sql)
		must(t, err)
	}
	must(t, tx.Commit(ctx))
	must(t, b.exec(`INSERT INTO seller.report_cooperation_requests (report_id, template, requested_by_admin_id, requested_at)
		VALUES ($1::uuid, 'ASSIST_INVESTIGATION', 5, now()), ($2::uuid, 'TEMPORARY_TAKEDOWN_SELF_CHECK', 5, now())`, id(3), id(7)))
	must(t, b.exec(`INSERT INTO seller.report_evidence (report_id, position, asset_id, object_key) VALUES ($1::uuid, 0, 'a', 'k')`, id(2)))

	must(t, b.apply())

	type reportRow struct {
		caseID, assessed, outcome, note *string
		triagedAt, resolvedAt           *time.Time
		triagedBy, resolvedBy           *int64
		version                         int64
		discarded                       int32
	}
	got := map[string]reportRow{}
	rows, err := b.d.Pool().Query(ctx, `SELECT id::text, case_id::text, assessed_category, triaged_at, triaged_by_admin_id, outcome, resolved_at, resolved_by_admin_id, resolution_note, version, discarded_submissions
		FROM seller.reports`)
	must(t, err)
	for rows.Next() {
		var key string
		var r reportRow
		must(t, rows.Scan(&key, &r.caseID, &r.assessed, &r.triagedAt, &r.triagedBy, &r.outcome, &r.resolvedAt, &r.resolvedBy, &r.note, &r.version, &r.discarded))
		got[key] = r
	}
	must(t, rows.Err())
	rows.Close()
	if len(got) != 15 {
		t.Fatalf("轉換不能增減通報：%d 筆，預期 15", len(got))
	}

	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	num := func(p *int64) int64 {
		if p == nil {
			return 0
		}
		return *p
	}
	hourOf := func(p *time.Time) int {
		if p == nil {
			return 0
		}
		return int(p.Sub(reportCasesTime(0)) / time.Hour)
	}
	type wantReport struct {
		group        int
		assessed     string
		triagedHour  int
		triagedBy    int64
		outcome      string
		resolvedHour int
		resolvedBy   int64
		note         string
	}
	want := map[int]wantReport{
		1:  {},
		2:  {group: 2, assessed: "FRAUD", triagedHour: 10, triagedBy: 12},
		3:  {group: 2, assessed: "FRAUD", triagedHour: 10, triagedBy: 11},
		4:  {group: 2, assessed: "FRAUD", triagedHour: 15, triagedBy: 13},
		5:  {},
		6:  {},
		7:  {group: 7, assessed: "FRAUD", triagedHour: 5, triagedBy: 15, outcome: "ACTION_TAKEN", resolvedHour: 40, resolvedBy: 21, note: "v1"},
		8:  {group: 8, assessed: "FRAUD", triagedHour: 6, triagedBy: 16, outcome: "ACTION_TAKEN", resolvedHour: 41, resolvedBy: 22},
		9:  {outcome: "NO_VIOLATION", resolvedHour: 42, resolvedBy: 23, note: "d1"},
		10: {outcome: "NO_VIOLATION", resolvedHour: 43, resolvedBy: 24},
		11: {group: 11, assessed: "FOOD_SAFETY", triagedHour: 8, triagedBy: 18},
		12: {group: 11, assessed: "FOOD_SAFETY", triagedHour: 9, triagedBy: 19},
		13: {group: 13, assessed: "FOOD_SAFETY", triagedHour: 3, triagedBy: 20, outcome: "ACTION_TAKEN", resolvedHour: 44, resolvedBy: 25, note: "v3"},
		14: {group: 14, assessed: "FRAUD", triagedHour: 12, triagedBy: 26},
		15: {},
	}
	caseIDs := map[int]string{}
	for n := 1; n <= 15; n++ {
		g, w := got[id(n)], want[n]
		if g.version != 1 || g.discarded != 0 {
			t.Errorf("通報 %d：version=%d discarded_submissions=%d，預期 1 與 0", n, g.version, g.discarded)
		}
		if str(g.assessed) != w.assessed || hourOf(g.triagedAt) != w.triagedHour || num(g.triagedBy) != w.triagedBy {
			t.Errorf("通報 %d 的分案：assessed=%q triaged=%d/%d，預期 %q %d/%d", n, str(g.assessed), hourOf(g.triagedAt), num(g.triagedBy), w.assessed, w.triagedHour, w.triagedBy)
		}
		if str(g.outcome) != w.outcome || hourOf(g.resolvedAt) != w.resolvedHour || num(g.resolvedBy) != w.resolvedBy || str(g.note) != w.note {
			t.Errorf("通報 %d 的結果：outcome=%q resolved=%d/%d note=%q，預期 %q %d/%d %q", n, str(g.outcome), hourOf(g.resolvedAt), num(g.resolvedBy), str(g.note), w.outcome, w.resolvedHour, w.resolvedBy, w.note)
		}
		if (w.group == 0) != (g.caseID == nil) {
			t.Errorf("通報 %d 的案件：%v，預期%s案件", n, str(g.caseID), map[bool]string{true: "沒有", false: "有"}[w.group == 0])
			continue
		}
		if w.group == 0 {
			continue
		}
		if n == w.group {
			caseIDs[n] = *g.caseID
		}
	}
	for n := 1; n <= 15; n++ {
		if w := want[n]; w.group != 0 && n != w.group && str(got[id(n)].caseID) != caseIDs[w.group] {
			t.Errorf("通報 %d 要和通報 %d 在同一個案件：%s 對 %s", n, w.group, str(got[id(n)].caseID), caseIDs[w.group])
		}
	}
	distinct := map[string]bool{}
	for _, c := range caseIDs {
		distinct[c] = true
	}
	if len(distinct) != 6 {
		t.Fatalf("案件應該是 6 個（三個進行中、三個已結案），不同的案件 ID 有 %d 個：%v", len(distinct), caseIDs)
	}
	if n := countOf(t, b.d, "SELECT count(*) FROM seller.cases"); n != 6 {
		t.Errorf("案件總數 %d，預期 6", n)
	}
	if n := countOf(t, b.d, "SELECT count(*) FROM seller.cases WHERE closed_at IS NULL"); n != 3 {
		t.Errorf("進行中的案件 %d 個，預期 3", n)
	}

	type wantReferral struct {
		channel, reference string
		hour               int
		admin              int64
	}
	type wantCase struct {
		store              int64
		category, severity string
		openedHour         int
		openedBy           int64
		closedHour         int
		closedBy           int64
		decision, note     string
		updatedHour        int
		referral           *wantReferral
	}
	wantCases := map[int]wantCase{
		2:  {store: A, category: "FRAUD", severity: "HIGH", openedHour: 10, openedBy: 12, updatedHour: 30},
		7:  {store: A, category: "FRAUD", severity: "CRITICAL", openedHour: 5, openedBy: 15, closedHour: 40, closedBy: 21, decision: "ACTION_TAKEN", note: "v1", updatedHour: 40},
		8:  {store: A, category: "FRAUD", severity: "LOW", openedHour: 6, openedBy: 16, closedHour: 41, closedBy: 22, decision: "ACTION_TAKEN", updatedHour: 41},
		11: {store: A, category: "FOOD_SAFETY", severity: "HIGH", openedHour: 8, openedBy: 18, updatedHour: 50, referral: &wantReferral{"HOTLINE_1919", "F-1", 9, 31}},
		13: {store: A, category: "FOOD_SAFETY", severity: "MEDIUM", openedHour: 3, openedBy: 20, closedHour: 44, closedBy: 25, decision: "ACTION_TAKEN", note: "v3", updatedHour: 44, referral: &wantReferral{"ONLINE_FORM", "F-2", 4, 32}},
		14: {store: B, category: "FRAUD", severity: "MEDIUM", openedHour: 12, openedBy: 26, updatedHour: 12},
	}
	for rep, w := range wantCases {
		var (
			store                               int64
			category, severity                  string
			openedAt, updatedAt                 time.Time
			openedBy, version                   int64
			closedAt                            *time.Time
			closedBy                            *int64
			closeReason, decision, decisionNote *string
		)
		must(t, b.d.Pool().QueryRow(ctx, `SELECT s.store_code, c.category, c.severity, c.opened_at, c.opened_by_admin_id, c.closed_at, c.closed_by_admin_id, c.close_reason, c.decision, c.decision_note, c.updated_at, c.version
			FROM seller.reports r JOIN seller.cases c ON c.id = r.case_id JOIN seller.stores s ON s.store_id = c.store_id WHERE r.id = $1::uuid`, id(rep)).
			Scan(&store, &category, &severity, &openedAt, &openedBy, &closedAt, &closedBy, &closeReason, &decision, &decisionNote, &updatedAt, &version))
		if store != w.store || category != w.category || severity != w.severity || hourOf(&openedAt) != w.openedHour || openedBy != w.openedBy ||
			hourOf(closedAt) != w.closedHour || num(closedBy) != w.closedBy || str(decision) != w.decision || str(decisionNote) != w.note ||
			hourOf(&updatedAt) != w.updatedHour || version != 1 {
			t.Errorf("通報 %d 的案件：store=%d %s/%s opened=%d/%d closed=%d/%d decision=%q note=%q updated=%d version=%d，預期 %+v",
				rep, store, category, severity, hourOf(&openedAt), openedBy, hourOf(closedAt), num(closedBy), str(decision), str(decisionNote), hourOf(&updatedAt), version, w)
		}
		if (w.closedHour != 0) != (closeReason != nil) || (closeReason != nil && *closeReason != "DECIDED") {
			t.Errorf("通報 %d 的案件結案原因：%q，已結案的是 DECIDED、進行中的是 NULL", rep, str(closeReason))
		}
		var (
			channel, reference string
			referredAt         time.Time
			admin              int64
		)
		err := b.d.Pool().QueryRow(ctx, `SELECT f.channel, f.reference_no, f.referred_at, f.admin_id
			FROM seller.reports r JOIN seller.case_referrals f ON f.case_id = r.case_id WHERE r.id = $1::uuid`, id(rep)).Scan(&channel, &reference, &referredAt, &admin)
		switch {
		case w.referral == nil && err == nil:
			t.Errorf("通報 %d 的案件不該有轉報：%s/%s", rep, channel, reference)
		case w.referral == nil:
		case err != nil:
			t.Errorf("通報 %d 的案件要有轉報 %+v：%v", rep, *w.referral, err)
		case channel != w.referral.channel || reference != w.referral.reference || hourOf(&referredAt) != w.referral.hour || admin != w.referral.admin:
			t.Errorf("通報 %d 的轉報：%s/%s %d/%d，預期 %+v", rep, channel, reference, hourOf(&referredAt), admin, *w.referral)
		}
	}
	if n := countOf(t, b.d, "SELECT count(*) FROM seller.case_referrals"); n != 2 {
		t.Errorf("轉報 %d 筆，預期 2（11 與 13 各一）", n)
	}

	if n := countOf(t, b.d, "SELECT count(*) FROM seller.cases c WHERE NOT EXISTS (SELECT 1 FROM seller.reports r WHERE r.case_id = c.id)"); n != 0 {
		t.Errorf("%d 個案件沒有任何通報", n)
	}
	if n := countOf(t, b.d, "SELECT count(*) FROM seller.cases c WHERE c.decision = 'ACTION_TAKEN' AND NOT EXISTS (SELECT 1 FROM seller.reports r WHERE r.case_id = c.id AND r.outcome = 'ACTION_TAKEN')"); n != 0 {
		t.Errorf("%d 個決定採取措施的案件沒有「已採取措施」的通報", n)
	}
	if n := countOf(t, b.d, "SELECT count(*) FROM seller.measures WHERE source_case_id IS NULL"); n != 1 {
		t.Errorf("既有措施的 source_case_id 應該是 NULL：%d 筆，預期 1", n)
	}
	if n := countOf(t, b.d, "SELECT count(*) FROM seller.report_cooperation_requests"); n != 2 {
		t.Errorf("配合要求 %d 筆，預期 2（轉換不動它）", n)
	}
	if n := countOf(t, b.d, "SELECT count(*) FROM seller.report_evidence WHERE supplement_id IS NULL"); n != 1 {
		t.Errorf("佐證 %d 筆，預期 1（supplement_id 是 NULL）", n)
	}
	if n := countOf(t, b.d, `SELECT count(*) FROM information_schema.columns WHERE table_schema = 'seller' AND table_name = 'reports'
		AND column_name IN ('status', 'severity', 'acknowledged_at', 'acknowledged_by_admin_id', 'investigating_at', 'fda_reported_at', 'fda_channel', 'fda_reference_no', 'fda_reported_by_admin_id')`); n != 0 {
		t.Errorf("通報還留著 %d 個舊欄位", n)
	}
}

func TestReportCasesMigrationRefusesRowsWithoutAnHonestCase(t *testing.T) {
	t.Parallel()
	const A, B = reportCasesStoreA, reportCasesStoreB
	id := func(n int) string { return fmt.Sprintf("0199dddd-0000-7000-8000-%012d", n) }
	fda := func(r legacyReport) legacyReport {
		r.FDA, r.FDAHour, r.FDABy = "HOTLINE_1919/F-1", 9, 31
		return r
	}
	for name, tt := range map[string]struct {
		rows    []legacyReport
		coop    []int
		refused []int
		spared  []int
	}{
		"R-a 查證屬實而類別是 OTHER": {
			rows: []legacyReport{
				{ID: id(1), Store: A, Category: "OTHER", Status: "VERIFIED", Severity: "LOW", AckHour: 3, AckBy: 7, ResolvedHour: 9, ResolvedBy: 8},
				{ID: id(2), Store: A, Category: "FRAUD", Status: "VERIFIED", Severity: "LOW", AckHour: 3, AckBy: 7, ResolvedHour: 9, ResolvedBy: 8},
				{ID: id(3), Store: A, Category: "OTHER", Status: "DISMISSED", ResolvedHour: 9, ResolvedBy: 8},
				{ID: id(4), Store: A, Category: "OTHER", Status: "PENDING", Severity: "LOW", AckHour: 3, AckBy: 7},
				{ID: id(5), Store: A, Category: "OTHER", Status: "INVESTIGATING", Severity: "LOW", AckHour: 3, AckBy: 7},
			},
			refused: []int{1},
			spared:  []int{2, 3, 4, 5},
		},
		"R-b 有 FDA 轉報卻不會進任何案件": {
			rows: []legacyReport{
				fda(legacyReport{ID: id(1), Store: A, Category: "FOOD_SAFETY", Status: "DISMISSED", ResolvedHour: 9, ResolvedBy: 8}),
				fda(legacyReport{ID: id(2), Store: A, Category: "FOOD_SAFETY", Status: "PENDING"}),
				fda(legacyReport{ID: id(3), Store: B, Category: "FOOD_SAFETY", Status: "PENDING", Severity: "LOW", AckHour: 3, AckBy: 7}),
				{ID: id(4), Store: A, Category: "FOOD_SAFETY", Status: "DISMISSED", ResolvedHour: 9, ResolvedBy: 8},
			},
			refused: []int{1, 2},
			spared:  []int{3, 4},
		},
		"R-c 合併進同一個進行中案件的通報有兩筆以上 FDA 轉報": {
			rows: []legacyReport{
				fda(legacyReport{ID: id(1), Store: A, Category: "FOOD_SAFETY", Status: "INVESTIGATING", Severity: "LOW", AckHour: 3, AckBy: 7}),
				fda(legacyReport{ID: id(2), Store: A, Category: "FOOD_SAFETY", Status: "PENDING", Severity: "LOW", AckHour: 4, AckBy: 7}),
				fda(legacyReport{ID: id(3), Store: B, Category: "FOOD_SAFETY", Status: "PENDING", Severity: "LOW", AckHour: 3, AckBy: 7}),
				fda(legacyReport{ID: id(4), Store: A, Category: "FOOD_SAFETY", Status: "VERIFIED", Severity: "LOW", AckHour: 3, AckBy: 7, ResolvedHour: 9, ResolvedBy: 8}),
				{ID: id(5), Store: A, Category: "FOOD_SAFETY", Status: "PENDING", Severity: "LOW", AckHour: 5, AckBy: 7},
			},
			refused: []int{1, 2},
			spared:  []int{3, 4, 5},
		},
		"R-d 配合要求掛在不會進任何案件的通報上": {
			rows: []legacyReport{
				{ID: id(1), Store: A, Category: "FRAUD", Status: "DISMISSED", ResolvedHour: 9, ResolvedBy: 8},
				{ID: id(2), Store: A, Category: "FRAUD", Status: "PENDING"},
				{ID: id(3), Store: A, Category: "OTHER", Status: "PENDING", Severity: "LOW", AckHour: 3, AckBy: 7},
				{ID: id(4), Store: A, Category: "OTHER", Status: "INVESTIGATING", Severity: "LOW", AckHour: 3, AckBy: 7},
				{ID: id(5), Store: A, Category: "FRAUD", Status: "PENDING", Severity: "LOW", AckHour: 3, AckBy: 7},
				{ID: id(6), Store: A, Category: "FRAUD", Status: "VERIFIED", Severity: "LOW", AckHour: 3, AckBy: 7, ResolvedHour: 9, ResolvedBy: 8},
				{ID: id(7), Store: A, Category: "FRAUD", Status: "DISMISSED", ResolvedHour: 9, ResolvedBy: 8},
			},
			coop:    []int{1, 2, 3, 4, 5, 6},
			refused: []int{1, 2, 3, 4},
			spared:  []int{5, 6, 7},
		},
	} {
		t.Run(name, func(t *testing.T) {
			b := beforeReportCases(t)
			for _, r := range tt.rows {
				b.insert(r)
			}
			for _, n := range tt.coop {
				must(t, b.exec(`INSERT INTO seller.report_cooperation_requests (report_id, template, requested_by_admin_id, requested_at) VALUES ($1::uuid, 'ASSIST_INVESTIGATION', 5, now())`, id(n)))
			}
			ids := func(ns []int) []string {
				out := make([]string, len(ns))
				for i, n := range ns {
					out[i] = id(n)
				}
				return out
			}

			err := b.apply()
			if err == nil {
				t.Fatal("有沒有誠實對應的列時 migration 必須失敗")
			}
			if listed := strings.Join(ids(tt.refused), ", "); !strings.Contains(err.Error(), listed) {
				t.Errorf("錯誤訊息要依序列出該處理的通報 %s：%v", listed, err)
			}
			for _, spared := range ids(tt.spared) {
				if strings.Contains(err.Error(), spared) {
					t.Errorf("沒問題的通報 %s 不該被列出：%v", spared, err)
				}
			}
			if n := countOf(t, b.d, "SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'seller' AND c.relname IN ('cases', 'case_referrals', 'report_supplements', 'report_case_moves')"); n != 0 {
				t.Errorf("失敗的 migration 留下了 %d 張新表", n)
			}
			if n := countOf(t, b.d, "SELECT count(*) FROM information_schema.columns WHERE table_schema = 'seller' AND table_name = 'reports' AND column_name IN ('status', 'severity', 'case_id', 'outcome')"); n != 2 {
				t.Errorf("失敗的 migration 改了通報的欄位：status、severity 該還在、case_id、outcome 該還沒有（找到 %d 個）", n)
			}
			if n := countOf(t, b.d, "SELECT count(*) FROM seller.reports"); n != int64(len(tt.rows)) {
				t.Errorf("通報 %d 筆，預期 %d", n, len(tt.rows))
			}

			must(t, b.exec("DELETE FROM seller.report_cooperation_requests WHERE report_id = ANY($1::uuid[])", ids(tt.refused)))
			must(t, b.exec("DELETE FROM seller.reports WHERE id = ANY($1::uuid[])", ids(tt.refused)))
			if err := b.apply(); err != nil {
				t.Fatalf("處理掉被列出的通報後 migration 應該成功：%v", err)
			}
			if n := countOf(t, b.d, "SELECT count(*) FROM seller.reports"); n != int64(len(tt.rows)-len(tt.refused)) {
				t.Errorf("成功之後通報 %d 筆，預期 %d", n, len(tt.rows)-len(tt.refused))
			}
		})
	}
}

func TestSubmissionSeqMigrationRenumbersEvidenceWithinEachSubmission(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	files, err := fs.Glob(Migrations(), "*.sql")
	must(t, err)
	at := slices.IndexFunc(files, func(name string) bool { return strings.HasSuffix(name, "_seller_report_submission_seq.sql") })
	if at < 1 {
		t.Fatalf("找不到 seller_report_submission_seq 的 migration：%v", files)
	}
	d := pg.NewDB(t)
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := d.Pool().Exec(ctx, sql, args...)
		must(t, err)
	}
	for _, name := range files[:at] {
		raw, err := fs.ReadFile(Migrations(), name)
		must(t, err)
		exec(string(raw))
	}
	exec("INSERT INTO seller.stores (store_code, account_id, store_name, created_at, updated_at) VALUES (2600000803, 953, 'x', now(), now())")
	const report, other = "0199dddd-0000-7000-8000-000000000001", "0199dddd-0000-7000-8000-000000000002"
	supplement := func(n int) string { return fmt.Sprintf("0199dddd-0000-7000-8000-0000000001%02d", n) }
	for i, id := range []string{report, other} {
		exec(`INSERT INTO seller.reports (id, store_id, category, description, reporter_buyer_id, created_at, updated_at)
			SELECT $1::uuid, store_id, 'FRAUD', 'x', $2::bigint, $3::timestamptz, $3::timestamptz FROM seller.stores WHERE store_code = 2600000803`, id, 2000+i, reportCasesTime(1))
	}
	for n, hour := range map[int]int{3: 2, 2: 3, 1: 4} {
		exec(`INSERT INTO seller.report_supplements (id, report_id, description, created_at) VALUES ($1::uuid, $2::uuid, 'x', $3::timestamptz)`, supplement(n), report, reportCasesTime(hour))
	}
	exec(`INSERT INTO seller.report_supplements (id, report_id, description, created_at) VALUES ($1::uuid, $2::uuid, 'x', $3::timestamptz)`, supplement(9), other, reportCasesTime(2))
	evidence := func(reportID string, position int, supplementID *string) {
		exec(`INSERT INTO seller.report_evidence (report_id, position, supplement_id, asset_id, object_key) VALUES ($1::uuid, $2, $3::uuid, $4, 'k')`,
			reportID, position, supplementID, fmt.Sprintf("%s-%d", reportID[len(reportID)-2:], position))
	}
	s3, s1, s9 := supplement(3), supplement(1), supplement(9)
	evidence(report, 0, nil)
	evidence(report, 1, nil)
	for _, p := range []int{2, 3, 4} {
		evidence(report, p, &s3)
	}
	evidence(report, 5, &s1)
	evidence(other, 0, nil)
	evidence(other, 1, &s9)
	access := func(n int) string { return fmt.Sprintf("0199dddd-0000-7000-8000-0000000002%02d", n) }
	for n, a := range []struct {
		reportID string
		position int
	}{{report, 3}, {report, 5}, {other, 1}} {
		exec(`INSERT INTO seller.evidence_accesses (access_id, report_id, position, admin_id, accessed_at) VALUES ($1::uuid, $2::uuid, $3, 9, now())`, access(n+1), a.reportID, a.position)
	}

	raw, err := fs.ReadFile(Migrations(), files[at])
	must(t, err)
	exec(string(raw))

	type key struct {
		report string
		seq    int
		pos    int
	}
	rows, err := d.Pool().Query(ctx, `SELECT report_id::text, submission_seq, position, asset_id, coalesce(supplement_id::text, '') FROM seller.report_evidence`)
	must(t, err)
	got := map[key]string{}
	for rows.Next() {
		var k key
		var asset, supp string
		must(t, rows.Scan(&k.report, &k.seq, &k.pos, &asset, &supp))
		got[k] = asset + "|" + supp
	}
	must(t, rows.Err())
	rows.Close()
	want := map[key]string{
		{report, 0, 0}: "01-0|", {report, 0, 1}: "01-1|",
		{report, 1, 0}: "01-2|" + s3, {report, 1, 1}: "01-3|" + s3, {report, 1, 2}: "01-4|" + s3,
		{report, 3, 0}: "01-5|" + s1,
		{other, 0, 0}:  "02-0|", {other, 1, 0}: "02-1|" + s9,
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("佐證 %v，預期 %v", got, want)
	}
	for n, seq := range map[int]int{3: 1, 2: 2, 1: 3, 9: 1} {
		if c := countOf(t, d, "SELECT count(*) FROM seller.report_supplements WHERE id = $1::uuid AND seq = $2", supplement(n), seq); c != 1 {
			t.Errorf("補充 %d 的 seq 不是 %d", n, seq)
		}
	}
	for n, want := range map[int]string{1: "01-3", 2: "01-5", 3: "02-1"} {
		var asset string
		must(t, d.Pool().QueryRow(ctx, `SELECT e.asset_id FROM seller.evidence_accesses a JOIN seller.report_evidence e
			ON e.report_id = a.report_id AND e.submission_seq = a.submission_seq AND e.position = a.position
			WHERE a.access_id = $1::uuid`, access(n)).Scan(&asset))
		if asset != want {
			t.Errorf("讀取紀錄 %d 指向 %s，預期 %s", n, asset, want)
		}
	}
}

func TestSupplementsSeenSeqMigrationConvertsTheTimeMarkerToTheLatestSeenSupplement(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	files, err := fs.Glob(Migrations(), "*.sql")
	must(t, err)
	at := slices.IndexFunc(files, func(name string) bool { return strings.HasSuffix(name, "_seller_supplements_seen_seq.sql") })
	if at < 1 {
		t.Fatalf("找不到 seller_supplements_seen_seq 的 migration：%v", files)
	}
	d := pg.NewDB(t)
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := d.Pool().Exec(ctx, sql, args...)
		must(t, err)
	}
	for _, name := range files[:at] {
		raw, err := fs.ReadFile(Migrations(), name)
		must(t, err)
		exec(string(raw))
	}
	exec("INSERT INTO seller.stores (store_code, account_id, store_name, created_at, updated_at) VALUES (2600000804, 954, 'x', now(), now())")
	report := func(n int) string { return fmt.Sprintf("0199eeee-0000-7000-8000-0000000000%02d", n) }
	supplement := func(r, n int) string { return fmt.Sprintf("0199eeee-0000-7000-8000-00000001%02d%02d", r, n) }
	seen := map[int]*time.Time{}
	at2 := reportCasesTime(3)
	late := reportCasesTime(9)
	seen[1], seen[2], seen[4], seen[5] = &at2, &at2, &late, &late
	between := reportCasesTime(3).Add(30 * time.Minute)
	seen[1] = &between
	count := map[int]int{1: 3, 2: 3, 3: 3, 4: 3, 5: 0}
	for r := 1; r <= 5; r++ {
		exec(`INSERT INTO seller.reports (id, store_id, category, description, reporter_buyer_id, supplements_seen_at, created_at, updated_at)
			SELECT $1::uuid, store_id, 'FRAUD', 'x', $2::bigint, $3::timestamptz, $4::timestamptz, $4::timestamptz FROM seller.stores WHERE store_code = 2600000804`,
			report(r), 3000+r, seen[r], reportCasesTime(1))
		for n := 1; n <= count[r]; n++ {
			exec(`INSERT INTO seller.report_supplements (id, report_id, description, created_at, seq) VALUES ($1::uuid, $2::uuid, 'x', $3::timestamptz, $4)`,
				supplement(r, n), report(r), reportCasesTime(1+n), n)
		}
	}
	raw, err := fs.ReadFile(Migrations(), files[at])
	must(t, err)
	exec(string(raw))
	for r, want := range map[int]int{1: 2, 2: 2, 3: 0, 4: 3, 5: 0} {
		var got int
		must(t, d.Pool().QueryRow(ctx, "SELECT supplements_seen_seq FROM seller.reports WHERE id = $1::uuid", report(r)).Scan(&got))
		if got != want {
			t.Errorf("通報 %d 的 supplements_seen_seq=%d，預期 %d", r, got, want)
		}
	}
	if n := countOf(t, d, "SELECT count(*) FROM information_schema.columns WHERE table_schema = 'seller' AND table_name = 'reports' AND column_name = 'supplements_seen_at'"); n != 0 {
		t.Error("舊的 supplements_seen_at 要移除")
	}
	if _, err := d.Pool().Exec(ctx, "UPDATE seller.reports SET supplements_seen_seq = 11"); err == nil {
		t.Error("supplements_seen_seq 超過 10 要被 CHECK 擋下")
	}
}

func TestCooperationRequestsMigrationRefusesExistingRows(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t)
	files, err := fs.Glob(Migrations(), "*.sql")
	must(t, err)
	at := slices.IndexFunc(files, func(name string) bool { return strings.HasSuffix(name, "_seller_drop_cooperation_requests.sql") })
	if at < 1 {
		t.Fatalf("找不到 seller_drop_cooperation_requests 的 migration：%v", files)
	}
	exec := func(sql string, args ...any) error {
		_, err := d.Pool().Exec(ctx, sql, args...)
		return err
	}
	body := func(name string) string {
		raw, err := fs.ReadFile(Migrations(), name)
		must(t, err)
		return string(raw)
	}
	for _, name := range files[:at] {
		must(t, exec(body(name)))
	}
	const first, second = "0199dddd-0000-7000-8000-000000000001", "0199dddd-0000-7000-8000-000000000002"
	must(t, exec("INSERT INTO seller.stores (store_code, account_id, store_name, created_at, updated_at) VALUES (2600000901, 961, 'x', now(), now())"))
	for i, id := range []string{first, second} {
		must(t, exec(`INSERT INTO seller.reports (id, store_id, category, description, reporter_buyer_id, created_at, updated_at)
			SELECT $1::uuid, store_id, 'FRAUD', 'x', $2::bigint, now(), now() FROM seller.stores WHERE store_code = 2600000901`, id, 4000+i))
	}
	must(t, exec(`INSERT INTO seller.report_cooperation_requests (report_id, template, requested_by_admin_id, requested_at)
		VALUES ($1::uuid, 'ASSIST_INVESTIGATION', 5, now()), ($1::uuid, 'TEMPORARY_TAKEDOWN_SELF_CHECK', 5, now()), ($2::uuid, 'ASSIST_INVESTIGATION', 5, now())`, first, second))

	err = exec(body(files[at]))
	if err == nil || !strings.Contains(err.Error(), first) || !strings.Contains(err.Error(), second) || strings.Count(err.Error(), first) != 1 {
		t.Fatalf("有列時要失敗並列出每個通報 ID 一次：%v", err)
	}
	if n := countOf(t, d, "SELECT count(*) FROM seller.report_cooperation_requests"); n != 3 {
		t.Fatalf("失敗的 migration 不能動資料：%d 列", n)
	}
	must(t, exec("DELETE FROM seller.report_cooperation_requests"))
	must(t, exec(body(files[at])))
	if n := countOf(t, d, "SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'seller' AND c.relname = 'report_cooperation_requests'"); n != 0 {
		t.Fatal("沒有列時要刪表")
	}
}

func TestCaseReferralV2KeepsExistingReferralsAsReferred(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	files, err := fs.Glob(Migrations(), "*.sql")
	must(t, err)
	at := slices.IndexFunc(files, func(name string) bool { return strings.HasSuffix(name, "_seller_case_referral_v2.sql") })
	if at < 1 {
		t.Fatalf("找不到 seller_case_referral_v2 的 migration：%v", files)
	}
	d := pg.NewDB(t)
	exec := func(sql string, args ...any) error {
		_, err := d.Pool().Exec(ctx, sql, args...)
		return err
	}
	for _, name := range files[:at] {
		raw, err := fs.ReadFile(Migrations(), name)
		must(t, err)
		must(t, exec(string(raw)))
	}
	must(t, exec("INSERT INTO seller.stores (store_code, account_id, store_name, created_at, updated_at) VALUES (2600000950, 971, 'x', now(), now())"))
	const first, second = "0199ffff-0000-7000-8000-000000000001", "0199ffff-0000-7000-8000-000000000002"
	for _, id := range []string{first, second} {
		must(t, exec(`INSERT INTO seller.cases (id, store_id, category, severity, opened_at, opened_by_admin_id, updated_at)
			SELECT $1::uuid, store_id, 'FOOD_SAFETY', 'LOW', now() - interval '2 days', 1, now() - interval '2 days' FROM seller.stores WHERE store_code = 2600000950`, id))
		if id == first {
			must(t, exec(`UPDATE seller.cases SET closed_at = now() - interval '1 day', closed_by_admin_id = 1, close_reason = 'NO_REPORTS' WHERE id = $1::uuid`, id))
		}
	}
	must(t, exec(`INSERT INTO seller.case_referrals (case_id, category, channel, reference_no, referred_at, admin_id) VALUES ($1::uuid, 'FOOD_SAFETY', 'HOTLINE_1919', 'F-1', '2026-10-02 03:04:05+00', 9)`, first))
	must(t, exec(string(mustRead(t, files[at]))))
	var outcome, channel, ref string
	var followUp *time.Time
	var admin int64
	var recorded time.Time
	must(t, d.Pool().QueryRow(ctx, "SELECT outcome, channel, reference_no, follow_up_on, recorded_by_admin_id, recorded_at FROM seller.case_referrals WHERE case_id = $1::uuid", first).
		Scan(&outcome, &channel, &ref, &followUp, &admin, &recorded))
	if outcome != "REFERRED" || channel != "HOTLINE_1919" || ref != "F-1" || followUp != nil || admin != 9 || !recorded.Equal(time.Date(2026, 10, 2, 3, 4, 5, 0, time.UTC)) {
		t.Fatalf("既有的轉報：%s %s %s %v %d %v", outcome, channel, ref, followUp, admin, recorded)
	}
	must(t, exec("INSERT INTO seller.case_referral_replies (id, case_id, body, received_on, recorded_by_admin_id, recorded_at) VALUES (uuidv7(), $1::uuid, 'x', current_date, 1, now())", first))
	if err := exec("INSERT INTO seller.case_referral_replies (id, case_id, body, received_on, recorded_by_admin_id, recorded_at) VALUES (uuidv7(), $1::uuid, 'x', current_date, 1, now())", second); err == nil {
		t.Error("沒有轉報紀錄的案件不能有回覆")
	}
	must(t, exec(`INSERT INTO seller.case_referrals (case_id, category, outcome, waiver_reason, recorded_at, recorded_by_admin_id) VALUES ($1::uuid, 'FOOD_SAFETY', 'WAIVED', '主管機關已經介入', now(), 1)`, second))
	if err := exec("INSERT INTO seller.case_referral_replies (id, case_id, body, received_on, recorded_by_admin_id, recorded_at) VALUES (uuidv7(), $1::uuid, 'x', current_date, 1, now())", second); err == nil {
		t.Error("不轉報的案件不能有回覆")
	}
}

func mustRead(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := fs.ReadFile(Migrations(), name)
	must(t, err)
	return raw
}

func TestFindingReportsMigrationMovesTheSingleSourceReport(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t)
	files, err := fs.Glob(Migrations(), "*.sql")
	must(t, err)
	at := slices.IndexFunc(files, func(name string) bool { return strings.HasSuffix(name, "_seller_finding_reports.sql") })
	if at < 1 {
		t.Fatalf("migrations=%v", files)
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
	exec("INSERT INTO seller.stores (store_code, account_id, store_name, created_at, updated_at) VALUES (2600000003, 31, 'a', now(), now())")
	exec("INSERT INTO seller.reports (id, store_id, category, description, reporter_buyer_id, created_at, updated_at) SELECT uuidv7(), store_id, 'FRAUD', 'x', 5, now(), now() FROM seller.stores WHERE store_code = 2600000003")
	exec("ALTER TABLE seller.violations DROP CONSTRAINT violations_origin_measure_fkey")
	insert := "INSERT INTO seller.violations (id, store_id, account_id, source_report_id, category, severity, origin_measure_id, created_by_admin_id, created_at, updated_at) " +
		"SELECT uuidv7(), s.store_id, s.account_id, (SELECT id FROM seller.reports LIMIT 1) IF_SOURCE, 'FRAUD', 'LOW', uuidv7(), 7, now(), now() FROM seller.stores s WHERE s.store_code = 2600000003"
	exec(strings.Replace(insert, "IF_SOURCE", "", 1))
	exec(strings.Replace(insert, "(SELECT id FROM seller.reports LIMIT 1) IF_SOURCE", "NULL", 1))
	exec(body(files[at]))
	var links, withReport, columns int64
	must(t, d.Pool().QueryRow(ctx, "SELECT count(*), count(*) FILTER (WHERE report_id = (SELECT id FROM seller.reports)) FROM seller.finding_reports").Scan(&links, &withReport))
	must(t, d.Pool().QueryRow(ctx, "SELECT count(*) FROM information_schema.columns WHERE table_schema='seller' AND table_name='violations' AND column_name='source_report_id'").Scan(&columns))
	if links != 1 || withReport != 1 || columns != 0 {
		t.Fatalf("links=%d matching=%d source_report_id columns=%d", links, withReport, columns)
	}
}

func TestGovernanceMigrationAppliesOnADatabaseWithSevenAData(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t)
	files, err := fs.Glob(Migrations(), "*.sql")
	must(t, err)
	if len(files) < 2 || !strings.HasSuffix(files[0], "_seller_core.sql") || !strings.HasSuffix(files[1], "_seller_governance.sql") {
		t.Fatalf("migrations=%v", files)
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
	exec(body(files[0]))
	exec("INSERT INTO seller.stores (store_code, account_id, store_name, suspension, created_at, updated_at) VALUES (2600000001, 11, 'a', 'ADMIN', now(), now())")
	exec("INSERT INTO seller.suspensions (store_id, reason, detail, suspended_by_admin_id, suspended_at, lifted_by_admin_id, lifted_at) VALUES (1, 'OTHER', '舊', 5, now() - interval '2 days', 6, now() - interval '1 day')")
	exec("INSERT INTO seller.suspensions (store_id, reason, suspended_by_admin_id, suspended_at) VALUES (1, 'POLICY_VIOLATION', 7, now())")
	exec("INSERT INTO seller.suspension_periods (store_id, started_at) VALUES (1, now())")
	exec(body(files[1]))
	var sources, distinctIDs, nullIDs int64
	must(t, d.Pool().QueryRow(ctx, "SELECT count(*) FILTER (WHERE source = 'ADMIN'), count(DISTINCT suspension_id), count(*) FILTER (WHERE suspension_id IS NULL) FROM seller.suspensions").Scan(&sources, &distinctIDs, &nullIDs))
	if sources != 2 || distinctIDs != 2 || nullIDs != 0 {
		t.Fatalf("admin rows=%d distinct ids=%d null ids=%d", sources, distinctIDs, nullIDs)
	}
	var idType string
	var storeColumn, openPeriods, activeAdmin int64
	must(t, d.Pool().QueryRow(ctx, "SELECT data_type FROM information_schema.columns WHERE table_schema='seller' AND table_name='suspensions' AND column_name='suspension_id'").Scan(&idType))
	must(t, d.Pool().QueryRow(ctx, "SELECT count(*) FROM information_schema.columns WHERE table_schema='seller' AND table_name='stores' AND column_name='suspension'").Scan(&storeColumn))
	must(t, d.Pool().QueryRow(ctx, "SELECT count(*) FROM seller.suspension_periods WHERE ended_at IS NULL").Scan(&openPeriods))
	must(t, d.Pool().QueryRow(ctx, "SELECT count(*) FROM seller.suspensions WHERE source = 'ADMIN' AND lifted_at IS NULL AND reason = 'POLICY_VIOLATION'").Scan(&activeAdmin))
	if idType != "uuid" || storeColumn != 0 || openPeriods != 1 || activeAdmin != 1 {
		t.Fatalf("id type=%s stores.suspension columns=%d open periods=%d active admin rows=%d", idType, storeColumn, openPeriods, activeAdmin)
	}
}

func TestSuspensionAccountIDMigrationBackfillsFromTheStore(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t)
	files, err := fs.Glob(Migrations(), "*.sql")
	must(t, err)
	at := slices.IndexFunc(files, func(name string) bool { return strings.HasSuffix(name, "_suspension_account_id.sql") })
	if at < 1 {
		t.Fatalf("migrations=%v", files)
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
	exec("INSERT INTO seller.stores (store_code, account_id, store_name, created_at, updated_at) VALUES (2600000002, 21, 'a', now(), now())")
	exec("INSERT INTO seller.store_exposures (store_id) SELECT store_id FROM seller.stores WHERE store_code = 2600000002")
	exec("INSERT INTO seller.suspensions (suspension_id, store_id, source, reason, suspended_by_admin_id, suspended_at) SELECT uuidv7(), store_id, 'ADMIN', 'POLICY_VIOLATION', 7, now() FROM seller.stores WHERE store_code = 2600000002")
	exec(body(files[at]))
	var accountID int64
	var nullable string
	must(t, d.Pool().QueryRow(ctx, "SELECT account_id FROM seller.suspensions").Scan(&accountID))
	must(t, d.Pool().QueryRow(ctx, "SELECT is_nullable FROM information_schema.columns WHERE table_schema='seller' AND table_name='suspensions' AND column_name='account_id'").Scan(&nullable))
	if accountID != 21 || nullable != "NO" {
		t.Fatalf("account_id=%d（要回填成店家的 21）、is_nullable=%s（要是 NO）", accountID, nullable)
	}
}
