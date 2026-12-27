-- name: InsertViolation :one
INSERT INTO moderation.violations (
    id, store_id, buyer_id, account_id, case_id, category, severity, escalated_from, origin_measure_id,
    hide_owner_kind, hide_id, created_by_admin_id, created_at, updated_at
)
VALUES (
    sqlc.arg(id), sqlc.narg(store_id), sqlc.narg(buyer_id), sqlc.arg(account_id), sqlc.narg(case_id), sqlc.arg(category), sqlc.arg(severity),
    sqlc.narg(escalated_from), sqlc.narg(origin_measure_id), sqlc.narg(hide_owner_kind), sqlc.narg(hide_id), sqlc.arg(admin_id), sqlc.arg(now), sqlc.arg(now)
)
RETURNING *;

-- name: InsertFindingModerationReports :exec
INSERT INTO moderation.finding_moderation_reports (violation_id, report_id)
SELECT sqlc.arg(violation_id), unnest(sqlc.arg(report_ids)::uuid[]);

-- name: InsertFindingReports :exec
INSERT INTO moderation.finding_reports (violation_id, report_id)
SELECT sqlc.arg(violation_id), unnest(sqlc.arg(report_ids)::uuid[]);

-- name: FindingReportIDs :many
SELECT violation_id, report_id
FROM moderation.finding_reports
WHERE violation_id = ANY(sqlc.arg(violation_ids)::uuid[])
ORDER BY violation_id, report_id;

-- name: CountRecentMediumViolations :one
SELECT count(*)
FROM moderation.violations
WHERE store_id IS NOT NULL AND account_id = sqlc.arg(account_id) AND status = 'ENFORCED' AND COALESCE(escalated_from, severity) = 'MEDIUM'
  AND created_at >= sqlc.arg(since);

-- name: ViolationByID :one
SELECT *
FROM moderation.violations
WHERE id = $1 AND store_id IS NOT NULL;

-- name: ViolationsByIDs :many
SELECT *
FROM moderation.violations
WHERE id = ANY(sqlc.arg(ids)::uuid[]) AND store_id IS NOT NULL
ORDER BY id;

-- name: OriginFindings :many
SELECT *
FROM moderation.violations
WHERE origin_measure_id = sqlc.arg(measure_id)::uuid AND store_id IS NOT NULL AND status = 'ENFORCED'
ORDER BY created_at, id;

-- name: RevokeViolations :many
UPDATE moderation.violations
SET status = 'REVOKED',
    revoked_reason = sqlc.arg(reason)::text,
    revoked_by_admin_id = sqlc.narg(admin_id)::bigint,
    revoked_by_system_cause = sqlc.narg(system_cause)::text,
    revoked_at = sqlc.arg(now)::timestamptz,
    updated_at = sqlc.arg(now)::timestamptz,
    revoked_cascade_from_measure_id = sqlc.narg(cascade_from_measure_id)::uuid,
    revoke_note = sqlc.narg(note)::text
WHERE id = ANY(sqlc.arg(ids)::uuid[]) AND status = 'ENFORCED'
RETURNING *;

-- name: AdminViolations :many
SELECT *
FROM moderation.violations v
WHERE v.store_id IS NOT NULL
  AND (sqlc.narg(store_id)::bigint IS NULL OR v.store_id = sqlc.narg(store_id))
  AND (sqlc.narg(account_id)::bigint IS NULL OR v.account_id = sqlc.narg(account_id))
  AND (sqlc.narg(status)::text IS NULL OR v.status = sqlc.narg(status))
  AND (
    sqlc.narg(after_created_at)::timestamptz IS NULL OR
    (v.created_at, v.id) < (sqlc.narg(after_created_at)::timestamptz, sqlc.narg(after_id)::uuid)
  )
ORDER BY v.created_at DESC, v.id DESC
LIMIT sqlc.arg(page_size);

-- name: InsertMeasure :one
WITH created AS (
    INSERT INTO moderation.measures (
        id, account_id, store_id, buyer_id, kind, basis, risk_ground, lead_finding_id, review_by, statement, starts_at, ends_at,
        termination_ground, derived_from_measure_id, derivation, source_case_id, source_authority_order_id, current_revision, request_id, request_hash,
        created_by_admin_id, system_cause, automated_detection, automated_decision, created_at, updated_at, cancel_unshipped_orders
    )
    VALUES (
        sqlc.arg(id), sqlc.arg(account_id), sqlc.narg(store_id), sqlc.narg(buyer_id), sqlc.arg(kind), sqlc.arg(basis), sqlc.narg(risk_ground),
        sqlc.narg(lead_finding_id), sqlc.narg(review_by), sqlc.arg(statement), sqlc.arg(starts_at), sqlc.narg(ends_at),
        sqlc.narg(termination_ground), sqlc.narg(derived_from_measure_id), sqlc.narg(derivation), sqlc.narg(source_case_id), sqlc.narg(source_authority_order_id),
        1, sqlc.narg(request_id), sqlc.narg(request_hash), sqlc.narg(admin_id), sqlc.narg(system_cause), sqlc.arg(automated_detection), sqlc.arg(automated_decision), sqlc.arg(now), sqlc.arg(now), sqlc.arg(cancel_unshipped_orders)
    )
    RETURNING *
), history AS (
    INSERT INTO moderation.measure_revisions (measure_id, revision, statement, ends_at, admin_id, system_cause, created_at)
    SELECT id, current_revision, statement, ends_at, created_by_admin_id, system_cause, created_at FROM created
)
SELECT * FROM created;

