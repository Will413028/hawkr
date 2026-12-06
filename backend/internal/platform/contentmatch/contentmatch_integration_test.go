//go:build integration

package contentmatch_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type fixture struct {
	database *db.DB
	module   *contentmatch.Module
	now      time.Time
}

type queryRecorder struct {
	db.DBTX
	sql   string
	args  []any
	execs []recordedExec
}

type recordedExec struct {
	sql  string
	args []any
	plan []string
}

func (r *queryRecorder) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	r.sql, r.args = sql, args
	return r.DBTX.Query(ctx, sql, args...)
}

func (r *queryRecorder) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	rows, err := r.DBTX.Query(ctx, "EXPLAIN (COSTS OFF) "+sql, args...)
	if err != nil {
		return pgconn.CommandTag{}, err
	}
	defer rows.Close()
	record := recordedExec{sql: sql, args: args}
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return pgconn.CommandTag{}, err
		}
		record.plan = append(record.plan, line)
	}
	if err := rows.Err(); err != nil {
		return pgconn.CommandTag{}, err
	}
	r.execs = append(r.execs, record)
	return pgconn.NewCommandTag("UPDATE 0"), nil
}

func setup(t *testing.T) *fixture {
	t.Helper()
	database := pg.NewDB(t, testdb.Migrations(
		migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
		migrate.Module{Name: bizcalendar.Schema, Dir: bizcalendar.Migrations()},
		migrate.Module{Name: contentmatch.Schema, Dir: contentmatch.Migrations()},
	))
	now := time.Date(2026, 5, 4, 9, 0, 0, 0, time.UTC)
	if _, err := database.Conn(t.Context()).Exec(t.Context(), `
INSERT INTO bizcalendar.days (day, holiday, note)
SELECT d::date, false, ''
FROM generate_series('2026-01-01'::date, '2026-12-31'::date, '1 day'::interval) d`); err != nil {
		t.Fatal(err)
	}
	calendar := bizcalendar.New(database, adminaudit.New(database, func() time.Time { return now }), events.NewBus())
	return &fixture{
		database: database, now: now,
		module: contentmatch.New(database, calendar, func() time.Time { return now }, uuid.NewV7),
	}
}

func (f *fixture) register(t *testing.T, measureID uuid.UUID, owner int64, linked []int64, endsAt *time.Time, seed byte) uuid.UUID {
	return f.registerWith(t, measureID, measureID, []contentkind.Kind{contentkind.Product}, contentkind.Product, owner, linked, endsAt, seed)
}

