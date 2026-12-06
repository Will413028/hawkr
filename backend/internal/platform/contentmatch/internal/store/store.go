package store

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type RegisterBankEntryParams struct {
	ID               uuid.UUID
	MeasureID        uuid.UUID
	RootMeasureID    uuid.UUID
	ApplicableKinds  []string
	ContentKind      string
	ContentID        uuid.UUID
	OwnerAccountID   int64
	LinkedAccountIDs []int64
	PDQHash          []byte
	PDQQuality       int16
	Title            string
	EndsAt           *time.Time
	CreatedAt        time.Time
}

func RegisterBankEntry(ctx context.Context, q db.DBTX, arg RegisterBankEntryParams) error {
	_, err := q.Exec(ctx, `INSERT INTO contentmatch.bank_entries (
    id, measure_id, root_measure_id, applicable_kinds, content_kind, content_id, owner_account_id, linked_account_ids,
    pdq_hash, pdq_quality, title, ends_at, created_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
ON CONFLICT (measure_id, content_kind, content_id, pdq_hash) DO NOTHING`,
		arg.ID, arg.MeasureID, arg.RootMeasureID, arg.ApplicableKinds, arg.ContentKind, arg.ContentID, arg.OwnerAccountID, arg.LinkedAccountIDs,
		arg.PDQHash, arg.PDQQuality, arg.Title, arg.EndsAt, arg.CreatedAt,
	)
	return err
}