-- name: InsertMeasureWithAdminRequest :one
WITH created AS (
    INSERT INTO moderation.measures (
        id, account_id, store_id, buyer_id, kind, basis, risk_ground, lead_finding_id, review_by, statement, starts_at, ends_at,
        termination_ground, derived_from_measure_id, derivation, source_case_id, source_authority_order_id, current_revision, request_id, request_hash,
        created_by_admin_id, system_cause, automated_detection, automated_decision, created_at, updated_at, cancel_unshipped_orders
    )
    VALUES (
        sqlc.arg(id), sqlc.arg(account_id), sqlc.narg(store_id), sqlc.narg(buyer_id), sqlc.arg(kind), sqlc.arg(basis), sqlc.narg(risk_ground),
        sqlc.narg(lead_finding_id), sqlc.narg(review_by), sqlc.arg(statement), sqlc.arg(starts_at), sqlc.narg(ends_at),
        sqlc.narg(termination_ground), sqlc.narg(derived_from_measure_id), sqlc.narg(derivation), sqlc.narg(source_case_id), sqlc.narg(source_authority_order_id),
        1, sqlc.narg(request_id), sqlc.narg(request_hash), sqlc.narg(admin_id), sqlc.narg(system_cause), sqlc.arg(automated_detection), sqlc.arg(automated_decision), sqlc.arg(now), sqlc.arg(now), sqlc.arg(cancel_unshipped_orders)
    )
    ON CONFLICT (created_by_admin_id, request_id) WHERE system_cause IS NULL DO NOTHING
    RETURNING *
), history AS (
    INSERT INTO moderation.measure_revisions (measure_id, revision, statement, ends_at, admin_id, system_cause, created_at)
    SELECT id, current_revision, statement, ends_at, created_by_admin_id, system_cause, created_at FROM created
)
SELECT * FROM created;

-- name: InsertMeasureWithSystemRequest :one
WITH created AS (
    INSERT INTO moderation.measures (
        id, account_id, store_id, buyer_id, kind, basis, risk_ground, lead_finding_id, review_by, statement, starts_at, ends_at,
        termination_ground, derived_from_measure_id, derivation, source_case_id, source_authority_order_id, current_revision, request_id, request_hash,
        created_by_admin_id, system_cause, automated_detection, automated_decision, created_at, updated_at, cancel_unshipped_orders
    )
    VALUES (
        sqlc.arg(id), sqlc.arg(account_id), sqlc.narg(store_id), sqlc.narg(buyer_id), sqlc.arg(kind), sqlc.arg(basis), sqlc.narg(risk_ground),
        sqlc.narg(lead_finding_id), sqlc.narg(review_by), sqlc.arg(statement), sqlc.arg(starts_at), sqlc.narg(ends_at),
        sqlc.narg(termination_ground), sqlc.narg(derived_from_measure_id), sqlc.narg(derivation), sqlc.narg(source_case_id), sqlc.narg(source_authority_order_id),
        1, sqlc.narg(request_id), sqlc.narg(request_hash), sqlc.narg(admin_id), sqlc.narg(system_cause), sqlc.arg(automated_detection), sqlc.arg(automated_decision), sqlc.arg(now), sqlc.arg(now), sqlc.arg(cancel_unshipped_orders)
    )
    ON CONFLICT (system_cause, request_id) WHERE system_cause IS NOT NULL DO NOTHING
    RETURNING *
), history AS (
    INSERT INTO moderation.measure_revisions (measure_id, revision, statement, ends_at, admin_id, system_cause, created_at)
    SELECT id, current_revision, statement, ends_at, created_by_admin_id, system_cause, created_at FROM created
)
SELECT * FROM created;

-- name: InsertMeasureContents :exec
INSERT INTO moderation.measure_contents (measure_id, content_kind, content_id, evidence_owner_kind, evidence_snapshot_id)
SELECT sqlc.arg(measure_id)::uuid, (sqlc.arg(kinds)::text[])[i], (sqlc.arg(ids)::uuid[])[i],
       NULLIF((sqlc.arg(evidence_owner_kinds)::text[])[i], ''),
       NULLIF((sqlc.arg(evidence_snapshot_ids)::uuid[])[i], '00000000-0000-0000-0000-000000000000'::uuid)
FROM generate_series(1, cardinality(sqlc.arg(ids)::uuid[])) AS i;

-- name: ActiveTakedownOfContent :one
SELECT measure_id
FROM moderation.measure_contents
WHERE content_kind = sqlc.arg(content_kind) AND content_id = sqlc.arg(content_id) AND measure_status = 'ENFORCED';

-- name: ActiveTakedownOfContents :one
SELECT EXISTS (
    SELECT 1
    FROM moderation.measure_contents c
    JOIN generate_series(1, cardinality(sqlc.arg(ids)::uuid[])) AS i
        ON c.content_kind = (sqlc.arg(kinds)::text[])[i] AND c.content_id = (sqlc.arg(ids)::uuid[])[i]
    WHERE c.measure_status = 'ENFORCED'
);

-- name: MeasureContents :many
SELECT measure_id, content_kind, content_id, evidence_owner_kind, evidence_snapshot_id
FROM moderation.measure_contents
WHERE measure_id = ANY(sqlc.arg(measure_ids)::uuid[])
ORDER BY measure_id, content_kind COLLATE "C", content_id;