func (f *fixture) registerWith(t *testing.T, measureID, rootMeasureID uuid.UUID, applicableKinds []contentkind.Kind, entryKind contentkind.Kind, owner int64, linked []int64, endsAt *time.Time, seed byte) uuid.UUID {
	t.Helper()
	id := uuid.NewV7()
	contentID := uuid.NewV7()
	var hash pdq.Hash
	for i := range hash {
		hash[i] = seed + byte(i)
	}
	err := f.database.InTx(t.Context(), func(ctx context.Context) error {
		return f.module.Register(ctx, f.database.Conn(ctx), contentmatch.Registration{
			ID: id, MeasureID: measureID, RootMeasureID: rootMeasureID, ApplicableKinds: applicableKinds, ContentKind: entryKind, ContentID: contentID,
			OwnerAccountID: owner, LinkedAccountIDs: linked, Fingerprint: hash, Quality: 88,
			Title: "商品標題", EndsAt: endsAt, CreatedAt: f.now,
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestCandidatesApplyMeasureAndRetentionTimeWithoutCleanup(t *testing.T) {
	t.Parallel()
	f := setup(t)
	at := f.now
	future := at.Add(24 * time.Hour)
	ended := at.Add(-24 * time.Hour)
	expired := at.Add(-181 * 24 * time.Hour)
	f.register(t, uuid.NewV7(), 101, []int64{202}, nil, 1)
	f.register(t, uuid.NewV7(), 101, []int64{202}, &future, 2)
	f.register(t, uuid.NewV7(), 101, []int64{202}, &ended, 3)
	f.register(t, uuid.NewV7(), 101, []int64{202}, &expired, 4)

	linked, err := f.module.Candidates(t.Context(), f.database.Conn(t.Context()), at, 202, contentkind.Product)
	if err != nil {
		t.Fatal(err)
	}
	if len(linked) != 2 {
		t.Fatalf("ended and expired entries must not match a linked account before cleanup: got %d candidates", len(linked))
	}
	for _, candidate := range linked {
		if candidate.EndsAt != nil && !candidate.EndsAt.After(at) {
			t.Errorf("ended entry matched linked account: %+v", candidate)
		}
	}
	owner, err := f.module.Candidates(t.Context(), f.database.Conn(t.Context()), at, 101, contentkind.Product)
	if err != nil {
		t.Fatal(err)
	}
	if len(owner) != 3 {
		t.Fatalf("owner must match active and retained entries but not expired: got %d candidates", len(owner))
	}
	retentionEnd, err := f.module.Candidates(t.Context(), f.database.Conn(t.Context()), ended.Add(180*24*time.Hour), 202, contentkind.Product)
	if err != nil {
		t.Fatal(err)
	}
	if len(retentionEnd) != 1 || retentionEnd[0].EndsAt != nil {
		t.Fatalf("only the entry without an end date must still match the linked account after retention: %+v", retentionEnd)
	}
}

func TestCandidatesFilterLinkedAccountByApplicableContentKind(t *testing.T) {
	t.Parallel()
	f := setup(t)
	measureID := uuid.NewV7()
	f.registerWith(t, measureID, measureID, nil, contentkind.Product, 101, []int64{202}, nil, 5)

	product, err := f.module.Candidates(t.Context(), f.database.Conn(t.Context()), f.now, 202, contentkind.Product)
	if err != nil {
		t.Fatal(err)
	}
	if len(product) != 1 || product[0].MeasureID != measureID {
		t.Fatalf("linked account must match the entry's own PRODUCT kind: %+v", product)
	}
	post, err := f.module.Candidates(t.Context(), f.database.Conn(t.Context()), f.now, 202, contentkind.Post)
	if err != nil {
		t.Fatal(err)
	}
	if len(post) != 0 {
		t.Fatalf("linked account must filter out a POST query when only PRODUCT applies: %+v", post)
	}
}

func TestCandidatesUseLinkedAccountsGINIndex(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	if _, err := f.database.Conn(ctx).Exec(ctx, `
INSERT INTO contentmatch.bank_entries (
    id, measure_id, root_measure_id, applicable_kinds, content_kind, content_id, owner_account_id, linked_account_ids,
    pdq_hash, pdq_quality, title, ends_at, created_at
)
SELECT md5('bank-' || g)::uuid, md5('measure-' || g)::uuid, md5('measure-' || g)::uuid, ARRAY['PRODUCT']::text[], 'PRODUCT', md5('content-' || g)::uuid,
       1000000 + g,
       CASE WHEN g % 2000 = 0 THEN ARRAY[424242]::bigint[] ELSE ARRAY[2000000 + g]::bigint[] END,
       decode(repeat('ab', 32), 'hex'), 80, 'title', NULL, now()
FROM generate_series(1, 40000) g`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.database.Conn(ctx).Exec(ctx, `ANALYZE contentmatch.bank_entries`); err != nil {
		t.Fatal(err)
	}
	recorder := &queryRecorder{DBTX: f.database.Conn(ctx)}
	candidates, err := f.module.Candidates(ctx, recorder, f.now, 424242, contentkind.Product)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 20 {
		t.Fatalf("linked account candidate count = %d, want 20", len(candidates))
	}
	rows, err := f.database.Conn(ctx).Query(ctx, "EXPLAIN (COSTS OFF) "+recorder.sql, recorder.args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	t.Logf("CandidateBankEntries actual query:\n%s\nplan:\n%s", recorder.sql, strings.Join(plan, "\n"))
	if !strings.Contains(strings.Join(plan, "\n"), "bank_entries_linked") {
		t.Fatalf("candidate query must use the bank_entries_linked GIN index:\n%s", strings.Join(plan, "\n"))
	}
}

func TestCleanupQueriesUseEndedEntriesIndexRanges(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	if _, err := f.database.Conn(ctx).Exec(ctx, `
INSERT INTO contentmatch.bank_entries (
    id, measure_id, root_measure_id, applicable_kinds, content_kind, content_id, owner_account_id, linked_account_ids,
    pdq_hash, pdq_quality, title, ends_at, created_at
)
SELECT md5('cleanup-bank-' || g)::uuid, md5('cleanup-measure-' || g)::uuid, md5('cleanup-measure-' || g)::uuid, ARRAY['PRODUCT']::text[], 'PRODUCT', md5('cleanup-content-' || g)::uuid,
       1000000 + g,
       CASE WHEN g % 2 = 0 THEN ARRAY[424242]::bigint[] ELSE ARRAY[2000000 + g]::bigint[] END,
       decode(repeat('cd', 32), 'hex'), 80, 'cleanup title',
       CASE WHEN g <= 1000 THEN $1::timestamptz - INTERVAL '1 day'
            WHEN g <= 2000 THEN $1::timestamptz - INTERVAL '181 days'
            ELSE $1::timestamptz + INTERVAL '30 days' END,
       $1::timestamptz
FROM generate_series(1, 40000) g`, f.now); err != nil {
		t.Fatal(err)
	}
	if _, err := f.database.Conn(ctx).Exec(ctx, `ANALYZE contentmatch.bank_entries`); err != nil {
		t.Fatal(err)
	}
	recorder := &queryRecorder{DBTX: f.database.Conn(ctx)}
	if _, err := store.ClearEndedLinkedAccounts(ctx, recorder, f.now, 64); err != nil {
		t.Fatal(err)
	}
	if _, err := store.DeleteExpiredBankEntries(ctx, recorder, f.now, 64); err != nil {
		t.Fatal(err)
	}
	if len(recorder.execs) != 2 {
		t.Fatalf("cleanup Exec calls = %d, want 2", len(recorder.execs))
	}
	requirePlanIndexRange := func(label string, record recordedExec, condition string) {
		t.Helper()
		plan := strings.Join(record.plan, "\n")
		if !strings.Contains(plan, "bank_entries_ended") {
			t.Fatalf("%s must use bank_entries_ended:\nquery:\n%s\nplan:\n%s", label, record.sql, plan)
		}
		indexCond := ""
		for _, line := range record.plan {
			if strings.Contains(line, "Index Cond:") {
				indexCond += line + "\n"
			}
		}
		if !strings.Contains(indexCond, condition) {
			t.Fatalf("%s must use ends_at range in Index Cond, want %q:\nquery:\n%s\nplan:\n%s", label, condition, record.sql, plan)
		}
		t.Logf("%s actual Exec query:\n%s\nplan:\n%s", label, record.sql, plan)
	}
	requirePlanIndexRange("ClearEndedLinkedAccounts", recorder.execs[0], "ends_at >")
	requirePlanIndexRange("DeleteExpiredBankEntries", recorder.execs[1], "ends_at <=")
}

func TestCleanupClearsExpiredLinkedAccountsAndDeletesExpiredEntries(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ended := f.now.Add(-24 * time.Hour)
	expired := f.now.Add(-181 * 24 * time.Hour)
	retainedID := f.register(t, uuid.NewV7(), 301, []int64{302, 303}, &ended, 5)
	expiredID := f.register(t, uuid.NewV7(), 301, []int64{302}, &expired, 6)

	if changed, err := f.module.CleanupExpired(t.Context()); err != nil || changed != 2 {
		t.Fatalf("cleanup changed=%d err=%v", changed, err)
	}
	var linked []int64
	if err := f.database.Conn(t.Context()).QueryRow(t.Context(), `SELECT linked_account_ids FROM contentmatch.bank_entries WHERE id = $1`, retainedID).Scan(&linked); err != nil {
		t.Fatal(err)
	}
	if len(linked) != 0 {
		t.Fatalf("ended entry retained linked account IDs: %v", linked)
	}
	var count int
	if err := f.database.Conn(t.Context()).QueryRow(t.Context(), `SELECT count(*) FROM contentmatch.bank_entries WHERE id = $1`, expiredID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("entry past retention remains: count=%d", count)
	}
	if changed, err := f.module.CleanupExpired(t.Context()); err != nil || changed != 0 {
		t.Fatalf("cleanup is not convergent: changed=%d err=%v", changed, err)
	}
}

func TestMeasureEventsUpdateAndRevokeBankEntries(t *testing.T) {
	t.Parallel()
	f := setup(t)
	measureID := uuid.NewV7()
	future := f.now.Add(30 * 24 * time.Hour)
	entryID := f.register(t, measureID, 351, []int64{352}, &future, 11)
	revised := f.now.Add(20 * 24 * time.Hour)
	if err := f.database.InTx(t.Context(), func(ctx context.Context) error {
		_, err := f.module.UpdateMeasureEndsAt(ctx, f.database.Conn(ctx), measureID, 2, &revised)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var storedEndsAt time.Time
	var revision int32
	if err := f.database.Conn(t.Context()).QueryRow(t.Context(), `SELECT ends_at, measure_revision FROM contentmatch.bank_entries WHERE id = $1`, entryID).Scan(&storedEndsAt, &revision); err != nil {
		t.Fatal(err)
	}
	if !storedEndsAt.Equal(revised) || revision != 2 {
		t.Fatalf("revision state = %s/%d", storedEndsAt, revision)
	}
	endedAt := f.now.Add(10 * 24 * time.Hour)
	if err := f.database.InTx(t.Context(), func(ctx context.Context) error {
		_, err := f.module.EndMeasure(ctx, f.database.Conn(ctx), measureID, endedAt)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	linked, err := f.module.Candidates(t.Context(), f.database.Conn(t.Context()), endedAt, 352, contentkind.Product)
	if err != nil {
		t.Fatal(err)
	}
	if len(linked) != 0 {
		t.Fatalf("linked account remained eligible after measure ended: %d", len(linked))
	}
	if err := f.database.InTx(t.Context(), func(ctx context.Context) error {
		_, err := f.module.RevokeMeasure(ctx, f.database.Conn(ctx), measureID, endedAt)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := f.database.Conn(t.Context()).QueryRow(t.Context(), `SELECT count(*) FROM contentmatch.bank_entries WHERE id = $1`, entryID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("revoked measure retained bank row: %d", count)
	}
	candidates, err := f.module.Candidates(t.Context(), f.database.Conn(t.Context()), endedAt, 351, contentkind.Product)
	if err != nil || len(candidates) != 0 {
		t.Fatalf("revoked measure candidates = %d, err=%v", len(candidates), err)
	}
}

func TestRevokedMeasureDoesNotReturnCandidate(t *testing.T) {
	t.Parallel()
	f := setup(t)
	measureID := uuid.NewV7()
	f.register(t, measureID, 355, nil, nil, 13)
	if err := f.database.InTx(t.Context(), func(ctx context.Context) error {
		_, err := f.module.RevokeMeasure(ctx, f.database.Conn(ctx), measureID, f.now)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	candidates, err := f.module.Candidates(t.Context(), f.database.Conn(t.Context()), f.now, 355, contentkind.Product)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 0 {
		t.Fatalf("revoked measure returned %d candidates", len(candidates))
	}
}

func TestRevokeClosesOpenReviewsAndPreservesClosedHistory(t *testing.T) {
	t.Parallel()
	f := setup(t)
	measureID := uuid.NewV7()
	bankEntryID := f.register(t, measureID, 371, nil, nil, 12)
	openInput := contentmatch.ReviewInput{
		BankEntryID: bankEntryID, ContentKind: contentkind.Product, ContentID: uuid.NewV7(),
		OwnerAccountID: 372, PDQDistance: 17, TitleJaccard: 0.6, CreatedAt: f.now,
	}
	confirmedInput := openInput
	confirmedInput.ContentID = uuid.NewV7()
	var openReview, confirmedReview contentmatch.Review
	confirmedAt := f.now.Add(10 * time.Minute)
	if err := f.database.InTx(t.Context(), func(ctx context.Context) error {
		var err error
		openReview, err = f.module.OpenReview(ctx, f.database.Conn(ctx), openInput)
		if err != nil {
			return err
		}
		confirmedReview, err = f.module.OpenReview(ctx, f.database.Conn(ctx), confirmedInput)
		if err != nil {
			return err
		}
		_, err = f.database.Conn(ctx).Exec(ctx, `UPDATE contentmatch.match_reviews
SET status = 'CONFIRMED', closed_at = $2, closed_by_admin_id = 773
WHERE match_review_id = $1`, confirmedReview.ID, confirmedAt)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	revokedAt := f.now.Add(time.Hour)
	var deleted int64
	if err := f.database.InTx(t.Context(), func(ctx context.Context) error {
		var err error
		deleted, err = f.module.RevokeMeasure(ctx, f.database.Conn(ctx), measureID, revokedAt)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if deleted != 1 {
		t.Fatalf("deleted bank entries = %d, want 1", deleted)
	}
	var openBankEntryID *uuid.UUID
	var openContentID uuid.UUID
	var openKind, openStatus string
	var openOwner int64
	var openCause *string
	var openAdmin *int64
	var openClosedAt *time.Time
	if err := f.database.Conn(t.Context()).QueryRow(t.Context(), `SELECT bank_entry_id, content_kind, content_id, owner_account_id, status, resolution_cause, closed_by_admin_id, closed_at
FROM contentmatch.match_reviews WHERE match_review_id = $1`, openReview.ID).Scan(
		&openBankEntryID, &openKind, &openContentID, &openOwner, &openStatus, &openCause, &openAdmin, &openClosedAt,
	); err != nil {
		t.Fatal(err)
	}
	if openBankEntryID != nil || openKind != string(openInput.ContentKind) || openContentID != openInput.ContentID || openOwner != openInput.OwnerAccountID || openStatus != "RELEASED" || openCause == nil || *openCause != string(contentmatch.ReviewResolutionBankEntryRevoked) || openAdmin != nil || openClosedAt == nil || !openClosedAt.Equal(revokedAt) {
		t.Fatalf("revoked open review = bank:%v kind:%s content:%v owner:%d status:%s cause:%v admin:%v closed:%v", openBankEntryID, openKind, openContentID, openOwner, openStatus, openCause, openAdmin, openClosedAt)
	}
	var confirmedBankEntryID *uuid.UUID
	var confirmedKind, confirmedStatus string
	var confirmedContentID uuid.UUID
	var confirmedOwner int64
	var confirmedCause *string
	var confirmedAdmin *int64
	var confirmedClosedAt *time.Time
	if err := f.database.Conn(t.Context()).QueryRow(t.Context(), `SELECT bank_entry_id, content_kind, content_id, owner_account_id, status, resolution_cause, closed_by_admin_id, closed_at
FROM contentmatch.match_reviews WHERE match_review_id = $1`, confirmedReview.ID).Scan(
		&confirmedBankEntryID, &confirmedKind, &confirmedContentID, &confirmedOwner, &confirmedStatus, &confirmedCause, &confirmedAdmin, &confirmedClosedAt,
	); err != nil {
		t.Fatal(err)
	}
	if confirmedBankEntryID != nil || confirmedKind != string(confirmedInput.ContentKind) || confirmedContentID != confirmedInput.ContentID || confirmedOwner != confirmedInput.OwnerAccountID || confirmedStatus != "CONFIRMED" || confirmedCause != nil || confirmedAdmin == nil || *confirmedAdmin != 773 || confirmedClosedAt == nil || !confirmedClosedAt.Equal(confirmedAt) {
		t.Fatalf("confirmed review changed on revoke: bank:%v kind:%s content:%s owner:%d status:%s cause:%v admin:%v closed:%v", confirmedBankEntryID, confirmedKind, confirmedContentID, confirmedOwner, confirmedStatus, confirmedCause, confirmedAdmin, confirmedClosedAt)
	}
	var published int
	if err := f.database.Conn(t.Context()).QueryRow(t.Context(), `SELECT count(*) FROM contentmatch.pub_review_items($1)`, revokedAt).Scan(&published); err != nil {
		t.Fatal(err)
	}
	if published != 0 {
		t.Fatalf("revoked reviews published as open: %d", published)
	}
}

func TestOpenReviewUsesBusinessDaysAndPublishesReviewSubject(t *testing.T) {
	t.Parallel()
	f := setup(t)
	bankEntryID := f.register(t, uuid.NewV7(), 401, nil, nil, 7)
	input := contentmatch.ReviewInput{
		BankEntryID: bankEntryID, ContentKind: contentkind.Post, ContentID: uuid.NewV7(),
		OwnerAccountID: 402, PDQDistance: 24, TitleJaccard: 0.7, CreatedAt: f.now,
	}
	var review contentmatch.Review
	if err := f.database.InTx(t.Context(), func(ctx context.Context) error {
		var err error
		review, err = f.module.OpenReview(ctx, f.database.Conn(ctx), input)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 5, 6, 0, 0, 0, 0, time.UTC); !review.DueAt.Equal(want) {
		t.Fatalf("due_at = %s, want %s", review.DueAt, want)
	}
	var status string
	var closedAt *time.Time
	if err := f.database.Conn(t.Context()).QueryRow(t.Context(), `SELECT status, closed_at FROM contentmatch.match_reviews WHERE match_review_id = $1`, review.ID).Scan(&status, &closedAt); err != nil {
		t.Fatal(err)
	}
	if status != "OPEN" || closedAt != nil {
		t.Fatalf("review state = %s/%v", status, closedAt)
	}
	rows, err := f.database.Conn(t.Context()).Query(t.Context(), `SELECT match_review_id, bank_entry_id, content_kind, content_id, owner_account_id, pdq_distance, title_jaccard, start_at, due_at FROM contentmatch.pub_review_items($1)`, f.now)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if !rows.Next() {
		t.Fatalf("open review missing from published queue: %v", rows.Err())
	}
	var gotID, gotBankID, gotContentID uuid.UUID
	var gotKind string
	var gotOwner int64
	var gotDistance int16
	var gotJaccard float64
	var gotStart, gotDue time.Time
	if err := rows.Scan(&gotID, &gotBankID, &gotKind, &gotContentID, &gotOwner, &gotDistance, &gotJaccard, &gotStart, &gotDue); err != nil {
		t.Fatal(err)
	}
	if gotID != review.ID || gotBankID != bankEntryID || gotKind != string(input.ContentKind) || gotContentID != input.ContentID || gotOwner != input.OwnerAccountID || gotDistance != input.PDQDistance || gotJaccard != input.TitleJaccard || !gotStart.Equal(f.now) || !gotDue.Equal(review.DueAt) {
		t.Fatalf("published review does not match stored review: %s %s %s %s %d %d %f %s %s", gotID, gotBankID, gotKind, gotContentID, gotOwner, gotDistance, gotJaccard, gotStart, gotDue)
	}
	if rows.Next() {
		t.Fatal("unexpected second open review")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if _, err := f.database.Conn(t.Context()).Exec(t.Context(), `UPDATE contentmatch.match_reviews SET status = 'CONFIRMED', closed_at = $2, closed_by_admin_id = 774 WHERE match_review_id = $1`, review.ID, f.now); err != nil {
		t.Fatal(err)
	}
	closed, err := f.database.Conn(t.Context()).Query(t.Context(), `SELECT match_review_id FROM contentmatch.pub_review_items($1)`, f.now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	defer closed.Close()
	if closed.Next() {
		t.Fatal("closed review remained in the published queue")
	}
	if err := closed.Err(); err != nil {
		t.Fatal(err)
	}
}

func TestCandidatesFilterByApplicableContentKind(t *testing.T) {
	t.Parallel()
	f := setup(t)
	measureID := uuid.NewV7()
	f.registerWith(t, measureID, measureID, nil, contentkind.Product, 501, nil, nil, 31)

	products, err := f.module.Candidates(t.Context(), f.database.Conn(t.Context()), f.now, 501, contentkind.Product)
	if err != nil {
		t.Fatal(err)
	}
	posts, err := f.module.Candidates(t.Context(), f.database.Conn(t.Context()), f.now, 501, contentkind.Post)
	if err != nil {
		t.Fatal(err)
	}
	if len(products) != 1 || len(posts) != 0 {
		t.Fatalf("applicable candidates: product=%d post=%d, want product=1 post=0", len(products), len(posts))
	}
}

func TestRegisterUnionsEntryKindIntoApplicableKinds(t *testing.T) {
	t.Parallel()
	f := setup(t)
	measureID := uuid.NewV7()
	entryID := f.registerWith(t, measureID, measureID, []contentkind.Kind{contentkind.Post}, contentkind.Product, 505, nil, nil, 34)

	var applicableKinds []string
	if err := f.database.Conn(t.Context()).QueryRow(t.Context(), `SELECT applicable_kinds FROM contentmatch.bank_entries WHERE id = $1`, entryID).Scan(&applicableKinds); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(applicableKinds, []string{"POST", "PRODUCT"}) {
		t.Fatalf("stored applicable kinds = %v, want entry kind unioned with category kinds", applicableKinds)
	}
	candidates, err := f.module.Candidates(t.Context(), f.database.Conn(t.Context()), f.now, 505, contentkind.Product)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 1 || candidates[0].ID != entryID {
		t.Fatalf("PRODUCT entry must remain a candidate for PRODUCT: %+v", candidates)
	}
	posts, err := f.module.Candidates(t.Context(), f.database.Conn(t.Context()), f.now, 505, contentkind.Post)
	if err != nil {
		t.Fatal(err)
	}
	if len(posts) != 1 || posts[0].ID != entryID {
		t.Fatalf("POST category kind must remain applicable: %+v", posts)
	}
}

func TestCandidateForDerivedEntryReportsRootMeasure(t *testing.T) {
	t.Parallel()
	f := setup(t)
	rootMeasureID := uuid.NewV7()
	derivedMeasureID := uuid.NewV7()
	f.registerWith(t, derivedMeasureID, rootMeasureID, []contentkind.Kind{contentkind.Product}, contentkind.Product, 502, nil, nil, 32)

	candidates, err := f.module.Candidates(t.Context(), f.database.Conn(t.Context()), f.now, 502, contentkind.Product)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 1 || candidates[0].RootMeasureID != rootMeasureID {
		t.Fatalf("derived candidate root = %+v, want %s", candidates, rootMeasureID)
	}
}

func TestMatchEventRetainedAfterEntryMeasureRevocation(t *testing.T) {
	t.Parallel()
	f := setup(t)
	rootMeasureID := uuid.NewV7()
	entryMeasureID := uuid.NewV7()
	entryID := f.registerWith(t, entryMeasureID, rootMeasureID, []contentkind.Kind{contentkind.Post}, contentkind.Product, 503, nil, nil, 33)
	candidates, err := f.module.Candidates(t.Context(), f.database.Conn(t.Context()), f.now, 503, contentkind.Post)
	if err != nil || len(candidates) != 1 || candidates[0].ID != entryID {
		t.Fatalf("entry candidate = %+v, err=%v", candidates, err)
	}
	input := contentmatch.MatchEventInput{
		ContentKind: contentkind.Post, ContentID: uuid.NewV7(), OwnerAccountID: 504,
		Entry: candidates[0], PDQDistance: 16, TitleJaccard: 0.75, CreatedAt: f.now,
	}
	var event contentmatch.MatchEvent
	if err := f.database.InTx(t.Context(), func(ctx context.Context) error {
		var err error
		event, err = f.module.RecordMatchEvent(ctx, f.database.Conn(ctx), input)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.database.InTx(t.Context(), func(ctx context.Context) error {
		_, err := f.module.RevokeMeasure(ctx, f.database.Conn(ctx), entryMeasureID, f.now)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	stored, err := f.module.MatchEventsByEntryMeasure(t.Context(), f.database.Conn(t.Context()), entryMeasureID)
	if err != nil {
		t.Fatal(err)
	}
	if len(stored) != 1 || stored[0].ID != event.ID || stored[0].BankEntryID != entryID || stored[0].RootMeasureID != rootMeasureID || stored[0].EntryMeasureID != entryMeasureID {
		t.Fatalf("event snapshot after entry deletion = %+v", stored)
	}
}
