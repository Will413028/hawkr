-- name: CreateProspect :one
INSERT INTO prospect.prospects (
    prospect_id, display_name, vendor_type, outreach_status, tax_id,
    category, region, product_summary, positioning, research_summary, priority_letter, priority_stars,
    created_by_admin_id, updated_by_admin_id, created_at, updated_at
)
VALUES (
    sqlc.arg(prospect_id), sqlc.arg(display_name), sqlc.arg(vendor_type), sqlc.arg(outreach_status), sqlc.narg(tax_id),
    sqlc.narg(category), sqlc.narg(region), sqlc.narg(product_summary), sqlc.narg(positioning), sqlc.narg(research_summary),
    sqlc.narg(priority_letter), sqlc.arg(priority_stars),
    sqlc.arg(admin_id), sqlc.arg(admin_id), sqlc.arg(now), sqlc.arg(now)
)
RETURNING *;

-- name: ProspectByID :one
SELECT * FROM prospect.prospects WHERE prospect_id = $1;

-- name: LockProspects :many
SELECT * FROM prospect.prospects WHERE prospect_id = ANY(sqlc.arg(prospect_ids)::uuid[]) ORDER BY prospect_id FOR NO KEY UPDATE;

-- name: UpdateProspect :one
UPDATE prospect.prospects
SET display_name = sqlc.arg(display_name),
    vendor_type = sqlc.arg(vendor_type),
    outreach_status = sqlc.arg(outreach_status),
    tax_id = sqlc.narg(tax_id),
    category = sqlc.narg(category),
    region = sqlc.narg(region),
    product_summary = sqlc.narg(product_summary),
    positioning = sqlc.narg(positioning),
    research_summary = sqlc.narg(research_summary),
    priority_letter = sqlc.narg(priority_letter),
    priority_stars = sqlc.arg(priority_stars),
    logo_key = CASE WHEN sqlc.arg(set_logo)::boolean THEN sqlc.narg(logo_key)::text ELSE logo_key END,
    logo_asset_id = CASE WHEN sqlc.arg(set_logo)::boolean THEN sqlc.narg(logo_asset_id)::uuid ELSE logo_asset_id END,
    logo_source_url = CASE WHEN sqlc.arg(set_logo)::boolean THEN sqlc.narg(logo_source_url)::text ELSE logo_source_url END,
    cover_key = CASE WHEN sqlc.arg(set_cover)::boolean THEN sqlc.narg(cover_key)::text ELSE cover_key END,
    cover_asset_id = CASE WHEN sqlc.arg(set_cover)::boolean THEN sqlc.narg(cover_asset_id)::uuid ELSE cover_asset_id END,
    cover_source_url = CASE WHEN sqlc.arg(set_cover)::boolean THEN sqlc.narg(cover_source_url)::text ELSE cover_source_url END,
    updated_by_admin_id = sqlc.arg(admin_id),
    updated_at = sqlc.arg(now),
    version = version + 1
WHERE prospect_id = sqlc.arg(prospect_id) AND version = sqlc.arg(expected_version) AND status = 'ACTIVE'
RETURNING *;

-- name: ArchiveProspect :one
UPDATE prospect.prospects
SET status = 'ARCHIVED',
    logo_key = NULL, logo_asset_id = NULL, logo_source_url = NULL,
    cover_key = NULL, cover_asset_id = NULL, cover_source_url = NULL,
    updated_by_admin_id = sqlc.arg(admin_id),
    updated_at = sqlc.arg(now),
    version = version + 1
WHERE prospect_id = sqlc.arg(prospect_id) AND status = 'ACTIVE'
RETURNING *;

-- name: RestoreProspect :one
UPDATE prospect.prospects
SET status = 'ACTIVE',
    updated_by_admin_id = sqlc.arg(admin_id),
    updated_at = sqlc.arg(now),
    version = version + 1
WHERE prospect_id = sqlc.arg(prospect_id) AND status = 'ARCHIVED' AND merged_into IS NULL
RETURNING *;

-- name: ConvertProspect :one
UPDATE prospect.prospects
SET status = 'CONVERTED',
    outreach_status = 'CONVERTED',
    converted_store_id = sqlc.arg(store_id),
    converted_at = sqlc.arg(now),
    updated_by_admin_id = sqlc.arg(admin_id),
    updated_at = sqlc.arg(now),
    version = version + 1