-- name: MeasureContentRefs :many
SELECT content_kind, content_id, evidence_owner_kind, evidence_snapshot_id
FROM moderation.measure_contents
WHERE measure_id = sqlc.arg(measure_id)
ORDER BY content_kind COLLATE "C", content_id;

-- name: ActiveMeasureEvidenceRefsByStore :many
SELECT m.id AS measure_id, c.evidence_owner_kind
FROM moderation.measures m
JOIN moderation.measure_contents c ON c.measure_id = m.id
WHERE m.store_id = ANY(sqlc.arg(store_ids)::bigint[]) AND m.kind = 'CONTENT_TAKEDOWN' AND m.status = 'ENFORCED' AND c.evidence_owner_kind IS NOT NULL
ORDER BY m.id, c.evidence_owner_kind;

-- name: LinkedMeasureExists :one
SELECT EXISTS (
    SELECT 1 FROM moderation.measures
    WHERE derived_from_measure_id = sqlc.arg(derived_from_measure_id) AND derivation = 'LINKED_ACCOUNT' AND account_id = sqlc.arg(account_id) AND status = 'ENFORCED'
);

-- name: LinkedMeasureAccounts :many
SELECT DISTINCT account_id
FROM moderation.measures
WHERE derived_from_measure_id = ANY(sqlc.arg(source_ids)::uuid[]) AND derivation = 'LINKED_ACCOUNT' AND status = 'ENFORCED'
ORDER BY account_id;

-- name: LinkedMeasuresOf :many
SELECT *
FROM moderation.measures
WHERE derived_from_measure_id = sqlc.arg(source_id) AND derivation = 'LINKED_ACCOUNT' AND status = 'ENFORCED'
ORDER BY id;

-- name: InsertMeasureFinding :exec
INSERT INTO moderation.measure_findings (measure_id, violation_id)
VALUES (sqlc.arg(measure_id), sqlc.arg(violation_id));

-- name: MeasureFindings :many
SELECT mf.measure_id, sqlc.embed(v)
FROM moderation.measure_findings mf
JOIN moderation.violations v ON v.id = mf.violation_id
JOIN moderation.measures m ON m.id = mf.measure_id
WHERE mf.measure_id = ANY(sqlc.arg(measure_ids)::uuid[])
ORDER BY mf.measure_id, (v.id = m.lead_finding_id) DESC, v.created_at, v.id;

-- name: MeasuresCitingFindings :many
SELECT DISTINCT m.*
FROM moderation.measure_findings mf
JOIN moderation.measures m ON m.id = mf.measure_id
WHERE mf.violation_id = ANY(sqlc.arg(violation_ids)::uuid[]) AND m.store_id IS NOT NULL AND m.status = 'ENFORCED' AND m.id <> sqlc.arg(except_id)
ORDER BY m.id;

-- name: DerivedMeasuresOf :many
SELECT *
FROM moderation.measures
WHERE derived_from_measure_id = sqlc.arg(derived_from_measure_id) AND status = 'ENFORCED'
ORDER BY id;

-- name: MeasureByID :one
SELECT *
FROM moderation.measures
WHERE id = $1 AND store_id IS NOT NULL;

-- name: MeasuresByIDs :many
SELECT *
FROM moderation.measures
WHERE id = ANY(sqlc.arg(ids)::uuid[]) AND store_id IS NOT NULL
ORDER BY id;

-- name: MeasureByAdminRequest :one
SELECT *
FROM moderation.measures
WHERE created_by_admin_id = sqlc.arg(admin_id)
  AND system_cause IS NULL
  AND request_id = sqlc.arg(request_id);

-- name: MeasureBySystemRequest :one
SELECT *
FROM moderation.measures
WHERE system_cause = sqlc.arg(system_cause)
  AND request_id = sqlc.arg(request_id);

-- name: MeasureRevisions :many
SELECT *
FROM moderation.measure_revisions
WHERE measure_id = $1
ORDER BY revision;

-- name: AdvanceMeasureRevision :one
WITH advanced AS (
    UPDATE moderation.measures
    SET current_revision = current_revision + 1,
        statement = sqlc.arg(statement)::text,
        ends_at = sqlc.narg(ends_at)::timestamptz,
        updated_at = sqlc.arg(now),
        version = version + 1
    WHERE id = sqlc.arg(id) AND version = sqlc.arg(expected_version) AND status = 'ENFORCED'
    RETURNING *
), history AS (
    INSERT INTO moderation.measure_revisions (measure_id, revision, statement, ends_at, admin_id, system_cause, created_at)
    SELECT id, current_revision, statement, ends_at, sqlc.narg(admin_id)::bigint, sqlc.narg(system_cause)::text, updated_at FROM advanced
)
SELECT * FROM advanced;

-- name: TouchMeasure :one
UPDATE moderation.measures
SET updated_at = sqlc.arg(now),
    version = version + 1
WHERE id = sqlc.arg(id) AND version = sqlc.arg(expected_version) AND status = 'ENFORCED'
RETURNING *;

-- name: SetMeasureReview :one
UPDATE moderation.measures
SET review_by = sqlc.arg(review_by)::timestamptz,
    updated_at = sqlc.arg(now),
    version = version + 1
