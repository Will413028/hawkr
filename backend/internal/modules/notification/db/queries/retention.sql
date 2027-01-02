-- name: LockExpiredDeliveries :many
SELECT id, account_id, store_id, created_at FROM notification.deliveries
WHERE created_at < sqlc.arg(cutoff)
  AND (created_at, id) > (sqlc.arg(after_at)::timestamptz, sqlc.arg(after_id)::uuid)
ORDER BY created_at, id
LIMIT sqlc.arg(max_rows)
FOR UPDATE SKIP LOCKED;

-- name: DeleteDeliveriesByID :execrows
DELETE FROM notification.deliveries WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: LockExpiredIntents :many
SELECT i.id, i.kept_account_id, i.kept_store_id, i.created_at
FROM notification.intents i
WHERE i.created_at < sqlc.arg(cutoff)
  AND NOT EXISTS (SELECT 1 FROM notification.deliveries d WHERE d.intent_id = i.id)
  AND (i.created_at, i.id) > (sqlc.arg(after_at)::timestamptz, sqlc.arg(after_id)::uuid)
ORDER BY i.created_at, i.id
LIMIT sqlc.arg(max_rows)
FOR UPDATE OF i SKIP LOCKED;

-- name: IntentInboxRecipients :many
SELECT l.intent_id, x.account_id, x.store_id
FROM notification.inbox_item_intents l
JOIN notification.inbox_items x ON x.id = l.inbox_item_id
WHERE l.intent_id = ANY(sqlc.arg(intent_ids)::uuid[]);

-- name: DeleteIntentsByID :execrows
DELETE FROM notification.intents WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: LockExpiredInboxItems :many
SELECT id, account_id, store_id, updated_at FROM notification.inbox_items
WHERE updated_at < sqlc.arg(cutoff)
  AND (updated_at, id) > (sqlc.arg(after_at)::timestamptz, sqlc.arg(after_id)::uuid)
ORDER BY updated_at, id
LIMIT sqlc.arg(max_rows)
FOR UPDATE SKIP LOCKED;

-- name: DeleteInboxItemsByID :execrows
DELETE FROM notification.inbox_items WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: ScrubIntentParams :exec
UPDATE notification.intents
SET params = '{}'::jsonb
WHERE id = sqlc.arg(id) AND params <> '{}'::jsonb;

-- name: KeepIntentForRecipient :exec
UPDATE notification.intents
SET kept_account_id = sqlc.arg(account_id), kept_store_id = sqlc.narg(store_id)
WHERE id = sqlc.arg(id);

-- name: LockRecipientIntents :many
SELECT s.id, ARRAY(
    SELECT x.account_id
    FROM notification.inbox_item_intents l
    JOIN notification.inbox_items x ON x.id = l.inbox_item_id
    WHERE l.intent_id = s.id
    UNION
    SELECT d.account_id
    FROM notification.deliveries d
    WHERE d.intent_id = s.id
    UNION
    SELECT s.kept_account_id WHERE s.kept_account_id IS NOT NULL
)::uuid[] AS account_ids, ARRAY(
    SELECT x.store_id
    FROM notification.inbox_item_intents l
    JOIN notification.inbox_items x ON x.id = l.inbox_item_id
    WHERE l.intent_id = s.id AND x.store_id IS NOT NULL
    UNION
    SELECT d.store_id
    FROM notification.deliveries d
    WHERE d.intent_id = s.id AND d.store_id IS NOT NULL
    UNION
    SELECT s.kept_store_id WHERE s.kept_store_id IS NOT NULL
)::uuid[] AS store_ids
FROM notification.intents s
WHERE s.id > sqlc.arg(after_id)::uuid
  AND s.params <> '{}'::jsonb
  AND NOT EXISTS (SELECT 1 FROM notification.announcements an WHERE an.id = s.id)
  AND s.id IN (
    SELECT l.intent_id
    FROM notification.inbox_item_intents l
    JOIN notification.inbox_items x ON x.id = l.inbox_item_id
    WHERE x.account_id = sqlc.arg(account_id)
      AND (sqlc.narg(audience)::text IS NULL OR x.audience = sqlc.narg(audience)::text)
      AND (sqlc.narg(store_id)::uuid IS NULL OR x.store_id = sqlc.narg(store_id)::uuid)
    UNION
    SELECT d.intent_id
    FROM notification.deliveries d
    WHERE d.account_id = sqlc.arg(account_id)
      AND (sqlc.narg(audience)::text IS NULL OR d.audience = sqlc.narg(audience)::text)
      AND (sqlc.narg(store_id)::uuid IS NULL OR d.store_id = sqlc.narg(store_id)::uuid)
    UNION
    SELECT k.id
    FROM notification.intents k
    WHERE k.kept_account_id = sqlc.arg(account_id)
      AND (sqlc.narg(audience)::text IS NULL OR (k.kept_store_id IS NOT NULL) = (sqlc.narg(audience)::text = 'STORE'))
      AND (sqlc.narg(store_id)::uuid IS NULL OR k.kept_store_id = sqlc.narg(store_id)::uuid)
  )
ORDER BY s.id
LIMIT sqlc.arg(max_rows)
FOR UPDATE OF s;