WHERE prospect_id = sqlc.arg(prospect_id) AND status = 'ACTIVE'
RETURNING *;

-- name: ProspectContacts :many
SELECT kind, value, is_primary FROM prospect.prospect_contacts WHERE prospect_id = $1 ORDER BY kind, is_primary DESC, value;

-- name: ClearProspectContacts :exec
DELETE FROM prospect.prospect_contacts WHERE prospect_id = $1;

-- name: AddProspectContacts :exec
INSERT INTO prospect.prospect_contacts (prospect_id, kind, value, match_key, is_primary)
SELECT sqlc.arg(prospect_id)::uuid, (sqlc.arg(kinds)::text[])[i], (sqlc.arg(values)::text[])[i],
       NULLIF((sqlc.arg(match_keys)::text[])[i], ''), (sqlc.arg(primaries)::boolean[])[i]
FROM generate_series(1, cardinality(sqlc.arg(kinds)::text[])) AS i;

-- name: UnionProspectContacts :exec
INSERT INTO prospect.prospect_contacts (prospect_id, kind, value, match_key, is_primary)
SELECT sqlc.arg(winner_id)::uuid, c.kind, c.value, c.match_key,
       c.is_primary AND NOT EXISTS (SELECT 1 FROM prospect.prospect_contacts w WHERE w.prospect_id = sqlc.arg(winner_id)::uuid AND w.kind = c.kind)
FROM prospect.prospect_contacts c
WHERE c.prospect_id = sqlc.arg(loser_id)::uuid
  AND NOT EXISTS (
      SELECT 1 FROM prospect.prospect_contacts w
      WHERE w.prospect_id = sqlc.arg(winner_id)::uuid
        AND ((c.match_key IS NOT NULL AND w.match_key = c.match_key) OR (w.kind = c.kind AND w.value = c.value)));

-- name: EnsureProspectPrimaries :exec
UPDATE prospect.prospect_contacts c
SET is_primary = true
FROM (
    SELECT DISTINCT ON (p.kind) p.kind, p.value
    FROM prospect.prospect_contacts p
    WHERE p.prospect_id = $1
      AND NOT EXISTS (SELECT 1 FROM prospect.prospect_contacts q WHERE q.prospect_id = $1 AND q.kind = p.kind AND q.is_primary)
    ORDER BY p.kind, p.value
) pick
WHERE c.prospect_id = $1 AND c.kind = pick.kind AND c.value = pick.value;

-- name: SharedKeyHolders :many
SELECT DISTINCT c.prospect_id, c.match_key::text AS match_key
FROM prospect.prospect_contacts c
JOIN prospect.prospects p ON p.prospect_id = c.prospect_id AND p.live
WHERE c.prospect_id <> sqlc.arg(self_id)::uuid
  AND c.match_key = ANY(sqlc.arg(keys)::text[])
  AND NOT EXISTS (
      SELECT 1 FROM prospect.prospect_distinct_pairs d
      WHERE d.low_prospect_id = LEAST(c.prospect_id, sqlc.arg(self_id)::uuid) AND d.high_prospect_id = GREATEST(c.prospect_id, sqlc.arg(self_id)::uuid))
ORDER BY c.prospect_id, match_key;

-- name: ConfirmDistinctProspects :exec
INSERT INTO prospect.prospect_distinct_pairs (low_prospect_id, high_prospect_id, confirmed_by_admin_id, confirmed_at)
SELECT LEAST(sqlc.arg(prospect_id)::uuid, o.id), GREATEST(sqlc.arg(prospect_id)::uuid, o.id), sqlc.arg(admin_id), sqlc.arg(now)
FROM unnest(sqlc.arg(others)::uuid[]) AS o (id)
ON CONFLICT DO NOTHING;

-- name: MarkDistinctPair :exec
INSERT INTO prospect.prospect_distinct_pairs (low_prospect_id, high_prospect_id, confirmed_by_admin_id, confirmed_at)
VALUES (LEAST(sqlc.arg(first_id)::uuid, sqlc.arg(second_id)::uuid), GREATEST(sqlc.arg(first_id)::uuid, sqlc.arg(second_id)::uuid), sqlc.arg(admin_id), sqlc.arg(now))
ON CONFLICT DO NOTHING;