WHERE id = sqlc.arg(id) AND version = sqlc.arg(expected_version) AND status = 'ENFORCED' AND basis = 'RISK'
RETURNING *;

-- name: RevokeMeasure :one
UPDATE moderation.measures
SET status = 'REVOKED',
    revoked_reason = sqlc.arg(reason)::text,
    revoked_by_admin_id = sqlc.narg(admin_id)::bigint,
    revoked_by_system_cause = sqlc.narg(system_cause)::text,
    revoked_at = sqlc.arg(now)::timestamptz,
    updated_at = sqlc.arg(now)::timestamptz,
    version = version + 1
WHERE id = sqlc.arg(id) AND version = sqlc.arg(expected_version) AND status = 'ENFORCED'
RETURNING *;

-- name: CascadeRevokeMeasures :many
UPDATE moderation.measures
SET status = 'REVOKED',
    revoked_reason = sqlc.arg(reason)::text,
    revoked_by_admin_id = sqlc.narg(admin_id)::bigint,
    revoked_by_system_cause = sqlc.narg(system_cause)::text,
    revoked_at = sqlc.arg(now)::timestamptz,
    updated_at = sqlc.arg(now)::timestamptz,
    revoked_cascade_from_measure_id = sqlc.arg(cascade_from_measure_id)::uuid,
    version = version + 1
WHERE id = ANY(sqlc.arg(ids)::uuid[]) AND status = 'ENFORCED'
RETURNING *;

-- name: InsertGovernanceNote :one
INSERT INTO moderation.governance_notes (note_id, measure_id, case_id, admin_id, body, severity_from, severity_to, created_at)
VALUES (sqlc.arg(note_id), sqlc.narg(measure_id), sqlc.narg(case_id), sqlc.arg(admin_id), sqlc.arg(body), sqlc.narg(severity_from), sqlc.narg(severity_to), sqlc.arg(now))
RETURNING *;

-- name: MeasureNotes :many
SELECT *
FROM moderation.governance_notes
WHERE measure_id = sqlc.arg(measure_id)
  AND (
    sqlc.narg(after_created_at)::timestamptz IS NULL OR
    (created_at, note_id) > (sqlc.narg(after_created_at)::timestamptz, sqlc.narg(after_id)::uuid)
  )
ORDER BY created_at, note_id
LIMIT sqlc.arg(page_size);

-- name: CaseNotes :many
SELECT *
FROM moderation.governance_notes
WHERE case_id = sqlc.arg(case_id)
  AND (
    sqlc.narg(after_created_at)::timestamptz IS NULL OR
    (created_at, note_id) > (sqlc.narg(after_created_at)::timestamptz, sqlc.narg(after_id)::uuid)
  )
ORDER BY created_at, note_id
LIMIT sqlc.arg(page_size);

-- name: InsertMeasureRequest :one
INSERT INTO moderation.measure_requests (id, measure_id, buyer_id, request_id, kind, state, reason, revision, submitted_at, basis)
SELECT sqlc.arg(id)::uuid, m.id, sqlc.narg(buyer_id)::bigint, sqlc.narg(request_id)::uuid, sqlc.arg(kind)::text, 'PENDING', sqlc.arg(reason)::text,
    sqlc.arg(revision)::integer, sqlc.arg(now)::timestamptz, m.basis
FROM moderation.measures m
WHERE m.id = sqlc.arg(measure_id)
RETURNING *;

-- name: InsertRequestEvidence :exec
INSERT INTO moderation.measure_request_evidence (request_id, position, asset_id, object_key)
VALUES (sqlc.arg(request_id), sqlc.arg(position), sqlc.arg(asset_id), sqlc.arg(object_key));

-- name: RequestEvidence :many
SELECT *
FROM moderation.measure_request_evidence
WHERE request_id = $1
ORDER BY position;

-- name: RequestsEvidence :many
SELECT *
FROM moderation.measure_request_evidence
WHERE request_id = ANY(sqlc.arg(request_ids)::uuid[])
ORDER BY request_id, position;

-- name: RequestsByMeasures :many
SELECT *
FROM moderation.measure_requests
WHERE measure_id = ANY(sqlc.arg(measure_ids)::uuid[])
ORDER BY measure_id, submitted_at DESC, id DESC;

-- name: DecideRequest :one
UPDATE moderation.measure_requests
SET state = sqlc.arg(state)::text,
    decision_reason = sqlc.arg(reason)::text,
    decided_by_admin_id = sqlc.arg(admin_id)::bigint,
    decided_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id) AND state = 'PENDING'
RETURNING *;

-- name: CloseRequests :many
UPDATE moderation.measure_requests
SET state = 'CLOSED',
    close_cause = 'REVOKED',
    decided_by_admin_id = sqlc.narg(admin_id)::bigint,
    decided_at = sqlc.arg(now)::timestamptz
WHERE measure_id = ANY(sqlc.arg(measure_ids)::uuid[]) AND state = 'PENDING'
RETURNING *;

-- name: CloseEndedRemediations :many
UPDATE moderation.measure_requests r
SET state = 'CLOSED',
    close_cause = 'ENDED',
    decided_by_admin_id = NULL,
    decided_at = COALESCE(m.ends_at, r.submitted_at)
FROM moderation.measures m
WHERE m.id = r.measure_id AND r.measure_id = ANY(sqlc.arg(measure_ids)::uuid[]) AND r.kind = 'REMEDIATION' AND r.state = 'PENDING'
RETURNING r.*;

