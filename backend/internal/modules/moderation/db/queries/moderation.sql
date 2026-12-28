-- name: OpenCaseByTarget :one
SELECT * FROM moderation.cases
WHERE target_kind = sqlc.arg(target_kind) AND closed_at IS NULL
  AND (content_id = sqlc.narg(content_id) OR (target_kind = 'BUYER' AND subject_buyer_id = sqlc.narg(buyer_id))
    OR (target_kind = 'STORE' AND subject_store_id = sqlc.narg(store_id)))
FOR UPDATE;

-- name: InsertContentCase :one
INSERT INTO moderation.cases (id, target_kind, content_id, subject_buyer_id, subject_store_id, severity, due_at, opened_at)
VALUES (sqlc.arg(id), sqlc.arg(target_kind), sqlc.arg(content_id), sqlc.narg(subject_buyer_id), sqlc.narg(subject_store_id), sqlc.arg(severity), sqlc.arg(due_at), sqlc.arg(opened_at))
ON CONFLICT (target_kind, content_id) WHERE closed_at IS NULL AND content_id IS NOT NULL DO NOTHING
RETURNING *;

-- name: InsertBuyerCase :one
INSERT INTO moderation.cases (id, target_kind, subject_buyer_id, severity, due_at, opened_at)
VALUES (sqlc.arg(id), 'BUYER', sqlc.arg(buyer_id), sqlc.arg(severity), sqlc.arg(due_at), sqlc.arg(opened_at))
ON CONFLICT (subject_buyer_id) WHERE closed_at IS NULL AND target_kind = 'BUYER' DO NOTHING
RETURNING *;

-- name: InsertStoreCase :one
INSERT INTO moderation.cases (id, target_kind, subject_store_id, severity, due_at, opened_at)
VALUES (sqlc.arg(id), 'STORE', sqlc.arg(store_id), sqlc.arg(severity), sqlc.arg(due_at), sqlc.arg(opened_at))
ON CONFLICT (subject_store_id) WHERE closed_at IS NULL AND target_kind = 'STORE' DO NOTHING
RETURNING *;

-- name: ApplySubmission :one
UPDATE moderation.cases
SET version = version + 1, severity = sqlc.arg(severity), due_at = sqlc.arg(due_at), paused_at = sqlc.narg(paused_at)
WHERE id = sqlc.arg(id) AND closed_at IS NULL
RETURNING *;

-- name: GetCase :one
SELECT * FROM moderation.cases WHERE id = sqlc.arg(id);

-- name: ExistingOpenReport :one
SELECT r.* FROM moderation.reports r
JOIN moderation.cases c ON c.id = r.case_id
WHERE c.target_kind = sqlc.arg(target_kind) AND c.closed_at IS NULL
  AND (c.content_id = sqlc.narg(content_id) OR (c.target_kind = 'BUYER' AND c.subject_buyer_id = sqlc.narg(buyer_id))
    OR (c.target_kind = 'STORE' AND c.subject_store_id = sqlc.narg(store_id)))
  AND (r.reporter_buyer_id = sqlc.narg(reporter_buyer_id) OR r.reporter_store_id = sqlc.narg(reporter_store_id));

-- name: InsertReport :one
INSERT INTO moderation.reports (id, case_id, reporter_buyer_id, reporter_store_id, created_at, product_name, store_name)
VALUES (sqlc.arg(id), sqlc.arg(case_id), sqlc.narg(reporter_buyer_id), sqlc.narg(reporter_store_id), sqlc.arg(created_at), sqlc.narg(product_name), sqlc.narg(store_name))
ON CONFLICT DO NOTHING
RETURNING *;

-- name: InsertSubmission :one
INSERT INTO moderation.report_submissions (report_id, seq, category, description, order_no, evidence_owner_kind, evidence_snapshot_id, created_at)
VALUES (sqlc.arg(report_id), sqlc.arg(seq), sqlc.arg(category), sqlc.narg(description), sqlc.narg(order_no), sqlc.narg(evidence_owner_kind), sqlc.narg(evidence_snapshot_id), sqlc.arg(created_at))
RETURNING *;