-- name: RepointDistinctPairs :exec
INSERT INTO prospect.prospect_distinct_pairs (low_prospect_id, high_prospect_id, confirmed_by_admin_id, confirmed_at)
SELECT LEAST(sqlc.arg(winner_id)::uuid, m.other_id), GREATEST(sqlc.arg(winner_id)::uuid, m.other_id), m.confirmed_by_admin_id, m.confirmed_at
FROM (
    SELECT CASE WHEN low_prospect_id = sqlc.arg(loser_id)::uuid THEN high_prospect_id ELSE low_prospect_id END AS other_id,
           confirmed_by_admin_id, confirmed_at
    FROM prospect.prospect_distinct_pairs
    WHERE low_prospect_id = sqlc.arg(loser_id)::uuid OR high_prospect_id = sqlc.arg(loser_id)::uuid
) m
WHERE m.other_id <> sqlc.arg(winner_id)::uuid
ON CONFLICT DO NOTHING;

-- name: DeleteDistinctPairsOf :exec
DELETE FROM prospect.prospect_distinct_pairs WHERE low_prospect_id = $1 OR high_prospect_id = $1;

-- name: ProspectCategories :many
SELECT category_id FROM prospect.prospect_categories WHERE prospect_id = $1 ORDER BY category_id;

-- name: ClearProspectCategories :exec
DELETE FROM prospect.prospect_categories WHERE prospect_id = $1;

-- name: AddProspectCategories :exec
INSERT INTO prospect.prospect_categories (prospect_id, category_id)
SELECT sqlc.arg(prospect_id), unnest(sqlc.arg(category_ids)::text[])
ON CONFLICT DO NOTHING;

-- name: CopyProspectCategories :exec
INSERT INTO prospect.prospect_categories (prospect_id, category_id)
SELECT sqlc.arg(winner_id), c.category_id FROM prospect.prospect_categories c WHERE c.prospect_id = sqlc.arg(loser_id)
ON CONFLICT DO NOTHING;

-- name: RepointMergedProspects :exec
UPDATE prospect.prospects SET merged_into = sqlc.arg(winner_id) WHERE merged_into = sqlc.arg(loser_id);

-- name: ArchiveMergedLoser :one
UPDATE prospect.prospects
SET status = 'ARCHIVED',
    merged_into = sqlc.arg(winner_id),
    tax_id = NULL,
    logo_key = NULL, logo_asset_id = NULL, logo_source_url = NULL,
    cover_key = NULL, cover_asset_id = NULL, cover_source_url = NULL,
    updated_by_admin_id = sqlc.arg(admin_id),
    updated_at = sqlc.arg(now),
    version = version + 1
WHERE prospect_id = sqlc.arg(loser_id) AND status = 'ACTIVE'
RETURNING *;

-- name: CarryProspectTaxID :one
UPDATE prospect.prospects
SET tax_id = sqlc.arg(tax_id),
    updated_by_admin_id = sqlc.arg(admin_id),
    updated_at = sqlc.arg(now),
    version = version + 1
WHERE prospect_id = sqlc.arg(winner_id) AND tax_id IS NULL
RETURNING *;

-- name: TouchProspect :one
UPDATE prospect.prospects
SET updated_by_admin_id = sqlc.arg(admin_id), updated_at = sqlc.arg(now), version = version + 1
WHERE prospect_id = sqlc.arg(prospect_id)
RETURNING *;