-- name: MeasuresWithEndedRemediation :many
SELECT m.*
FROM moderation.measures m
WHERE m.status = 'ENFORCED' AND m.kind = 'SUSPENSION' AND m.id <> ALL(sqlc.arg(active_ids)::uuid[])
  AND (sqlc.narg(account_id)::bigint IS NULL OR m.account_id = sqlc.narg(account_id))
  AND EXISTS (SELECT 1 FROM moderation.measure_requests r WHERE r.measure_id = m.id AND r.kind = 'REMEDIATION' AND r.state = 'PENDING')
ORDER BY m.id;


-- name: AccountMeasures :many
SELECT m.*
FROM moderation.measures m
WHERE m.store_id IS NOT NULL AND m.account_id = sqlc.arg(account_id)
  AND (sqlc.narg(state)::text IS NULL
    OR (sqlc.narg(state)::text = 'ISSUED' AND m.status = 'ENFORCED' AND m.kind IN ('WARNING', 'CONTENT_TAKEDOWN'))
    OR (sqlc.narg(state)::text = 'REVOKED' AND m.status = 'REVOKED')
    OR (sqlc.narg(state)::text = 'ACTIVE' AND m.id = ANY(sqlc.arg(active_ids)::uuid[]))
    OR (sqlc.narg(state)::text = 'SCHEDULED' AND m.id = ANY(sqlc.arg(scheduled_ids)::uuid[]))
    OR (sqlc.narg(state)::text = 'ENDED' AND m.status = 'ENFORCED' AND m.kind IN ('SUSPENSION', 'TERMINATION') AND m.id <> ALL(sqlc.arg(active_ids)::uuid[]) AND m.id <> ALL(sqlc.arg(scheduled_ids)::uuid[])))
  AND (
    sqlc.narg(after_at)::timestamptz IS NULL OR
    (m.created_at, m.id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid)
  )
ORDER BY m.created_at DESC, m.id DESC
LIMIT sqlc.arg(page_size);

-- name: AdminMeasures :many
SELECT m.*
FROM moderation.measures m
WHERE m.store_id IS NOT NULL
  AND (sqlc.narg(store_id)::bigint IS NULL OR m.store_id = sqlc.narg(store_id))
  AND (sqlc.narg(account_id)::bigint IS NULL OR m.account_id = sqlc.narg(account_id))
  AND (sqlc.narg(source_case_id)::uuid IS NULL OR m.source_case_id = sqlc.narg(source_case_id)::uuid OR EXISTS (
    SELECT 1 FROM moderation.measure_findings mf
    JOIN moderation.finding_reports fr ON fr.violation_id = mf.violation_id
    JOIN moderation.store_reports r ON r.id = fr.report_id
    WHERE mf.measure_id = m.id AND r.case_id = sqlc.narg(source_case_id)::uuid))
  AND (sqlc.narg(source_report_id)::uuid IS NULL OR EXISTS (
    SELECT 1 FROM moderation.measure_findings mf
    JOIN moderation.finding_reports fr ON fr.violation_id = mf.violation_id
    WHERE mf.measure_id = m.id AND fr.report_id = sqlc.narg(source_report_id)::uuid))
  AND (sqlc.narg(source_authority_order_id)::uuid IS NULL OR m.source_authority_order_id = sqlc.narg(source_authority_order_id)::uuid OR EXISTS (
    SELECT 1 FROM moderation.measure_findings mf
    JOIN moderation.finding_authority_orders fa ON fa.violation_id = mf.violation_id
    WHERE mf.measure_id = m.id AND fa.order_id = sqlc.narg(source_authority_order_id)::uuid))
  AND (sqlc.narg(basis)::text IS NULL OR m.basis = sqlc.narg(basis))
  AND (sqlc.narg(request_state)::text IS NULL AND sqlc.narg(request_kind)::text IS NULL OR EXISTS (
    SELECT 1 FROM moderation.measure_requests r
    WHERE r.measure_id = m.id
      AND (sqlc.narg(request_kind)::text IS NULL OR r.kind = sqlc.narg(request_kind)::text)
      AND (sqlc.narg(request_state)::text IS NULL OR sqlc.narg(request_state)::text =
        CASE WHEN r.state = 'PENDING' AND r.kind = 'REMEDIATION' AND m.id <> ALL(sqlc.arg(active_ids)::uuid[]) THEN 'CLOSED' ELSE r.state END)))
  AND (sqlc.narg(state)::text IS NULL
    OR (sqlc.narg(state)::text = 'ISSUED' AND m.status = 'ENFORCED' AND m.kind IN ('WARNING', 'CONTENT_TAKEDOWN'))
    OR (sqlc.narg(state)::text = 'REVOKED' AND m.status = 'REVOKED')
    OR (sqlc.narg(state)::text = 'ACTIVE' AND m.id = ANY(sqlc.arg(active_ids)::uuid[]))
    OR (sqlc.narg(state)::text = 'SCHEDULED' AND m.id = ANY(sqlc.arg(scheduled_ids)::uuid[]))
    OR (sqlc.narg(state)::text = 'ENDED' AND m.status = 'ENFORCED' AND m.kind IN ('SUSPENSION', 'TERMINATION') AND m.id <> ALL(sqlc.arg(active_ids)::uuid[]) AND m.id <> ALL(sqlc.arg(scheduled_ids)::uuid[])))
  AND (
    sqlc.narg(after_at)::timestamptz IS NULL OR
    (m.created_at, m.id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid)
  )