-- name: InsertSubmissionEvidence :exec
INSERT INTO moderation.submission_evidence (report_id, submission_seq, position, asset_id, object_key)
VALUES (sqlc.arg(report_id), sqlc.arg(submission_seq), sqlc.arg(position), sqlc.arg(asset_id), sqlc.arg(object_key));

-- name: LockContentReport :one
SELECT id FROM moderation.reports WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: CountReportAttachments :one
SELECT count(*) FROM moderation.submission_evidence WHERE report_id = sqlc.arg(report_id);

-- name: SubmissionOfCase :one
SELECT s.evidence_owner_kind, s.evidence_snapshot_id
FROM moderation.report_submissions s
JOIN moderation.reports r ON r.id = s.report_id
WHERE r.case_id = sqlc.arg(case_id) AND s.report_id = sqlc.arg(report_id) AND s.seq = sqlc.arg(seq);

-- name: LastSubmissionSeq :one
SELECT max(seq)::smallint FROM moderation.report_submissions WHERE report_id = sqlc.arg(report_id);

-- name: SubmissionsOfReports :many
SELECT * FROM moderation.report_submissions WHERE report_id = ANY(sqlc.arg(report_ids)::uuid[]) ORDER BY report_id, seq;

-- name: InsertReportRequest :execrows
INSERT INTO moderation.report_requests (reporter_buyer_id, reporter_store_id, request_id, report_id, submission_seq, request_hash)
VALUES (sqlc.narg(reporter_buyer_id), sqlc.narg(reporter_store_id), sqlc.arg(request_id), sqlc.arg(report_id), sqlc.arg(submission_seq), sqlc.arg(request_hash))
ON CONFLICT DO NOTHING;

-- name: ReportByRequest :one
SELECT sqlc.embed(r), sqlc.embed(s), q.request_hash
FROM moderation.report_requests q
JOIN moderation.reports r ON r.id = q.report_id
JOIN moderation.report_submissions s ON s.report_id = q.report_id AND s.seq = q.submission_seq
WHERE (q.reporter_buyer_id = sqlc.narg(reporter_buyer_id) OR q.reporter_store_id = sqlc.narg(reporter_store_id)) AND q.request_id = sqlc.arg(request_id);

-- name: ListReportsOfReporter :many
SELECT sqlc.embed(r), sqlc.embed(s), c.target_kind, c.content_id, c.subject_buyer_id, c.subject_store_id, c.decision, c.decision_note, c.closed_at
FROM moderation.reports r
JOIN moderation.cases c ON c.id = r.case_id
JOIN moderation.report_submissions s ON s.report_id = r.id AND s.seq = 0
WHERE r.reporter_buyer_id = sqlc.arg(reporter_buyer_id)
  AND (r.created_at, r.id) < (sqlc.arg(after_created)::timestamptz, sqlc.arg(after_id)::uuid)
ORDER BY r.created_at DESC, r.id DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: ListReportsOfStoreReporter :many
SELECT sqlc.embed(r), sqlc.embed(s), c.target_kind, c.content_id, c.subject_buyer_id, c.subject_store_id, c.decision, c.decision_note, c.closed_at
FROM moderation.reports r
JOIN moderation.cases c ON c.id = r.case_id
JOIN moderation.report_submissions s ON s.report_id = r.id AND s.seq = 0
WHERE r.reporter_store_id = sqlc.arg(reporter_store_id)
  AND (r.created_at, r.id) < (sqlc.arg(after_created)::timestamptz, sqlc.arg(after_id)::uuid)
