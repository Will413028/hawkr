CREATE OR REPLACE FUNCTION moderation.review_measure_appeal(at TIMESTAMPTZ) RETURNS SETOF moderation.pub_review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT 'MEASURE_APPEAL'::text, q.id::text, NULL::uuid, v.case_id, NULL::uuid, NULL::uuid, NULL::smallint, NULL::bigint, q.measure_id, q.id, NULL::uuid, m.store_id, q.submitted_at, q.submitted_at + INTERVAL '168 hours'
    FROM moderation.measure_requests q
    LEFT JOIN moderation.measures m ON m.id = q.measure_id
    LEFT JOIN moderation.violations v ON v.id = q.hide_violation_id
    WHERE q.state = 'PENDING' AND q.kind = 'APPEAL';
END;