ORDER BY m.created_at DESC, m.id DESC
LIMIT sqlc.arg(page_size);

-- name: AdminMeasuresPendingRequests :many
SELECT sqlc.embed(m), q.submitted_at AS sort_at
FROM moderation.measures m
JOIN moderation.measure_requests q ON q.measure_id = m.id AND q.state = 'PENDING'
  AND (q.kind = 'APPEAL' OR m.id = ANY(sqlc.arg(active_ids)::uuid[]))
WHERE m.store_id IS NOT NULL
  AND (sqlc.narg(store_id)::bigint IS NULL OR m.store_id = sqlc.narg(store_id))
  AND (sqlc.narg(account_id)::bigint IS NULL OR m.account_id = sqlc.narg(account_id))
  AND (sqlc.narg(source_case_id)::uuid IS NULL OR m.source_case_id = sqlc.narg(source_case_id)::uuid OR EXISTS (
    SELECT 1 FROM moderation.measure_findings mf
    JOIN moderation.finding_reports fr ON fr.violation_id = mf.violation_id
    JOIN moderation.store_reports r ON r.id = fr.report_id
    WHERE mf.measure_id = m.id AND r.case_id = sqlc.narg(source_case_id)::uuid))
  AND (sqlc.narg(source_report_id)::uuid IS NULL OR EXISTS (
    SELECT 1 FROM moderation.measure_findings mf
    JOIN moderation.finding_reports fr ON fr.violation_id = mf.violation_id
    WHERE mf.measure_id = m.id AND fr.report_id = sqlc.narg(source_report_id)::uuid))
  AND (sqlc.narg(source_authority_order_id)::uuid IS NULL OR m.source_authority_order_id = sqlc.narg(source_authority_order_id)::uuid OR EXISTS (
    SELECT 1 FROM moderation.measure_findings mf
    JOIN moderation.finding_authority_orders fa ON fa.violation_id = mf.violation_id
    WHERE mf.measure_id = m.id AND fa.order_id = sqlc.narg(source_authority_order_id)::uuid))
  AND (sqlc.narg(basis)::text IS NULL OR m.basis = sqlc.narg(basis))
  AND (sqlc.narg(request_kind)::text IS NULL OR q.kind = sqlc.narg(request_kind)::text)
  AND (sqlc.narg(state)::text IS NULL
    OR (sqlc.narg(state)::text = 'ISSUED' AND m.status = 'ENFORCED' AND m.kind IN ('WARNING', 'CONTENT_TAKEDOWN'))
    OR (sqlc.narg(state)::text = 'REVOKED' AND m.status = 'REVOKED')
    OR (sqlc.narg(state)::text = 'ACTIVE' AND m.id = ANY(sqlc.arg(active_ids)::uuid[]))
    OR (sqlc.narg(state)::text = 'SCHEDULED' AND m.id = ANY(sqlc.arg(scheduled_ids)::uuid[]))
    OR (sqlc.narg(state)::text = 'ENDED' AND m.status = 'ENFORCED' AND m.kind IN ('SUSPENSION', 'TERMINATION') AND m.id <> ALL(sqlc.arg(active_ids)::uuid[]) AND m.id <> ALL(sqlc.arg(scheduled_ids)::uuid[])))
  AND (
    sqlc.narg(after_at)::timestamptz IS NULL OR
    (q.submitted_at, m.id) > (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid)
  )
ORDER BY q.submitted_at, m.id
LIMIT sqlc.arg(page_size);