ORDER BY r.created_at DESC, r.id DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: BumpDailyCount :one
INSERT INTO moderation.reporter_daily_counts AS c (reporter_buyer_id, day, submitted)
VALUES (sqlc.arg(reporter_buyer_id), sqlc.arg(day), 1)
ON CONFLICT (reporter_buyer_id) DO UPDATE
SET day = EXCLUDED.day,
    submitted = CASE WHEN c.day = EXCLUDED.day THEN c.submitted + 1 ELSE 1 END
WHERE c.day <> EXCLUDED.day OR c.submitted < sqlc.arg(daily_limit)::int
RETURNING c.submitted;

-- name: BumpStoreDailyCount :one
INSERT INTO moderation.reporter_daily_counts AS c (reporter_store_id, day, submitted)
VALUES (sqlc.arg(reporter_store_id), sqlc.arg(day), 1)
ON CONFLICT (reporter_store_id) DO UPDATE
SET day = EXCLUDED.day,
    submitted = CASE WHEN c.day = EXCLUDED.day THEN c.submitted + 1 ELSE 1 END
WHERE c.day <> EXCLUDED.day OR c.submitted < sqlc.arg(daily_limit)::int
RETURNING c.submitted;

-- name: BuyerDailyCount :one
SELECT COALESCE((SELECT submitted FROM moderation.reporter_daily_counts WHERE reporter_buyer_id = sqlc.arg(reporter_buyer_id) AND day = sqlc.arg(day)), 0)::int;

-- name: StoreDailyCount :one
SELECT COALESCE((SELECT submitted FROM moderation.reporter_daily_counts WHERE reporter_store_id = sqlc.arg(reporter_store_id) AND day = sqlc.arg(day)), 0)::int;