-- name: ScrubIntentsParams :exec
UPDATE notification.intents SET params = '{}'::jsonb WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: LockRecipientDeliveryText :many
SELECT d.id, d.store_id
FROM notification.deliveries d
WHERE d.id > sqlc.arg(after_id)::uuid
  AND d.account_id = sqlc.arg(account_id)
  AND (sqlc.narg(audience)::text IS NULL OR d.audience = sqlc.narg(audience)::text)
  AND (sqlc.narg(store_id)::uuid IS NULL OR d.store_id = sqlc.narg(store_id)::uuid)
  AND (d.locale IS NOT NULL OR d.sent_title IS NOT NULL OR d.sent_body IS NOT NULL)
ORDER BY d.id
LIMIT sqlc.arg(max_rows)
FOR UPDATE;

-- name: ScrubDeliveriesText :exec
UPDATE notification.deliveries SET locale = NULL, sent_title = NULL, sent_body = NULL WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: LockRecipientInboxItems :many
SELECT x.id, x.store_id, EXISTS (
    SELECT 1
    FROM notification.inbox_item_intents l
    JOIN notification.intents i ON i.id = l.intent_id
    WHERE l.inbox_item_id = x.id AND i.params <> '{}'::jsonb
      AND NOT EXISTS (SELECT 1 FROM notification.announcements an WHERE an.id = i.id)
) AS keeps_link
FROM notification.inbox_items x
WHERE x.id > sqlc.arg(after_id)::uuid
  AND x.account_id = sqlc.arg(account_id)
  AND (sqlc.narg(audience)::text IS NULL OR x.audience = sqlc.narg(audience)::text)
  AND (sqlc.narg(store_id)::uuid IS NULL OR x.store_id = sqlc.narg(store_id)::uuid)
ORDER BY x.id
LIMIT sqlc.arg(max_rows)
FOR UPDATE;

-- name: BlankInboxItemsByID :exec
UPDATE notification.inbox_items SET params = '{}'::jsonb, actor_account_ids = '{}', aggregation_key = NULL
WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: LockAccountPreferenceOverrides :many
SELECT category FROM notification.preference_overrides
WHERE account_id = sqlc.arg(account_id)
  AND (sqlc.narg(audience)::text IS NULL OR audience = sqlc.narg(audience)::text)
ORDER BY audience, category, channel
FOR UPDATE;

-- name: DeleteAccountPreferenceOverrides :exec
DELETE FROM notification.preference_overrides
WHERE account_id = sqlc.arg(account_id)
  AND (sqlc.narg(audience)::text IS NULL OR audience = sqlc.narg(audience)::text);

-- name: ListAccountsHoldingData :many
SELECT h.account_id
FROM (
    (SELECT account_id
    FROM notification.inbox_items
    WHERE account_id > sqlc.arg(after_account_id)::uuid
    GROUP BY account_id
    ORDER BY account_id
    LIMIT sqlc.arg(max_rows))
    UNION ALL
    (SELECT d.account_id
    FROM notification.deliveries d
    JOIN notification.intents i ON i.id = d.intent_id
    WHERE d.account_id > sqlc.arg(after_account_id)::uuid
      AND (d.locale IS NOT NULL OR d.sent_title IS NOT NULL OR d.sent_body IS NOT NULL
        OR (i.type <> 'announcement' AND i.params <> '{}'::jsonb))
    GROUP BY d.account_id
    ORDER BY d.account_id
    LIMIT sqlc.arg(max_rows))
    UNION ALL
    (SELECT kept_account_id AS account_id
    FROM notification.intents
    WHERE kept_account_id > sqlc.arg(after_account_id)::uuid AND params <> '{}'::jsonb
    GROUP BY kept_account_id
    ORDER BY kept_account_id
    LIMIT sqlc.arg(max_rows))
    UNION ALL
    (SELECT account_id
    FROM notification.preference_overrides
    WHERE account_id > sqlc.arg(after_account_id)::uuid
    GROUP BY account_id
    ORDER BY account_id
    LIMIT sqlc.arg(max_rows))
) h
GROUP BY h.account_id
ORDER BY h.account_id
LIMIT sqlc.arg(max_rows);

-- name: ListRetiredStoresAfter :many
SELECT r.store_id
FROM seller.pub_retired_stores() r
WHERE r.store_id > sqlc.arg(after_store_id)::uuid
ORDER BY r.store_id
LIMIT sqlc.arg(max_rows);

-- name: ListStoreRecipientsHoldingData :many
SELECT inbox_items.account_id, inbox_items.store_id::uuid AS store_id
FROM notification.inbox_items
WHERE inbox_items.audience = 'STORE' AND inbox_items.store_id = ANY(sqlc.arg(store_ids)::uuid[])
UNION
SELECT d.account_id, d.store_id::uuid AS store_id
FROM notification.deliveries d
JOIN notification.intents i ON i.id = d.intent_id
WHERE d.audience = 'STORE' AND d.store_id = ANY(sqlc.arg(store_ids)::uuid[])
  AND (d.locale IS NOT NULL OR d.sent_title IS NOT NULL OR d.sent_body IS NOT NULL
    OR (i.type <> 'announcement' AND i.params <> '{}'::jsonb))
UNION
SELECT k.kept_account_id::uuid AS account_id, k.kept_store_id::uuid AS store_id
FROM notification.intents k
WHERE k.kept_store_id = ANY(sqlc.arg(store_ids)::uuid[]) AND k.params <> '{}'::jsonb
ORDER BY store_id, account_id;