-- name: AdminMeasuresReviewDue :many
SELECT sqlc.embed(m), m.review_by AS sort_at
FROM moderation.measures m
WHERE m.store_id IS NOT NULL
  AND m.id IN (SELECT r.measure_id FROM moderation.review_measure_review(sqlc.arg(now)::timestamptz) r)
  AND (sqlc.narg(store_id)::bigint IS NULL OR m.store_id = sqlc.narg(store_id))
  AND (sqlc.narg(account_id)::bigint IS NULL OR m.account_id = sqlc.narg(account_id))
  AND (sqlc.narg(source_case_id)::uuid IS NULL OR m.source_case_id = sqlc.narg(source_case_id)::uuid OR EXISTS (
    SELECT 1 FROM moderation.measure_findings mf
    JOIN moderation.finding_reports fr ON fr.violation_id = mf.violation_id
    JOIN moderation.store_reports r ON r.id = fr.report_id
    WHERE mf.measure_id = m.id AND r.case_id = sqlc.narg(source_case_id)::uuid))
  AND (sqlc.narg(source_report_id)::uuid IS NULL OR EXISTS (
    SELECT 1 FROM moderation.measure_findings mf
    JOIN moderation.finding_reports fr ON fr.violation_id = mf.violation_id
    WHERE mf.measure_id = m.id AND fr.report_id = sqlc.narg(source_report_id)::uuid))
  AND (sqlc.narg(source_authority_order_id)::uuid IS NULL OR m.source_authority_order_id = sqlc.narg(source_authority_order_id)::uuid OR EXISTS (
    SELECT 1 FROM moderation.measure_findings mf
    JOIN moderation.finding_authority_orders fa ON fa.violation_id = mf.violation_id
    WHERE mf.measure_id = m.id AND fa.order_id = sqlc.narg(source_authority_order_id)::uuid))
  AND (sqlc.narg(basis)::text IS NULL OR m.basis = sqlc.narg(basis))
  AND (sqlc.narg(request_state)::text IS NULL AND sqlc.narg(request_kind)::text IS NULL OR EXISTS (
    SELECT 1 FROM moderation.measure_requests r
    WHERE r.measure_id = m.id
      AND (sqlc.narg(request_kind)::text IS NULL OR r.kind = sqlc.narg(request_kind)::text)
      AND (sqlc.narg(request_state)::text IS NULL OR sqlc.narg(request_state)::text =
        CASE WHEN r.state = 'PENDING' AND r.kind = 'REMEDIATION' AND m.id <> ALL(sqlc.arg(active_ids)::uuid[]) THEN 'CLOSED' ELSE r.state END)))
  AND (sqlc.narg(state)::text IS NULL
    OR (sqlc.narg(state)::text = 'ISSUED' AND m.status = 'ENFORCED' AND m.kind IN ('WARNING', 'CONTENT_TAKEDOWN'))
    OR (sqlc.narg(state)::text = 'REVOKED' AND m.status = 'REVOKED')
    OR (sqlc.narg(state)::text = 'ACTIVE' AND m.id = ANY(sqlc.arg(active_ids)::uuid[]))
    OR (sqlc.narg(state)::text = 'SCHEDULED' AND m.id = ANY(sqlc.arg(scheduled_ids)::uuid[]))
    OR (sqlc.narg(state)::text = 'ENDED' AND m.status = 'ENFORCED' AND m.kind IN ('SUSPENSION', 'TERMINATION') AND m.id <> ALL(sqlc.arg(active_ids)::uuid[]) AND m.id <> ALL(sqlc.arg(scheduled_ids)::uuid[])))
  AND (
    sqlc.narg(after_at)::timestamptz IS NULL OR
    (m.review_by, m.id) > (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid)
  )
ORDER BY m.review_by, m.id
LIMIT sqlc.arg(page_size);

-- name: QualifyingCitedFindings :many
SELECT v.id
FROM moderation.violations v
JOIN moderation.measures om ON om.id = v.origin_measure_id
WHERE v.id = ANY(sqlc.arg(ids)::uuid[]) AND v.store_id IS NOT NULL AND v.account_id = sqlc.arg(account_id) AND v.status = 'ENFORCED'
  AND om.created_at <= sqlc.arg(older_than)::timestamptz
ORDER BY v.id;

-- name: OpenNoticeTerminations :many
SELECT *
FROM moderation.measures
WHERE account_id = $1 AND status = 'ENFORCED' AND kind = 'TERMINATION' AND termination_ground = 'NOTICE' AND ends_at IS NULL
ORDER BY id;

-- name: ReviewMeasureAppealByIDs :many
SELECT r.request_id::uuid AS request_id, r.start_at::timestamptz AS start_at, r.due_at::timestamptz AS due_at
FROM moderation.review_measure_appeal(sqlc.arg(at)::timestamptz) r
WHERE r.request_id = ANY(sqlc.arg(ids)::uuid[]);

-- name: ReviewMeasureLiftRequestByIDs :many
SELECT r.request_id::uuid AS request_id, r.start_at::timestamptz AS start_at, r.due_at::timestamptz AS due_at
FROM moderation.review_measure_lift_request(sqlc.arg(at)::timestamptz) r
WHERE r.request_id = ANY(sqlc.arg(ids)::uuid[]);

-- name: ReviewMeasureReviewByIDs :many
SELECT r.measure_id::uuid AS measure_id, r.start_at::timestamptz AS start_at, r.due_at::timestamptz AS due_at
FROM moderation.review_measure_review(sqlc.arg(at)::timestamptz) r
WHERE r.measure_id = ANY(sqlc.arg(ids)::uuid[]);

-- name: BuyerMeasureByID :one
SELECT *
FROM moderation.measures
WHERE id = $1 AND buyer_id IS NOT NULL;

-- name: BuyerMeasureViolations :many
SELECT *
FROM moderation.violations
WHERE origin_measure_id = sqlc.arg(measure_id)::uuid AND buyer_id IS NOT NULL
ORDER BY id;

-- name: BuyerHasOtherActiveMeasure :one
SELECT EXISTS (
    SELECT 1 FROM moderation.measures
    WHERE buyer_id = sqlc.arg(buyer_id) AND id <> sqlc.arg(measure_id) AND kind IN ('BUYER_RESTRICTION', 'ACCOUNT_SUSPENSION')
      AND status = 'ENFORCED' AND (ends_at IS NULL OR ends_at > sqlc.arg(now)::timestamptz)
);

-- name: InsertHideAppeal :one
INSERT INTO moderation.measure_requests (id, hide_violation_id, buyer_id, request_id, kind, state, reason, submitted_at)
VALUES (sqlc.arg(id), sqlc.arg(violation_id)::uuid, sqlc.arg(buyer_id)::bigint, sqlc.arg(request_id)::uuid, 'APPEAL', 'PENDING', sqlc.arg(reason), sqlc.arg(now))
RETURNING *;

-- name: RequestByID :one
SELECT * FROM moderation.measure_requests WHERE id = $1;

-- name: RequestByBuyerRequestID :one
SELECT * FROM moderation.measure_requests WHERE buyer_id = sqlc.arg(buyer_id)::bigint AND request_id = sqlc.arg(request_id)::uuid;