-- name: CaseReportsPage :many
SELECT * FROM moderation.reports
WHERE case_id = sqlc.arg(case_id)
  AND (sqlc.narg(after_id)::uuid IS NULL OR (created_at, id) > (sqlc.narg(after_created_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at, id
LIMIT sqlc.arg(max_rows)::int;

-- name: LatestSubmissionsOfCaseSnapshots :many
SELECT DISTINCT ON (s.evidence_snapshot_id) s.evidence_owner_kind, s.evidence_snapshot_id, s.report_id, s.seq, s.created_at,
       r.reporter_buyer_id, r.reporter_store_id
FROM moderation.report_submissions s
JOIN moderation.reports r ON r.id = s.report_id
WHERE r.case_id = sqlc.arg(case_id) AND s.evidence_snapshot_id IS NOT NULL
ORDER BY s.evidence_snapshot_id, s.created_at DESC, s.report_id DESC, s.seq DESC;

-- name: LatestEvidenceReportsOfCases :many
SELECT DISTINCT ON (r.case_id) r.case_id, s.evidence_owner_kind, s.evidence_snapshot_id
FROM moderation.report_submissions s
JOIN moderation.reports r ON r.id = s.report_id
WHERE r.case_id = ANY(sqlc.arg(case_ids)::uuid[]) AND s.evidence_snapshot_id IS NOT NULL
ORDER BY r.case_id, s.created_at DESC, s.report_id DESC, s.seq DESC;

-- name: BuyerReportersOfCase :many
SELECT id, reporter_buyer_id::bigint AS reporter_id, mark FROM moderation.reports
WHERE case_id = sqlc.arg(case_id) AND reporter_buyer_id > sqlc.arg(after_id)::bigint
ORDER BY reporter_buyer_id
LIMIT sqlc.arg(max_rows)::int;

-- name: StoreReportersOfCase :many
SELECT id, reporter_store_id::bigint AS reporter_id, mark FROM moderation.reports
WHERE case_id = sqlc.arg(case_id) AND reporter_store_id > sqlc.arg(after_id)::bigint
ORDER BY reporter_store_id
LIMIT sqlc.arg(max_rows)::int;

-- name: CountReportsOfCase :one
SELECT count(*) FROM moderation.reports WHERE case_id = sqlc.arg(case_id);

-- name: LockContentCase :one
SELECT version, closed_at
FROM moderation.cases
WHERE id = $1
FOR UPDATE;

-- name: CloseCase :execrows
UPDATE moderation.cases
SET decision = sqlc.arg(decision), decision_note = sqlc.narg(note),
    decided_by_admin_id = sqlc.arg(admin_id), closed_at = sqlc.arg(closed_at), paused_at = NULL, version = version + 1
WHERE id = sqlc.arg(id) AND closed_at IS NULL AND version = sqlc.arg(version);

-- name: LockOpenBuyerCase :one
SELECT id
FROM moderation.cases
WHERE target_kind = 'BUYER' AND subject_buyer_id = sqlc.arg(buyer_id) AND closed_at IS NULL
FOR UPDATE;

-- name: LockCaseTargetKind :one
SELECT target_kind
FROM moderation.cases
WHERE id = sqlc.arg(id)
FOR UPDATE;

-- name: LockCaseForMeasure :one
SELECT closed_at
FROM moderation.cases
WHERE id = sqlc.arg(id)
FOR UPDATE;

-- name: LockOpenStoreTargetCase :one
SELECT id
FROM moderation.cases
WHERE target_kind = 'STORE' AND subject_store_id = sqlc.arg(store_id) AND closed_at IS NULL
FOR UPDATE;

-- name: BumpCaseVersion :exec
UPDATE moderation.cases SET version = version + 1
WHERE id = sqlc.arg(id);

-- name: InsertCaseMeasure :exec
INSERT INTO moderation.case_measures (case_id, measure_id, relation, linked_by_admin_id, linked_at)
VALUES (sqlc.arg(case_id), sqlc.arg(measure_id), sqlc.arg(relation), sqlc.arg(admin_id), sqlc.arg(linked_at))
ON CONFLICT (case_id, measure_id) DO NOTHING;

-- name: CaseMeasuresOf :many
SELECT cm.relation, m.id, m.kind, m.status, m.starts_at, m.ends_at, m.store_id, m.buyer_id, v.category AS lead_category
FROM moderation.case_measures cm
JOIN moderation.measures m ON m.id = cm.measure_id
LEFT JOIN moderation.violations v ON v.id = m.lead_finding_id
WHERE cm.case_id = sqlc.arg(case_id)
ORDER BY cm.linked_at, m.id;

-- name: CaseFindings :many
SELECT *
FROM moderation.violations
WHERE case_id = sqlc.arg(case_id)::uuid
ORDER BY created_at, id;

-- name: ViolationForHide :one
SELECT *
FROM moderation.violations
WHERE id = sqlc.arg(id);

-- name: ListPurgeCandidates :many
SELECT r.id, r.case_id FROM moderation.reports r
JOIN moderation.cases c ON c.id = r.case_id
WHERE c.closed_at <= sqlc.arg(closed_by)::timestamptz
  AND (EXISTS (SELECT 1 FROM moderation.report_submissions s
               WHERE s.report_id = r.id AND s.cleared_at IS NULL AND (s.description IS NOT NULL OR s.order_no IS NOT NULL))
    OR EXISTS (SELECT 1 FROM moderation.submission_evidence e WHERE e.report_id = r.id AND e.cleared_at IS NULL)
    OR EXISTS (SELECT 1 FROM moderation.report_requests q WHERE q.report_id = r.id))
  AND r.id > sqlc.arg(after_id)::uuid
ORDER BY r.id
LIMIT sqlc.arg(max_rows)::int;

-- name: LockPurgeReports :many
SELECT r.id, r.case_id, r.reporter_buyer_id, r.reporter_store_id, c.subject_buyer_id, c.subject_store_id
FROM moderation.reports r
JOIN moderation.cases c ON c.id = r.case_id
WHERE r.id = ANY (sqlc.arg(ids)::uuid[])
ORDER BY r.id
FOR UPDATE OF r;

-- name: ClearDescriptionsByID :execrows
UPDATE moderation.report_submissions SET description = NULL, order_no = NULL, cleared_at = sqlc.arg(now)::timestamptz
WHERE report_id = ANY (sqlc.arg(ids)::uuid[]) AND cleared_at IS NULL;

-- name: ClearEvidenceByID :many
UPDATE moderation.submission_evidence e SET asset_id = NULL, object_key = NULL, cleared_at = sqlc.arg(now)::timestamptz
FROM (
    SELECT o.report_id, o.submission_seq, o.position, o.asset_id FROM moderation.submission_evidence o
    WHERE o.report_id = ANY (sqlc.arg(ids)::uuid[]) AND o.cleared_at IS NULL
    FOR UPDATE
) old
WHERE e.report_id = old.report_id AND e.submission_seq = old.submission_seq AND e.position = old.position
RETURNING old.asset_id::uuid AS asset_id;

-- name: DeleteReporterRequests :execrows
DELETE FROM moderation.report_requests WHERE reporter_buyer_id = sqlc.arg(reporter_buyer_id);

-- name: DeleteReportRequestsByReport :execrows
DELETE FROM moderation.report_requests WHERE report_id = ANY (sqlc.arg(report_ids)::uuid[]);

-- name: DeleteReporterDailyCount :execrows
DELETE FROM moderation.reporter_daily_counts WHERE reporter_buyer_id = sqlc.arg(reporter_buyer_id);

-- name: DeleteStoreReporterRequests :execrows
DELETE FROM moderation.report_requests WHERE reporter_store_id = sqlc.arg(reporter_store_id);

-- name: DeleteStoreReporterDailyCount :execrows
DELETE FROM moderation.reporter_daily_counts WHERE reporter_store_id = sqlc.arg(reporter_store_id);

-- name: ListCasesByOpened :many
SELECT c.*
FROM moderation.cases c
WHERE (sqlc.arg(state)::text = ''
    OR (sqlc.arg(state)::text = 'OPEN' AND c.closed_at IS NULL)
    OR (sqlc.arg(state)::text = 'CLOSED' AND c.closed_at IS NOT NULL))
  AND (cardinality(sqlc.arg(target_kinds)::text[]) = 0 OR c.target_kind = ANY(sqlc.arg(target_kinds)::text[]))
  AND (sqlc.arg(store_id)::bigint = 0 OR c.subject_store_id = sqlc.arg(store_id)::bigint)
  AND (sqlc.arg(buyer_id)::bigint = 0 OR c.subject_buyer_id = sqlc.arg(buyer_id)::bigint)
  AND (NOT sqlc.arg(awaiting_seller)::bool OR EXISTS (
        SELECT 1 FROM moderation.case_inquiries i WHERE i.case_id = c.id AND i.reply_received_at IS NULL AND i.withdrawn_at IS NULL))
  AND (cardinality(sqlc.arg(severities)::text[]) = 0 OR c.severity = ANY(sqlc.arg(severities)::text[]))
  AND (cardinality(sqlc.arg(categories)::text[]) = 0 OR EXISTS (
        SELECT 1 FROM moderation.reports r JOIN moderation.report_submissions s ON s.report_id = r.id
        WHERE r.case_id = c.id AND s.category = ANY(sqlc.arg(categories)::text[])))
  AND (c.opened_at, c.id) < (sqlc.arg(after_at)::timestamptz, sqlc.arg(after_id)::uuid)
ORDER BY c.opened_at DESC, c.id DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: ListCasesByDue :many
SELECT c.*
FROM moderation.cases c
WHERE (sqlc.arg(state)::text = ''
    OR (sqlc.arg(state)::text = 'OPEN' AND c.closed_at IS NULL)
    OR (sqlc.arg(state)::text = 'CLOSED' AND c.closed_at IS NOT NULL))
  AND (cardinality(sqlc.arg(target_kinds)::text[]) = 0 OR c.target_kind = ANY(sqlc.arg(target_kinds)::text[]))
  AND (sqlc.arg(store_id)::bigint = 0 OR c.subject_store_id = sqlc.arg(store_id)::bigint)
  AND (sqlc.arg(buyer_id)::bigint = 0 OR c.subject_buyer_id = sqlc.arg(buyer_id)::bigint)
  AND (NOT sqlc.arg(awaiting_seller)::bool OR EXISTS (
        SELECT 1 FROM moderation.case_inquiries i WHERE i.case_id = c.id AND i.reply_received_at IS NULL AND i.withdrawn_at IS NULL))
  AND (cardinality(sqlc.arg(severities)::text[]) = 0 OR c.severity = ANY(sqlc.arg(severities)::text[]))
  AND (cardinality(sqlc.arg(categories)::text[]) = 0 OR EXISTS (
        SELECT 1 FROM moderation.reports r JOIN moderation.report_submissions s ON s.report_id = r.id
        WHERE r.case_id = c.id AND s.category = ANY(sqlc.arg(categories)::text[])))
  AND (c.due_at, c.id) > (sqlc.arg(after_at)::timestamptz, sqlc.arg(after_id)::uuid)
ORDER BY c.due_at, c.id
LIMIT sqlc.arg(max_rows)::int;

-- name: CaseFlags :many
SELECT c.id,
       EXISTS (SELECT 1 FROM moderation.case_inquiries i
               WHERE i.case_id = c.id AND i.reply_received_at IS NULL AND i.withdrawn_at IS NULL) AS awaiting_seller,
       EXISTS (SELECT 1 FROM seller.pub_store_standings() s
               WHERE s.store_id = c.subject_store_id AND s.pii_purged_at IS NOT NULL) AS store_purged
FROM moderation.cases c
WHERE c.id = ANY(sqlc.arg(case_ids)::uuid[]);

-- name: LockCaseByID :one
SELECT * FROM moderation.cases WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: SetCaseClock :one
UPDATE moderation.cases
SET version = version + 1, severity = sqlc.arg(severity), severity_set_at = sqlc.narg(severity_set_at),
    due_at = sqlc.arg(due_at), paused_at = sqlc.narg(paused_at)
WHERE id = sqlc.arg(id) AND closed_at IS NULL
RETURNING *;

-- name: CaseHasSubmissionOfCategory :one
SELECT EXISTS (
    SELECT 1 FROM moderation.report_submissions s
    JOIN moderation.reports r ON r.id = s.report_id
    WHERE r.case_id = sqlc.arg(case_id) AND s.category = sqlc.arg(category)
);

-- name: CaseOfReport :one
SELECT case_id FROM moderation.reports WHERE id = sqlc.arg(id);

-- name: LockReportMark :one
SELECT r.mark, r.reporter_buyer_id, r.reporter_store_id,
       (SELECT max(s.seq) FROM moderation.report_submissions s WHERE s.report_id = r.id)::smallint AS latest_seq
FROM moderation.reports r
WHERE r.id = sqlc.arg(id)
FOR UPDATE OF r;

-- name: SetReportMark :exec
UPDATE moderation.reports
SET mark = sqlc.narg(mark), marked_at = sqlc.narg(marked_at), marked_by_admin_id = sqlc.narg(admin_id)
WHERE id = sqlc.arg(id);

-- name: ClearReportMarkOfKind :exec
UPDATE moderation.reports
SET mark = NULL, marked_at = NULL, marked_by_admin_id = NULL
WHERE id = sqlc.arg(id) AND mark = sqlc.arg(mark)::text;

-- name: EvidenceOfReports :many
SELECT report_id, submission_seq, position, cleared_at
FROM moderation.submission_evidence
WHERE report_id = ANY(sqlc.arg(report_ids)::uuid[])
ORDER BY report_id, submission_seq, position;

-- name: SubmissionEvidenceAt :one
SELECT asset_id, object_key
FROM moderation.submission_evidence
WHERE report_id = sqlc.arg(report_id) AND submission_seq = sqlc.arg(submission_seq) AND position = sqlc.arg(position) AND cleared_at IS NULL;

-- name: OpenReportCountsOfPosts :many
SELECT c.content_id AS post_id, count(*)::bigint AS reports
FROM moderation.reports r
JOIN moderation.cases c ON c.id = r.case_id
WHERE c.target_kind = 'POST' AND c.closed_at IS NULL AND c.content_id = ANY(sqlc.arg(post_ids)::uuid[])
GROUP BY c.content_id;

-- name: ReportCountsOfCases :many
SELECT case_id, count(*)::bigint AS reports
FROM moderation.reports
WHERE case_id = ANY(sqlc.arg(case_ids)::uuid[])
GROUP BY case_id;

-- name: ListErasableBuyersWithReporterData :many
SELECT eb.buyer_id FROM buyer.pub_erasable_buyers() AS eb
WHERE eb.buyer_id > sqlc.arg(after_id)::bigint
  AND (
    EXISTS (SELECT 1 FROM moderation.report_requests q WHERE q.reporter_buyer_id = eb.buyer_id)
    OR EXISTS (SELECT 1 FROM moderation.reporter_daily_counts c WHERE c.reporter_buyer_id = eb.buyer_id)
  )
ORDER BY eb.buyer_id
LIMIT sqlc.arg(max_rows)::int;

-- name: ReportOfReporter :one
SELECT sqlc.embed(r), c.target_kind, c.content_id, c.subject_buyer_id, c.subject_store_id, c.decision, c.decision_note, c.closed_at
FROM moderation.reports r
JOIN moderation.cases c ON c.id = r.case_id
WHERE r.id = sqlc.arg(id) AND r.reporter_buyer_id = sqlc.arg(reporter_buyer_id);

-- name: AttachmentCountsOfReport :many
SELECT submission_seq, count(*)::int AS files FROM moderation.submission_evidence WHERE report_id = sqlc.arg(report_id) GROUP BY submission_seq;

-- name: SubmissionSummariesOfCases :many
SELECT r.case_id, array_agg(DISTINCT s.category ORDER BY s.category)::text[] AS categories,
       count(*) FILTER (WHERE s.seq > 0)::bigint AS supplements
FROM moderation.report_submissions s
JOIN moderation.reports r ON r.id = s.report_id
WHERE r.case_id = ANY(sqlc.arg(case_ids)::uuid[])
GROUP BY r.case_id;

-- name: ListReportEntries :many
SELECT r.id, r.case_id, r.created_at, r.mark, c.target_kind, c.content_id, c.subject_buyer_id, c.subject_store_id, c.decision
FROM moderation.reports r
JOIN moderation.cases c ON c.id = r.case_id
WHERE (sqlc.arg(state)::text = ''
    OR (sqlc.arg(state)::text = 'OPEN' AND c.closed_at IS NULL)
    OR (sqlc.arg(state)::text = 'CLOSED' AND c.closed_at IS NOT NULL))
  AND (cardinality(sqlc.arg(target_kinds)::text[]) = 0 OR c.target_kind = ANY(sqlc.arg(target_kinds)::text[]))
  AND (cardinality(sqlc.arg(marks)::text[]) = 0 OR r.mark = ANY(sqlc.arg(marks)::text[]))
  AND (cardinality(sqlc.arg(categories)::text[]) = 0 OR EXISTS (
        SELECT 1 FROM moderation.report_submissions s WHERE s.report_id = r.id AND s.category = ANY(sqlc.arg(categories)::text[])))
  AND (r.created_at, r.id) < (sqlc.arg(after_at)::timestamptz, sqlc.arg(after_id)::uuid)
ORDER BY r.created_at DESC, r.id DESC
LIMIT sqlc.arg(max_rows)::int;
