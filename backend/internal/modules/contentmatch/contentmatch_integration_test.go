//go:build integration

package contentmatch_test

import (
	"context"
	"errors"
	"fmt"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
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
		migrate.Module{Name: contentmatch.Schema, Dir: contentmatch.Migrations()},
	))
	now := time.Date(2026, 5, 4, 9, 0, 0, 0, time.UTC)
	return &fixture{
		database: database, now: now,
		module: contentmatch.New(contentmatch.Deps{DB: database, Now: func() time.Time { return now }, NewID: uuid.NewV7}),
	}
}

func (f *fixture) register(t *testing.T, measureID ids.MeasureID, owner ids.AccountID, linked []ids.AccountID, endsAt *time.Time, seed byte) ids.BankEntryID {
	return f.registerWith(t, measureID, measureID, []contentkind.Kind{contentkind.Product}, contentkind.Product, owner, linked, endsAt, seed)
}

func (f *fixture) registerWith(t *testing.T, measureID, rootMeasureID ids.MeasureID, applicableKinds []contentkind.Kind, entryKind contentkind.Kind, owner ids.AccountID, linked []ids.AccountID, endsAt *time.Time, seed byte) ids.BankEntryID {
	t.Helper()
	id := ids.New[ids.BankEntryID](uuid.NewV7)
	contentID := uuid.NewV7()
	var hash pdq.Hash
	for i := range hash {
		hash[i] = seed + byte(i)
	}
	err := f.database.InTx(t.Context(), func(ctx context.Context) error {
		return f.module.Register(ctx, contentmatch.Registration{
			SnapshotID: uuid.NewV7(),
			AssetID:    ids.New[ids.AssetID](uuid.NewV7),
			ID:         id, MeasureID: measureID, RootMeasureID: rootMeasureID, ApplicableKinds: applicableKinds, ContentKind: entryKind, ContentID: contentID,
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
	f.register(t, ids.New[ids.MeasureID](uuid.NewV7), idfixture.Account(101), []ids.AccountID{idfixture.Account(202)}, nil, 1)
	f.register(t, ids.New[ids.MeasureID](uuid.NewV7), idfixture.Account(101), []ids.AccountID{idfixture.Account(202)}, &future, 2)
	f.register(t, ids.New[ids.MeasureID](uuid.NewV7), idfixture.Account(101), []ids.AccountID{idfixture.Account(202)}, &ended, 3)
	f.register(t, ids.New[ids.MeasureID](uuid.NewV7), idfixture.Account(101), []ids.AccountID{idfixture.Account(202)}, &expired, 4)

	linked, err := f.module.Candidates(t.Context(), at, idfixture.Account(202), contentkind.Product)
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
	owner, err := f.module.Candidates(t.Context(), at, idfixture.Account(101), contentkind.Product)
	if err != nil {
		t.Fatal(err)
	}
	if len(owner) != 3 {
		t.Fatalf("owner must match active and retained entries but not expired: got %d candidates", len(owner))
	}
	retentionEnd, err := f.module.Candidates(t.Context(), ended.Add(180*24*time.Hour), idfixture.Account(202), contentkind.Product)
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
	measureID := ids.New[ids.MeasureID](uuid.NewV7)
	f.registerWith(t, measureID, measureID, nil, contentkind.Product, idfixture.Account(101), []ids.AccountID{idfixture.Account(202)}, nil, 5)

	product, err := f.module.Candidates(t.Context(), f.now, idfixture.Account(202), contentkind.Product)
	if err != nil {
		t.Fatal(err)
	}
	if len(product) != 1 || product[0].MeasureID != measureID {
		t.Fatalf("linked account must match the entry's own PRODUCT kind: %+v", product)
	}
	post, err := f.module.Candidates(t.Context(), f.now, idfixture.Account(202), contentkind.Post)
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
    id, measure_id, root_measure_id, applicable_kinds, content_kind, content_id, snapshot_id, asset_id, owner_account_id, linked_account_ids,
    pdq_hash, pdq_quality, title, ends_at, created_at
)
SELECT md5('bank-' || g)::uuid, md5('measure-' || g)::uuid, md5('measure-' || g)::uuid, ARRAY['PRODUCT']::text[], 'PRODUCT', md5('content-' || g)::uuid, md5('snapshot-' || g)::uuid, md5('asset-' || g)::uuid,
       ('00000000-0000-7000-800a-' || lpad(to_hex(1000000 + g), 12, '0'))::uuid,
       CASE WHEN g % 2000 = 0 THEN ARRAY['00000000-0000-7000-800a-000000067932']::uuid[] ELSE ARRAY[('00000000-0000-7000-800a-' || lpad(to_hex(2000000 + g), 12, '0'))::uuid]::uuid[] END,
       decode(repeat('ab', 32), 'hex'), 80, 'title', NULL, now()
FROM generate_series(1, 40000) g`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.database.Conn(ctx).Exec(ctx, `ANALYZE contentmatch.bank_entries`); err != nil {
		t.Fatal(err)
	}
	recorder := &queryRecorder{DBTX: f.database.Conn(ctx)}
	candidates, err := store.New(recorder).CandidateBankEntries(ctx, store.CandidateBankEntriesParams{AccountID: idfixture.Account(424242).UUID(), Kind: string(contentkind.Product), At: f.now})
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
    id, measure_id, root_measure_id, applicable_kinds, content_kind, content_id, snapshot_id, asset_id, owner_account_id, linked_account_ids,
    pdq_hash, pdq_quality, title, ends_at, created_at
)
SELECT md5('cleanup-bank-' || g)::uuid, md5('cleanup-measure-' || g)::uuid, md5('cleanup-measure-' || g)::uuid, ARRAY['PRODUCT']::text[], 'PRODUCT', md5('cleanup-content-' || g)::uuid, md5('snapshot-' || g)::uuid, md5('asset-' || g)::uuid,
       ('00000000-0000-7000-800a-' || lpad(to_hex(1000000 + g), 12, '0'))::uuid,
       CASE WHEN g % 2 = 0 THEN ARRAY['00000000-0000-7000-800a-000000067932']::uuid[] ELSE ARRAY[('00000000-0000-7000-800a-' || lpad(to_hex(2000000 + g), 12, '0'))::uuid]::uuid[] END,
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
	if _, err := store.New(recorder).ClearEndedLinkedAccounts(ctx, store.ClearEndedLinkedAccountsParams{At: f.now, BatchSize: 64}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.New(recorder).DeleteExpiredBankEntries(ctx, store.DeleteExpiredBankEntriesParams{At: f.now, BatchSize: 64}); err != nil {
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
	retainedID := f.register(t, ids.New[ids.MeasureID](uuid.NewV7), idfixture.Account(301), []ids.AccountID{idfixture.Account(302), idfixture.Account(303)}, &ended, 5)
	expiredID := f.register(t, ids.New[ids.MeasureID](uuid.NewV7), idfixture.Account(301), []ids.AccountID{idfixture.Account(302)}, &expired, 6)

	if changed, err := f.module.CleanupExpired(t.Context()); err != nil || changed != 2 {
		t.Fatalf("cleanup changed=%d err=%v", changed, err)
	}
	var linked []ids.AccountID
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
	measureID := ids.New[ids.MeasureID](uuid.NewV7)
	future := f.now.Add(30 * 24 * time.Hour)
	entryID := f.register(t, measureID, idfixture.Account(351), []ids.AccountID{idfixture.Account(352)}, &future, 11)
	revised := f.now.Add(20 * 24 * time.Hour)
	if err := f.database.InTx(t.Context(), func(ctx context.Context) error {
		_, err := f.module.UpdateMeasureEndsAt(ctx, measureID, 2, &revised)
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
		_, err := f.module.EndMeasure(ctx, measureID, endedAt)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	linked, err := f.module.Candidates(t.Context(), endedAt, idfixture.Account(352), contentkind.Product)
	if err != nil {
		t.Fatal(err)
	}
	if len(linked) != 0 {
		t.Fatalf("linked account remained eligible after measure ended: %d", len(linked))
	}
	if err := f.database.InTx(t.Context(), func(ctx context.Context) error {
		_, err := f.module.RevokeMeasure(ctx, measureID)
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
	candidates, err := f.module.Candidates(t.Context(), endedAt, idfixture.Account(351), contentkind.Product)
	if err != nil || len(candidates) != 0 {
		t.Fatalf("revoked measure candidates = %d, err=%v", len(candidates), err)
	}
}

func TestRevokedMeasureDoesNotReturnCandidate(t *testing.T) {
	t.Parallel()
	f := setup(t)
	measureID := ids.New[ids.MeasureID](uuid.NewV7)
	f.register(t, measureID, idfixture.Account(355), nil, nil, 13)
	if err := f.database.InTx(t.Context(), func(ctx context.Context) error {
		_, err := f.module.RevokeMeasure(ctx, measureID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	candidates, err := f.module.Candidates(t.Context(), f.now, idfixture.Account(355), contentkind.Product)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 0 {
		t.Fatalf("revoked measure returned %d candidates", len(candidates))
	}
}

func TestCandidatesFilterByApplicableContentKind(t *testing.T) {
	t.Parallel()
	f := setup(t)
	measureID := ids.New[ids.MeasureID](uuid.NewV7)
	f.registerWith(t, measureID, measureID, nil, contentkind.Product, idfixture.Account(501), nil, nil, 31)

	products, err := f.module.Candidates(t.Context(), f.now, idfixture.Account(501), contentkind.Product)
	if err != nil {
		t.Fatal(err)
	}
	posts, err := f.module.Candidates(t.Context(), f.now, idfixture.Account(501), contentkind.Post)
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
	measureID := ids.New[ids.MeasureID](uuid.NewV7)
	entryID := f.registerWith(t, measureID, measureID, []contentkind.Kind{contentkind.Post}, contentkind.Product, idfixture.Account(505), nil, nil, 34)

	var applicableKinds []string
	if err := f.database.Conn(t.Context()).QueryRow(t.Context(), `SELECT applicable_kinds FROM contentmatch.bank_entries WHERE id = $1`, entryID).Scan(&applicableKinds); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(applicableKinds, []string{"POST", "PRODUCT"}) {
		t.Fatalf("stored applicable kinds = %v, want entry kind unioned with category kinds", applicableKinds)
	}
	candidates, err := f.module.Candidates(t.Context(), f.now, idfixture.Account(505), contentkind.Product)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 1 || candidates[0].ID != entryID {
		t.Fatalf("PRODUCT entry must remain a candidate for PRODUCT: %+v", candidates)
	}
	posts, err := f.module.Candidates(t.Context(), f.now, idfixture.Account(505), contentkind.Post)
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
	rootMeasureID := ids.New[ids.MeasureID](uuid.NewV7)
	derivedMeasureID := ids.New[ids.MeasureID](uuid.NewV7)
	f.registerWith(t, derivedMeasureID, rootMeasureID, []contentkind.Kind{contentkind.Product}, contentkind.Product, idfixture.Account(502), nil, nil, 32)

	candidates, err := f.module.Candidates(t.Context(), f.now, idfixture.Account(502), contentkind.Product)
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
	rootMeasureID := ids.New[ids.MeasureID](uuid.NewV7)
	entryMeasureID := ids.New[ids.MeasureID](uuid.NewV7)
	entryID := f.registerWith(t, entryMeasureID, rootMeasureID, []contentkind.Kind{contentkind.Post}, contentkind.Product, idfixture.Account(503), nil, nil, 33)
	candidates, err := f.module.Candidates(t.Context(), f.now, idfixture.Account(503), contentkind.Post)
	if err != nil || len(candidates) != 1 || candidates[0].ID != entryID {
		t.Fatalf("entry candidate = %+v, err=%v", candidates, err)
	}
	input := contentmatch.MatchEventInput{
		ContentKind: contentkind.Post, ContentID: uuid.NewV7(), Identity: "identity", OwnerAccountID: idfixture.Account(504),
		Entry: candidates[0], PDQDistance: 16, TitleJaccard: 0.75, CreatedAt: f.now, ContentAssetID: ids.New[ids.AssetID](uuid.NewV7),
	}
	var event contentmatch.MatchEvent
	if err := f.database.InTx(t.Context(), func(ctx context.Context) error {
		var err error
		event, err = f.module.RecordMatchEvent(ctx, input)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.database.InTx(t.Context(), func(ctx context.Context) error {
		_, err := f.module.RevokeMeasure(ctx, entryMeasureID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	stored, err := f.module.MatchEventsByEntryMeasure(t.Context(), entryMeasureID)
	if err != nil {
		t.Fatal(err)
	}
	if len(stored) != 1 || stored[0].ID != event.ID || stored[0].BankEntryID != entryID || stored[0].RootMeasureID != rootMeasureID || stored[0].EntryMeasureID != entryMeasureID {
		t.Fatalf("event snapshot after entry deletion = %+v", stored)
	}
	byID, err := f.module.MatchEventByID(t.Context(), event.ID)
	byID.CreatedAt = byID.CreatedAt.UTC()
	event.CreatedAt = event.CreatedAt.UTC()
	if err != nil || byID != event {
		t.Fatalf("MatchEventByID = %+v, err=%v; want %+v", byID, err, event)
	}
	if _, err := f.module.MatchEventByID(t.Context(), ids.New[ids.MatchEventID](uuid.NewV7)); !errors.Is(err, contentmatch.ErrMatchEventNotFound) {
		t.Fatalf("missing MatchEventByID error = %v, want ErrMatchEventNotFound", err)
	}
}

func TestReleaseExcludesOnlyThatContentIdentityAndTheSamplesPresentAtRelease(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := t.Context()
	released, other := ids.New[ids.MeasureID](uuid.NewV7), ids.New[ids.MeasureID](uuid.NewV7)
	f.register(t, released, idfixture.Account(701), nil, nil, 51)
	contentID := uuid.NewV7()
	var hash pdq.Hash
	for i := range hash {
		hash[i] = 51 + byte(i)
	}
	content := contentmatch.Content{
		Kind: contentkind.Product, ID: contentID, Identity: "before", AccountID: idfixture.Account(701), Title: "商品標題",
		Fingerprints: []contentmatch.ImageFingerprint{{Hash: hash, Quality: 88}},
	}
	hit, ok, err := f.module.Match(ctx, content, ids.MeasureID{})
	if err != nil || !ok || hit.Candidate.MeasureID != released {
		t.Fatalf("Match before release = %+v, %t, %v", hit, ok, err)
	}
	if err := f.database.InTx(ctx, func(ctx context.Context) error {
		event, err := f.module.RecordMatchEvent(ctx, contentmatch.MatchEventInput{
			ContentKind: contentkind.Product, ContentID: contentID, Identity: content.Identity, OwnerAccountID: idfixture.Account(701),
			Entry: hit.Candidate, PDQDistance: hit.PDQDistance, TitleJaccard: hit.TitleJaccard, CreatedAt: f.now, ContentAssetID: ids.New[ids.AssetID](uuid.NewV7),
		})
		if err != nil {
			return err
		}
		if err := f.module.RecordRelease(ctx, event.ID); err != nil {
			return err
		}
		return f.module.RecordRelease(ctx, event.ID)
	}); err != nil {
		t.Fatal(err)
	}
	if hit, ok, err := f.module.Match(ctx, content, ids.MeasureID{}); err != nil || ok {
		t.Fatalf("Match after release = %+v, %t, %v; want no hit", hit, ok, err)
	}
	changed := content
	changed.Identity = "after"
	if _, ok, err := f.module.Match(ctx, changed, ids.MeasureID{}); err != nil || !ok {
		t.Fatalf("Match of a changed identity = %t, %v; want a hit", ok, err)
	}
	derived := ids.New[ids.MeasureID](uuid.NewV7)
	f.registerWith(t, derived, released, []contentkind.Kind{contentkind.Product}, contentkind.Product, idfixture.Account(701), nil, nil, 51)
	if hit, ok, err := f.module.Match(ctx, content, ids.MeasureID{}); err != nil || !ok || hit.Candidate.MeasureID != derived {
		t.Fatalf("Match with a sample registered after the release = %+v, %t, %v; want the derived sample", hit, ok, err)
	}
	f.register(t, other, idfixture.Account(701), nil, nil, 51)
	if hit, ok, err := f.module.Match(ctx, content, ids.MeasureID{}); err != nil || !ok || hit.Candidate.MeasureID == released {
		t.Fatalf("Match with a second source = %+v, %t, %v; want a sample added after the release", hit, ok, err)
	}
	if hit, ok, err := f.module.Match(ctx, content, released); err != nil || ok {
		t.Fatalf("Match limited to the released source = %+v, %t, %v; want no hit", hit, ok, err)
	}
	releases := func() int {
		var n int
		if err := f.database.Pool().QueryRow(ctx, "SELECT count(*) FROM contentmatch.match_releases").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if _, err := f.module.CleanupExpired(ctx); err != nil {
		t.Fatal(err)
	}
	if n := releases(); n != 1 {
		t.Fatalf("releases while a covered sample remains = %d, want 1", n)
	}
	if err := f.database.InTx(ctx, func(ctx context.Context) error {
		if _, err := f.module.RevokeMeasure(ctx, derived); err != nil {
			return err
		}
		_, err := f.module.RevokeMeasure(ctx, released)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.module.CleanupExpired(ctx); err != nil {
		t.Fatal(err)
	}
	if n := releases(); n != 0 {
		t.Fatalf("releases after its covered samples are gone = %d, want 0", n)
	}
}

func TestReleaseDoesNotCoverASampleThatCommitsAfterIt(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := t.Context()
	var hash pdq.Hash
	for i := range hash {
		hash[i] = 61 + byte(i)
	}
	registration := func(id ids.BankEntryID) contentmatch.Registration {
		return contentmatch.Registration{
			ID: id, MeasureID: ids.New[ids.MeasureID](uuid.NewV7), RootMeasureID: ids.New[ids.MeasureID](uuid.NewV7), ApplicableKinds: []contentkind.Kind{contentkind.Product},
			ContentKind: contentkind.Product, ContentID: uuid.NewV7(), SnapshotID: uuid.NewV7(), AssetID: ids.New[ids.AssetID](uuid.NewV7),
			OwnerAccountID: idfixture.Account(801), Fingerprint: hash, Quality: 88, Title: "商品標題", CreatedAt: f.now,
		}
	}
	early, late := ids.From[ids.BankEntryID](uuid.UUID{15: 1}), ids.From[ids.BankEntryID](uuid.UUID{15: 2})
	inserted, commit, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		done <- f.database.InTx(ctx, func(ctx context.Context) error {
			err := f.module.Register(ctx, registration(early))
			close(inserted)
			<-commit
			return err
		})
	}()
	<-inserted
	content := contentmatch.Content{
		Kind: contentkind.Product, ID: uuid.NewV7(), Identity: "identity", AccountID: idfixture.Account(801), Title: "商品標題",
		Fingerprints: []contentmatch.ImageFingerprint{{AssetID: ids.New[ids.AssetID](uuid.NewV7), Hash: hash, Quality: 88}},
	}
	release := func() error {
		if err := f.database.InTx(ctx, func(ctx context.Context) error { return f.module.Register(ctx, registration(late)) }); err != nil {
			return err
		}
		hit, ok, err := f.module.Match(ctx, content, ids.MeasureID{})
		if err != nil || !ok || hit.Candidate.ID != late {
			return fmt.Errorf("match before release = %+v, %t, %w", hit, ok, err)
		}
		return f.database.InTx(ctx, func(ctx context.Context) error {
			event, err := f.module.RecordMatchEvent(ctx, contentmatch.MatchEventInput{
				ContentKind: content.Kind, ContentID: content.ID, Identity: content.Identity, OwnerAccountID: content.AccountID,
				Entry: hit.Candidate, PDQDistance: hit.PDQDistance, TitleJaccard: hit.TitleJaccard, CreatedAt: f.now, ContentAssetID: ids.New[ids.AssetID](uuid.NewV7),
			})
			if err != nil {
				return err
			}
			return f.module.RecordRelease(ctx, event.ID)
		})
	}
	err := release()
	close(commit)
	if registerErr := <-done; registerErr != nil {
		t.Fatal(registerErr)
	}
	if err != nil {
		t.Fatal(err)
	}
	if hit, ok, err := f.module.Match(ctx, content, ids.MeasureID{}); err != nil || !ok || hit.Candidate.ID != early {
		t.Fatalf("Match after the late commit = %+v, %t, %v; want the sample that committed after the release", hit, ok, err)
	}
}

func TestAligningContentSamplesKeepsTheChosenRowsAndReportsAWiderScope(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := t.Context()
	measureID, contentID, kept, dropped := ids.New[ids.MeasureID](uuid.NewV7), uuid.NewV7(), ids.New[ids.BankEntryID](uuid.NewV7), ids.New[ids.BankEntryID](uuid.NewV7)
	first, second := pdq.Hash{1}, pdq.Hash{2}
	registration := func(id ids.BankEntryID, hash pdq.Hash) contentmatch.Registration {
		return contentmatch.Registration{
			ID: id, MeasureID: measureID, RootMeasureID: measureID, ContentKind: contentkind.Product, ContentID: contentID,
			SnapshotID: uuid.NewV7(), AssetID: ids.New[ids.AssetID](uuid.NewV7), OwnerAccountID: idfixture.Account(901), Fingerprint: hash, Quality: 80, Title: "商品", CreatedAt: f.now,
		}
	}
	align := func(keep []pdq.Hash, kinds []contentkind.Kind) contentmatch.SampleAlignment {
		t.Helper()
		var alignment contentmatch.SampleAlignment
		if err := f.database.InTx(ctx, func(ctx context.Context) (err error) {
			alignment, err = f.module.AlignContentSamples(ctx, measureID, contentkind.Product, contentID, keep, kinds)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return alignment
	}
	exists := func(id ids.BankEntryID) bool {
		t.Helper()
		found, err := f.module.SampleActive(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	if err := f.database.InTx(ctx, func(ctx context.Context) error {
		if err := f.module.Register(ctx, registration(kept, first)); err != nil {
			return err
		}
		return f.module.Register(ctx, registration(dropped, second))
	}); err != nil {
		t.Fatal(err)
	}
	if got := align([]pdq.Hash{first}, []contentkind.Kind{contentkind.Product}); got.Widened || len(got.Retained) != 1 || got.Retained[0] != first {
		t.Fatalf("alignment = %+v", got)
	}
	if !exists(kept) || exists(dropped) {
		t.Fatalf("kept = %t, dropped = %t; want the chosen row under its own ID only", exists(kept), exists(dropped))
	}
	if got := align([]pdq.Hash{first}, []contentkind.Kind{contentkind.Post}); !got.Widened {
		t.Fatalf("alignment = %+v, want a wider scope", got)
	}
	if got := align(nil, nil); len(got.Retained) != 0 || exists(kept) {
		t.Fatalf("alignment = %+v, want every sample of the content dropped", got)
	}
}

func TestWritesRequireTheCallersTransaction(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := t.Context()
	measureID := ids.New[ids.MeasureID](uuid.NewV7)
	f.register(t, measureID, idfixture.Account(601), nil, nil, 41)
	candidates, err := f.module.Candidates(ctx, f.now, idfixture.Account(601), contentkind.Product)
	if err != nil || len(candidates) != 1 {
		t.Fatalf("candidates = %+v, err=%v", candidates, err)
	}
	hash := pdq.Hash{1}
	writes := map[string]func() error{
		"Register": func() error {
			return f.module.Register(ctx, contentmatch.Registration{
				SnapshotID: uuid.NewV7(),
				AssetID:    ids.New[ids.AssetID](uuid.NewV7),
				ID:         ids.New[ids.BankEntryID](uuid.NewV7), MeasureID: ids.New[ids.MeasureID](uuid.NewV7), RootMeasureID: ids.New[ids.MeasureID](uuid.NewV7), ContentKind: contentkind.Product, ContentID: uuid.NewV7(),
				OwnerAccountID: idfixture.Account(601), Fingerprint: hash, Quality: 88, Title: "商品標題", CreatedAt: f.now,
			})
		},
		"UpdateMeasureEndsAt": func() error {
			_, err := f.module.UpdateMeasureEndsAt(ctx, measureID, 2, nil)
			return err
		},
		"EndMeasure": func() error {
			_, err := f.module.EndMeasure(ctx, measureID, f.now)
			return err
		},
		"RevokeMeasure": func() error {
			_, err := f.module.RevokeMeasure(ctx, measureID)
			return err
		},
		"RecordRelease": func() error {
			return f.module.RecordRelease(ctx, ids.New[ids.MatchEventID](uuid.NewV7))
		},
		"RecordMatchEvent": func() error {
			_, err := f.module.RecordMatchEvent(ctx, contentmatch.MatchEventInput{
				ContentKind: contentkind.Product, ContentID: uuid.NewV7(), Identity: "identity", OwnerAccountID: idfixture.Account(602),
				Entry: candidates[0], PDQDistance: 1, CreatedAt: f.now,
			})
			return err
		},
	}
	for name, write := range writes {
		if err := write(); err == nil || !strings.Contains(err.Error(), "requires the caller's transaction") {
			t.Errorf("%s outside a transaction: err=%v", name, err)
		}
	}
}

func TestAReleaseRecordLeavesOutDisabledSamples(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := t.Context()
	disabled := f.register(t, ids.New[ids.MeasureID](uuid.NewV7), idfixture.Account(101), nil, nil, 1)
	enabled := f.register(t, ids.New[ids.MeasureID](uuid.NewV7), idfixture.Account(101), nil, nil, 2)
	candidates, err := f.module.Candidates(ctx, f.now, idfixture.Account(101), contentkind.Product)
	if err != nil || len(candidates) != 2 {
		t.Fatalf("candidates = %+v, err = %v", candidates, err)
	}
	contentID := uuid.NewV7()
	if err := f.database.InTx(ctx, func(ctx context.Context) error {
		if _, err := f.module.DisableSamples(ctx, []ids.BankEntryID{disabled}, ids.New[ids.MatchCorrectionID](uuid.NewV7)); err != nil {
			return err
		}
		i := slices.IndexFunc(candidates, func(c contentmatch.Candidate) bool { return c.ID == enabled })
		event, err := f.module.RecordMatchEvent(ctx, contentmatch.MatchEventInput{
			ContentKind: contentkind.Product, ContentID: contentID, Identity: "identity", OwnerAccountID: idfixture.Account(101),
			Entry: candidates[i], PDQDistance: 1, CreatedAt: f.now, ContentAssetID: ids.New[ids.AssetID](uuid.NewV7),
		})
		if err != nil {
			return err
		}
		return f.module.RecordRelease(ctx, event.ID)
	}); err != nil {
		t.Fatal(err)
	}
	var released []ids.BankEntryID
	rows, err := f.database.Conn(ctx).Query(ctx, "SELECT unnest(sample_ids) FROM contentmatch.match_releases WHERE content_id = $1", contentID)
	if err != nil {
		t.Fatal(err)
	}
	released, err = pgx.CollectRows(rows, pgx.RowTo[ids.BankEntryID])
	if err != nil || !slices.Equal(released, []ids.BankEntryID{enabled}) {
		t.Fatalf("released = %v, err = %v; want only the enabled sample", released, err)
	}
}

func TestViolatingImagesRegisterOnlyTheChosenDetectableOnesAndKeepExistingSamples(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := t.Context()
	chosen, skipped, blurry := ids.New[ids.AssetID](uuid.NewV7), ids.New[ids.AssetID](uuid.NewV7), ids.New[ids.AssetID](uuid.NewV7)
	root := ids.New[ids.MeasureID](uuid.NewV7)
	in := contentmatch.ViolatingImages{
		SampleRegistration: contentaction.SampleRegistration{
			MeasureID: ids.New[ids.MeasureID](uuid.NewV7), DerivedFromMeasureID: &root, StoreID: idfixture.Store(1), AccountID: idfixture.Account(911), PrimaryCategory: policy.IPInfringement, OccurredAt: f.now,
			Content: contentkind.ContentRef{Kind: contentkind.Product, ID: uuid.NewV7()},
			Choice:  &contentaction.ImageChoice{AssetIDs: []ids.AssetID{chosen, blurry}},
		},
		Title: "商品", SnapshotID: uuid.NewV7(),
		Images: []contentmatch.ViolatingImage{
			{AssetID: chosen, Fingerprint: pdq.Hash{1}, Quality: 80, Detectable: true},
			{AssetID: skipped, Fingerprint: pdq.Hash{2}, Quality: 80, Detectable: true},
			{AssetID: blurry},
		},
	}
	register := func() (registered int, err error) {
		err = f.database.InTx(ctx, func(ctx context.Context) (err error) {
			registered, err = f.module.RegisterViolating(ctx, in)
			return err
		})
		return registered, err
	}
	if n, err := register(); err != nil || n != 1 {
		t.Fatalf("registered = %d, err = %v; want only the chosen detectable image", n, err)
	}
	in.Choice = &contentaction.ImageChoice{AssetIDs: []ids.AssetID{skipped}}
	if n, err := register(); err != nil || n != 1 {
		t.Fatalf("registered = %d, err = %v", n, err)
	}
	if n := f.count(t, "SELECT count(*) FROM contentmatch.bank_entries"); n != 2 {
		t.Fatalf("samples = %d; a registration that is not a reconfirmation must not touch existing samples", n)
	}
	in.Choice = &contentaction.ImageChoice{AssetIDs: []ids.AssetID{chosen, blurry}}
	in.Reconfirmed = true
	if n, err := register(); err != nil || n != 0 {
		t.Fatalf("registered = %d, err = %v; want the kept sample left alone", n, err)
	}
	var assets []ids.AssetID
	rows, err := f.database.Conn(ctx).Query(ctx, "SELECT asset_id FROM contentmatch.bank_entries")
	if err != nil {
		t.Fatal(err)
	}
	if assets, err = pgx.CollectRows(rows, pgx.RowTo[ids.AssetID]); err != nil || !slices.Equal(assets, []ids.AssetID{chosen}) {
		t.Fatalf("assets = %v, err = %v", assets, err)
	}
	if n := f.count(t, "SELECT count(*) FROM contentmatch.bank_entries WHERE root_measure_id = $1", root); n != 1 {
		t.Fatalf("samples of the root measure = %d, want 1", n)
	}
	in.Choice = &contentaction.ImageChoice{AssetIDs: []ids.AssetID{ids.New[ids.AssetID](uuid.NewV7)}}
	if _, err := register(); !errors.Is(err, contentaction.ErrImageNotInContent) {
		t.Fatalf("an image of other content: %v", err)
	}
}

func (f *fixture) count(t *testing.T, query string, args ...any) (n int) {
	t.Helper()
	if err := f.database.Conn(t.Context()).QueryRow(t.Context(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