-- name: AppealOfHide :one
SELECT * FROM moderation.measure_requests WHERE hide_violation_id = sqlc.arg(violation_id)::uuid AND kind = 'APPEAL';

-- name: CloseHideRequests :many
UPDATE moderation.measure_requests
SET state = 'CLOSED',
    close_cause = 'REVOKED',
    decided_by_admin_id = sqlc.narg(admin_id)::bigint,
    decided_at = sqlc.arg(now)::timestamptz
WHERE hide_violation_id = sqlc.arg(violation_id)::uuid AND state = 'PENDING'
RETURNING *;

-- name: CloseRequestsAsEnded :many
UPDATE moderation.measure_requests
SET state = 'CLOSED',
    close_cause = 'ENDED',
    decided_at = sqlc.arg(now)::timestamptz
WHERE id = ANY(sqlc.arg(ids)::uuid[]) AND state = 'PENDING'
RETURNING *;

-- name: PendingBuyerAppealsOfAccount :many
SELECT r.id, r.buyer_id, r.measure_id, r.hide_violation_id
FROM moderation.measure_requests r
LEFT JOIN moderation.measures m ON m.id = r.measure_id
LEFT JOIN moderation.violations v ON v.id = r.hide_violation_id
WHERE r.state = 'PENDING' AND r.buyer_id IS NOT NULL AND COALESCE(m.account_id, v.account_id) = sqlc.arg(account_id)::bigint
ORDER BY r.id;

-- name: BuyerMeasuresOfAccount :many
SELECT * FROM moderation.measures WHERE account_id = sqlc.arg(account_id) AND buyer_id IS NOT NULL ORDER BY id;

-- name: BuyerMeasureForUpdate :one
SELECT * FROM moderation.measures WHERE id = sqlc.arg(id) AND buyer_id IS NOT NULL FOR UPDATE;

-- name: ViolationForUpdate :one
SELECT * FROM moderation.violations WHERE id = $1 FOR UPDATE;

-- name: LockCasesByID :many
SELECT id FROM moderation.cases WHERE id = ANY(sqlc.arg(ids)::uuid[]) ORDER BY id FOR UPDATE;

-- name: CasesOfMeasures :many
SELECT DISTINCT case_id FROM moderation.case_measures WHERE measure_id = ANY(sqlc.arg(measure_ids)::uuid[]) ORDER BY case_id;

-- name: CasesOfViolations :many
SELECT DISTINCT case_id::uuid FROM moderation.violations WHERE id = ANY(sqlc.arg(violation_ids)::uuid[]) AND case_id IS NOT NULL ORDER BY 1;

-- name: CasesWithPendingBuyerAppeal :many
SELECT c.id::uuid
FROM unnest(sqlc.arg(case_ids)::uuid[]) AS c (id)
WHERE EXISTS (
    SELECT 1 FROM moderation.case_measures cm
    JOIN moderation.measure_requests r ON r.measure_id = cm.measure_id
    WHERE cm.case_id = c.id AND r.state = 'PENDING' AND r.buyer_id IS NOT NULL
) OR EXISTS (
    SELECT 1 FROM moderation.violations v
    JOIN moderation.measure_requests r ON r.hide_violation_id = v.id
    WHERE v.case_id = c.id AND r.state = 'PENDING'
);

-- name: ClosedCaseIDs :many
SELECT id FROM moderation.cases WHERE id = ANY(sqlc.arg(ids)::uuid[]) AND closed_at IS NOT NULL ORDER BY id;

-- name: DueBuyerEndNotices :many
SELECT id, ends_at::timestamptz AS ends_at
FROM moderation.measures
WHERE buyer_id IS NOT NULL AND status = 'ENFORCED' AND end_notified_at IS NULL AND ends_at <= sqlc.arg(now)::timestamptz
  AND (ends_at, id) > (sqlc.arg(after_ends_at)::timestamptz, sqlc.arg(after_id)::uuid)
ORDER BY ends_at, id
LIMIT sqlc.arg(max_rows);

-- name: MarkBuyerEndNotified :exec
UPDATE moderation.measures SET end_notified_at = sqlc.arg(now)::timestamptz WHERE id = sqlc.arg(id) AND end_notified_at IS NULL;

-- name: MyEnforcements :many
SELECT e.id::uuid AS id, e.created_at::timestamptz AS created_at, e.hide::boolean AS hide
FROM (
    SELECT m.id, m.created_at, FALSE AS hide
    FROM moderation.measures m
    WHERE m.buyer_id = sqlc.arg(buyer_id)::bigint
    UNION ALL
    SELECT v.id, v.created_at, TRUE AS hide
    FROM moderation.violations v
    WHERE v.buyer_id = sqlc.arg(buyer_id)::bigint AND v.hide_id IS NOT NULL
) e
WHERE sqlc.narg(after_id)::uuid IS NULL OR (e.created_at, e.id) < (sqlc.narg(after_created_at)::timestamptz, sqlc.narg(after_id)::uuid)
ORDER BY e.created_at DESC, e.id DESC
LIMIT sqlc.arg(page_size);

-- name: HideAppealsOfCase :many
SELECT r.*
FROM moderation.measure_requests r
JOIN moderation.violations v ON v.id = r.hide_violation_id
WHERE v.case_id = sqlc.arg(case_id)
ORDER BY r.submitted_at, r.id;
