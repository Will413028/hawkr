-- name: RegisterBankEntry :exec
INSERT INTO contentmatch.bank_entries (
    id, measure_id, root_measure_id, applicable_kinds, content_kind, content_id, owner_account_id, linked_account_ids,
    pdq_hash, pdq_quality, title, ends_at, created_at, snapshot_id, asset_id
)
VALUES (
    sqlc.arg(id), sqlc.arg(measure_id), sqlc.arg(root_measure_id), sqlc.arg(applicable_kinds), sqlc.arg(content_kind), sqlc.arg(content_id), sqlc.arg(owner_account_id), sqlc.arg(linked_account_ids),
    sqlc.arg(pdq_hash), sqlc.arg(pdq_quality), sqlc.arg(title), sqlc.narg(ends_at), sqlc.arg(created_at), sqlc.arg(snapshot_id), sqlc.arg(asset_id)
)
ON CONFLICT (measure_id, content_kind, content_id, pdq_hash) DO NOTHING;

-- name: DropContentEntries :exec
DELETE FROM contentmatch.bank_entries
WHERE measure_id = sqlc.arg(measure_id) AND content_kind = sqlc.arg(content_kind) AND content_id = sqlc.arg(content_id)
  AND NOT (pdq_hash = ANY(sqlc.arg(kept_hashes)::bytea[]));

-- name: ContentEntries :many
SELECT pdq_hash, applicable_kinds, disabled_at
FROM contentmatch.bank_entries
WHERE measure_id = sqlc.arg(measure_id) AND content_kind = sqlc.arg(content_kind) AND content_id = sqlc.arg(content_id);

-- name: SetContentEntryKinds :exec
UPDATE contentmatch.bank_entries
SET applicable_kinds = sqlc.arg(applicable_kinds)::text[], disabled_at = NULL, disabled_by_correction_id = NULL
WHERE measure_id = sqlc.arg(measure_id) AND content_kind = sqlc.arg(content_kind) AND content_id = sqlc.arg(content_id);

-- name: BankEntryActive :one
SELECT EXISTS (SELECT 1 FROM contentmatch.bank_entries WHERE id = sqlc.arg(id) AND disabled_at IS NULL);

-- name: UpdateMeasureEndsAt :execrows
UPDATE contentmatch.bank_entries
SET ends_at = sqlc.narg(ends_at), measure_revision = sqlc.arg(revision)::int
WHERE measure_id = sqlc.arg(measure_id) AND measure_revision < sqlc.arg(revision)::int;

-- name: EndMeasureEntries :execrows
UPDATE contentmatch.bank_entries
SET ends_at = sqlc.arg(occurred_at)::timestamptz
WHERE measure_id = sqlc.arg(measure_id) AND ends_at IS DISTINCT FROM sqlc.arg(occurred_at)::timestamptz;

-- name: RevokeMeasureEntries :execrows
DELETE FROM contentmatch.bank_entries WHERE measure_id = sqlc.arg(measure_id);

-- name: CandidateBankEntries :many
SELECT id, measure_id, root_measure_id, content_kind, content_id, owner_account_id, pdq_hash, pdq_quality, ends_at
FROM (
    SELECT id, measure_id, root_measure_id, content_kind, content_id, owner_account_id, pdq_hash, pdq_quality, ends_at
    FROM contentmatch.bank_entries
    WHERE owner_account_id = sqlc.arg(account_id)::bigint
      AND sqlc.arg(kind)::text = ANY(applicable_kinds)
      AND (sqlc.narg(only_measure_id)::uuid IS NULL OR measure_id = sqlc.narg(only_measure_id)::uuid)
      AND (ends_at IS NULL OR ends_at > sqlc.arg(at)::timestamptz - INTERVAL '180 days')
      AND disabled_at IS NULL
    UNION ALL
    SELECT id, measure_id, root_measure_id, content_kind, content_id, owner_account_id, pdq_hash, pdq_quality, ends_at
    FROM contentmatch.bank_entries
    WHERE linked_account_ids @> ARRAY[sqlc.arg(account_id)::bigint]
      AND sqlc.arg(kind)::text = ANY(applicable_kinds)
      AND (sqlc.narg(only_measure_id)::uuid IS NULL OR measure_id = sqlc.narg(only_measure_id)::uuid)
      AND (ends_at IS NULL OR ends_at > sqlc.arg(at)::timestamptz)
      AND disabled_at IS NULL
) candidates
ORDER BY id;