-- name: ListProspects :many
SELECT *
FROM prospect.prospects
WHERE (CASE WHEN sqlc.narg(status)::text IS NULL THEN status = 'ACTIVE' ELSE status = sqlc.narg(status)::text END)
  AND (sqlc.narg(outreach_status)::text IS NULL OR outreach_status = sqlc.narg(outreach_status)::text)
  AND (sqlc.narg(vendor_type)::text IS NULL OR vendor_type = sqlc.narg(vendor_type)::text)
  AND (sqlc.narg(category)::text IS NULL OR category = sqlc.narg(category)::text)
  AND (sqlc.narg(region)::text IS NULL OR region = sqlc.narg(region)::text)
  AND (sqlc.narg(keyword_pattern)::text IS NULL OR
       display_name ILIKE sqlc.narg(keyword_pattern)::text ESCAPE '\' OR
       product_summary ILIKE sqlc.narg(keyword_pattern)::text ESCAPE '\' OR
       positioning ILIKE sqlc.narg(keyword_pattern)::text ESCAPE '\' OR
       research_summary ILIKE sqlc.narg(keyword_pattern)::text ESCAPE '\')
  AND (
    sqlc.narg(after_updated_at)::timestamptz IS NULL OR
    (updated_at, prospect_id) < (sqlc.narg(after_updated_at)::timestamptz, sqlc.narg(after_id)::uuid)
  )
ORDER BY updated_at DESC, prospect_id DESC
LIMIT sqlc.arg(page_size);

-- name: ProspectsByName :many
SELECT * FROM prospect.prospects
WHERE status = 'ACTIVE' AND lower(display_name) = lower(sqlc.arg(display_name)::text)
ORDER BY created_at, prospect_id
LIMIT 20;

-- name: DuplicateProspectPairs :many
WITH reasons AS (
    SELECT a.prospect_id AS left_id, b.prospect_id AS right_id, 'NAME'::text AS reason
    FROM prospect.prospects a
    JOIN prospect.prospects b ON a.prospect_id < b.prospect_id AND lower(a.display_name) = lower(b.display_name)
    WHERE a.status = 'ACTIVE' AND b.status = 'ACTIVE'
    UNION
    SELECT ca.prospect_id, cb.prospect_id, split_part(ca.match_key, ':', 1)
    FROM prospect.prospect_contacts ca
    JOIN prospect.prospect_contacts cb ON cb.match_key = ca.match_key AND cb.prospect_id > ca.prospect_id
    JOIN prospect.prospects pa ON pa.prospect_id = ca.prospect_id AND pa.status = 'ACTIVE'
    JOIN prospect.prospects pb ON pb.prospect_id = cb.prospect_id AND pb.status = 'ACTIVE'
    WHERE ca.match_key IS NOT NULL
), candidates AS (
    SELECT left_id, right_id, array_agg(reason ORDER BY reason)::text[] AS matched_on
    FROM reasons
    GROUP BY left_id, right_id
)
SELECT sqlc.embed(a), sqlc.embed(b), c.matched_on
FROM candidates c
JOIN prospect.prospects a ON a.prospect_id = c.left_id
JOIN prospect.prospects b ON b.prospect_id = c.right_id
WHERE NOT EXISTS (
    SELECT 1 FROM prospect.prospect_distinct_pairs d WHERE d.low_prospect_id = c.left_id AND d.high_prospect_id = c.right_id)
  AND (
    sqlc.narg(after_left_id)::uuid IS NULL OR
    (a.created_at, c.left_id, b.created_at, c.right_id) >
    (sqlc.narg(after_left_created_at)::timestamptz, sqlc.narg(after_left_id)::uuid, sqlc.narg(after_right_created_at)::timestamptz, sqlc.narg(after_right_id)::uuid)
  )
ORDER BY a.created_at, c.left_id, b.created_at, c.right_id
LIMIT sqlc.arg(page_size);

-- name: LiveProspectByTaxID :one
SELECT prospect_id, status FROM prospect.prospects WHERE tax_id = $1 AND live;

-- name: LockProspectTaxID :exec
SELECT pg_advisory_xact_lock(hashtextextended('prospect.prospect_tax_id:' || sqlc.arg(tax_id)::text, 0));

-- name: ProspectsByIDs :many
SELECT * FROM prospect.prospects WHERE prospect_id = ANY(sqlc.arg(prospect_ids)::uuid[]) ORDER BY created_at, prospect_id;

-- name: ProspectsWithTaxID :many
SELECT * FROM prospect.prospects
WHERE status = 'ACTIVE' AND tax_id IS NOT NULL
  AND (
    sqlc.narg(from_created_at)::timestamptz IS NULL OR
    (created_at, prospect_id) > (sqlc.narg(from_created_at)::timestamptz, sqlc.narg(from_id)::uuid) OR
    (sqlc.arg(include_from)::boolean AND prospect_id = sqlc.narg(from_id)::uuid)
  )
ORDER BY created_at, prospect_id
LIMIT sqlc.arg(row_limit);

-- name: ClaimedStores :many
SELECT converted_store_id::bigint AS store_id FROM prospect.prospects WHERE converted_store_id = ANY(sqlc.arg(store_ids)::bigint[]);