func UpdateMeasureEndsAt(ctx context.Context, q db.DBTX, measureID uuid.UUID, revision int32, endsAt *time.Time) (int64, error) {
	tag, err := q.Exec(ctx, `UPDATE contentmatch.bank_entries
SET ends_at = $1, measure_revision = $2
WHERE measure_id = $3 AND measure_revision < $2`, endsAt, revision, measureID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func EndMeasureEntries(ctx context.Context, q db.DBTX, measureID uuid.UUID, occurredAt time.Time) (int64, error) {
	tag, err := q.Exec(ctx, `UPDATE contentmatch.bank_entries
SET ends_at = $1
WHERE measure_id = $2 AND ends_at IS DISTINCT FROM $1`, occurredAt, measureID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func RevokeMeasureEntries(ctx context.Context, q db.DBTX, measureID uuid.UUID, occurredAt time.Time) (int64, error) {
	_, err := q.Exec(ctx, `UPDATE contentmatch.match_reviews r
SET status = 'RELEASED', closed_at = $1, resolution_cause = 'BANK_ENTRY_REVOKED', closed_by_admin_id = NULL
FROM contentmatch.bank_entries b
WHERE r.bank_entry_id = b.id AND b.measure_id = $2 AND r.status = 'OPEN'`, occurredAt, measureID)
	if err != nil {
		return 0, err
	}
	tag, err := q.Exec(ctx, `DELETE FROM contentmatch.bank_entries WHERE measure_id = $1`, measureID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

type Candidate struct {
	ID             uuid.UUID
	MeasureID      uuid.UUID
	RootMeasureID  uuid.UUID
	ContentKind    string
	ContentID      uuid.UUID
	OwnerAccountID int64
	PDQHash        []byte
	PDQQuality     int16
	Title          string
	EndsAt         *time.Time
}

func CandidateBankEntries(ctx context.Context, q db.DBTX, at time.Time, accountID int64, kind string) ([]Candidate, error) {
	rows, err := q.Query(ctx, `SELECT id, measure_id, root_measure_id, content_kind, content_id, owner_account_id, pdq_hash, pdq_quality, title, ends_at
FROM (
    SELECT id, measure_id, root_measure_id, content_kind, content_id, owner_account_id, pdq_hash, pdq_quality, title, ends_at
    FROM contentmatch.bank_entries
    WHERE owner_account_id = $2
      AND $3 = ANY(applicable_kinds)
      AND (ends_at IS NULL OR ends_at > $1::timestamptz - INTERVAL '180 days')
    UNION ALL
    SELECT id, measure_id, root_measure_id, content_kind, content_id, owner_account_id, pdq_hash, pdq_quality, title, ends_at
    FROM contentmatch.bank_entries
    WHERE linked_account_ids @> ARRAY[$2::bigint]
      AND $3 = ANY(applicable_kinds)
      AND (ends_at IS NULL OR ends_at > $1)
) candidates
ORDER BY id`, at, accountID, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]Candidate, 0)
	for rows.Next() {
		var candidate Candidate
		if err := rows.Scan(&candidate.ID, &candidate.MeasureID, &candidate.RootMeasureID, &candidate.ContentKind, &candidate.ContentID, &candidate.OwnerAccountID, &candidate.PDQHash, &candidate.PDQQuality, &candidate.Title, &candidate.EndsAt); err != nil {
			return nil, err
		}
		result = append(result, candidate)
	}
	return result, rows.Err()
}

type InsertMatchEventParams struct {
	ID               uuid.UUID
	CreatedAt        time.Time
	ContentKind      string
	ContentID        uuid.UUID
	OwnerAccountID   int64
	BankEntryID      uuid.UUID
	EntryMeasureID   uuid.UUID
	RootMeasureID    uuid.UUID
	EntryContentKind string
	EntryContentID   uuid.UUID
	PDQDistance      int16
	TitleJaccard     float64
}

func InsertMatchEvent(ctx context.Context, q db.DBTX, arg InsertMatchEventParams) error {
	_, err := q.Exec(ctx, `INSERT INTO contentmatch.match_events (
	 id, created_at, content_kind, content_id, owner_account_id, bank_entry_id,
	 entry_measure_id, root_measure_id, entry_content_kind, entry_content_id, pdq_distance, title_jaccard
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		arg.ID, arg.CreatedAt, arg.ContentKind, arg.ContentID, arg.OwnerAccountID, arg.BankEntryID,
		arg.EntryMeasureID, arg.RootMeasureID, arg.EntryContentKind, arg.EntryContentID, arg.PDQDistance, arg.TitleJaccard,
	)
	return err
}

type MatchEvent struct {
	ID               uuid.UUID
	CreatedAt        time.Time
	ContentKind      string
	ContentID        uuid.UUID
	OwnerAccountID   int64
	BankEntryID      uuid.UUID
	EntryMeasureID   uuid.UUID
	RootMeasureID    uuid.UUID
	EntryContentKind string
	EntryContentID   uuid.UUID
	PDQDistance      int16
	TitleJaccard     float64
}

func MatchEventsByEntryMeasure(ctx context.Context, q db.DBTX, measureID uuid.UUID) ([]MatchEvent, error) {
	rows, err := q.Query(ctx, `SELECT id, created_at, content_kind, content_id, owner_account_id, bank_entry_id,
       entry_measure_id, root_measure_id, entry_content_kind, entry_content_id, pdq_distance, title_jaccard
FROM contentmatch.match_events
WHERE entry_measure_id = $1
ORDER BY created_at, id`, measureID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]MatchEvent, 0)
	for rows.Next() {
		var event MatchEvent
		if err := rows.Scan(&event.ID, &event.CreatedAt, &event.ContentKind, &event.ContentID, &event.OwnerAccountID, &event.BankEntryID,
			&event.EntryMeasureID, &event.RootMeasureID, &event.EntryContentKind, &event.EntryContentID, &event.PDQDistance, &event.TitleJaccard); err != nil {
			return nil, err
		}
		result = append(result, event)
	}
	return result, rows.Err()
}

type InsertMatchReviewParams struct {
	ID             uuid.UUID
	BankEntryID    uuid.UUID
	ContentKind    string
	ContentID      uuid.UUID
	OwnerAccountID int64
	PDQDistance    int16
	TitleJaccard   float64
	DueAt          time.Time
	CreatedAt      time.Time
}

func InsertMatchReview(ctx context.Context, q db.DBTX, arg InsertMatchReviewParams) error {
	_, err := q.Exec(ctx, `INSERT INTO contentmatch.match_reviews (
    match_review_id, bank_entry_id, content_kind, content_id, owner_account_id,
    pdq_distance, title_jaccard, due_at, status, created_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'OPEN', $9)`,
		arg.ID, arg.BankEntryID, arg.ContentKind, arg.ContentID, arg.OwnerAccountID,
		arg.PDQDistance, arg.TitleJaccard, arg.DueAt, arg.CreatedAt,
	)
	return err
}

func ClearEndedLinkedAccounts(ctx context.Context, q db.DBTX, at time.Time, batchSize int32) (int64, error) {
	tag, err := q.Exec(ctx, `WITH picked AS (
    SELECT id
    FROM contentmatch.bank_entries
    WHERE ends_at <= $1 AND ends_at > $1::timestamptz - INTERVAL '180 days' AND cardinality(linked_account_ids) > 0
    ORDER BY ends_at, id
    LIMIT $2
    FOR UPDATE SKIP LOCKED
)
UPDATE contentmatch.bank_entries b
SET linked_account_ids = '{}'::bigint[]
FROM picked
WHERE b.id = picked.id`, at, batchSize)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func DeleteExpiredBankEntries(ctx context.Context, q db.DBTX, at time.Time, batchSize int32) (int64, error) {
	tag, err := q.Exec(ctx, `WITH picked AS (
    SELECT id
    FROM contentmatch.bank_entries
    WHERE ends_at <= $1::timestamptz - INTERVAL '180 days'
    ORDER BY ends_at, id
    LIMIT $2
    FOR UPDATE SKIP LOCKED
)
DELETE FROM contentmatch.bank_entries b
USING picked
WHERE b.id = picked.id`, at, batchSize)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