-- name: BankEntryTitles :many
SELECT id, title
FROM contentmatch.bank_entries
WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: ClearEndedLinkedAccounts :execrows
WITH picked AS (
    SELECT id
    FROM contentmatch.bank_entries
    WHERE ends_at <= sqlc.arg(at)::timestamptz AND ends_at > sqlc.arg(at)::timestamptz - INTERVAL '180 days' AND cardinality(linked_account_ids) > 0
    ORDER BY ends_at, id
    LIMIT sqlc.arg(batch_size)::int
    FOR UPDATE SKIP LOCKED
)
UPDATE contentmatch.bank_entries b
SET linked_account_ids = '{}'::bigint[]
FROM picked
WHERE b.id = picked.id;

-- name: DeleteExpiredBankEntries :execrows
WITH picked AS (
    SELECT id
    FROM contentmatch.bank_entries
    WHERE ends_at <= sqlc.arg(at)::timestamptz - INTERVAL '180 days'
    ORDER BY ends_at, id
    LIMIT sqlc.arg(batch_size)::int
    FOR UPDATE SKIP LOCKED
)
DELETE FROM contentmatch.bank_entries b
USING picked
WHERE b.id = picked.id;

-- name: MeasureSamples :many
SELECT owner_account_id, linked_account_ids, applicable_kinds
FROM contentmatch.bank_entries
WHERE measure_id = sqlc.arg(measure_id);

-- name: BankEntryByID :one
SELECT owner_account_id, linked_account_ids
FROM contentmatch.bank_entries
WHERE id = sqlc.arg(id);

-- name: EnabledEntriesOfAccounts :many
SELECT id, measure_id, content_kind, content_id, owner_account_id, pdq_hash, snapshot_id, asset_id
FROM contentmatch.bank_entries
WHERE owner_account_id = ANY(sqlc.arg(account_ids)::bigint[]) AND disabled_at IS NULL
ORDER BY id;

-- name: DisabledEntriesOfContent :many
SELECT id, measure_id, content_kind, content_id, owner_account_id, pdq_hash, snapshot_id, asset_id
FROM contentmatch.bank_entries
WHERE measure_id = sqlc.arg(measure_id) AND content_kind = sqlc.arg(content_kind) AND content_id = sqlc.arg(content_id) AND disabled_at IS NOT NULL
ORDER BY id;

-- name: EntryIDsOfMeasures :many
SELECT id
FROM contentmatch.bank_entries
WHERE measure_id = ANY(sqlc.arg(measure_ids)::uuid[])
ORDER BY id;

-- name: EntriesDisabledByCorrection :many
SELECT id, measure_id, content_kind, content_id, owner_account_id, pdq_hash, snapshot_id, asset_id
FROM contentmatch.bank_entries
WHERE disabled_by_correction_id = sqlc.arg(correction_id)::uuid
ORDER BY id;

-- name: DisableBankEntries :execrows
UPDATE contentmatch.bank_entries
SET disabled_at = sqlc.arg(at)::timestamptz, disabled_by_correction_id = sqlc.arg(correction_id)::uuid
WHERE id = ANY(sqlc.arg(ids)::uuid[]) AND disabled_at IS NULL;

-- name: EnableBankEntries :many
UPDATE contentmatch.bank_entries
SET disabled_at = NULL, disabled_by_correction_id = NULL
WHERE disabled_by_correction_id = sqlc.arg(correction_id)::uuid
RETURNING measure_id;
