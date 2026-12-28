DROP FUNCTION moderation.pub_measure_parties();
DROP TYPE moderation.pub_measure_party;
DROP FUNCTION moderation.pub_linked_reviews();
DROP TYPE moderation.pub_linked_review;

CREATE TYPE moderation.pub_pending_linked_account AS (measure_id UUID, account_id BIGINT, start_at TIMESTAMPTZ, due_at TIMESTAMPTZ);

CREATE FUNCTION moderation.pub_pending_linked_accounts(source_measure_id UUID, hit_account_id BIGINT, hit_restricted BOOLEAN, hit_first_at TIMESTAMPTZ)
RETURNS SETOF moderation.pub_pending_linked_account
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT m.id, hit_account_id, hit_first_at, hit_first_at + INTERVAL '168 hours'
    FROM moderation.measures m
    WHERE m.id = source_measure_id AND m.store_id IS NOT NULL AND hit_account_id <> m.account_id AND NOT hit_restricted AND hit_first_at > m.created_at
      AND NOT EXISTS (SELECT 1 FROM moderation.measure_linked_reviews r WHERE r.measure_id = m.id AND r.account_id = hit_account_id);
END;
CREATE OR REPLACE FUNCTION moderation.review_measure_appeal(at TIMESTAMPTZ) RETURNS SETOF moderation.pub_review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT 'MEASURE_APPEAL'::text, q.id::text, NULL::uuid, NULL::uuid, NULL::uuid, NULL::uuid, NULL::smallint, NULL::bigint, q.measure_id, q.id, NULL::uuid, m.store_id, q.submitted_at, q.submitted_at + INTERVAL '168 hours'
    FROM moderation.measure_requests q
    JOIN moderation.measures m ON m.id = q.measure_id
    WHERE q.state = 'PENDING' AND q.kind = 'APPEAL';
END;
CREATE FUNCTION moderation.review_hide_appeal(at TIMESTAMPTZ) RETURNS SETOF moderation.pub_review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT 'HIDE_APPEAL'::text, q.id::text, NULL::uuid, v.case_id, NULL::uuid, NULL::uuid, NULL::smallint, NULL::bigint, NULL::uuid, q.id, NULL::uuid, NULL::bigint, q.submitted_at, q.submitted_at + INTERVAL '168 hours'
    FROM moderation.measure_requests q
    JOIN moderation.violations v ON v.id = q.hide_violation_id
    WHERE q.state = 'PENDING' AND q.kind = 'APPEAL';
END;
CREATE OR REPLACE FUNCTION moderation.pub_review_items(at TIMESTAMPTZ) RETURNS SETOF moderation.pub_review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT * FROM moderation.review_moderation_case(at)
    UNION ALL
    SELECT * FROM moderation.review_case_inquiry_overdue(at)
    UNION ALL
    SELECT * FROM moderation.review_authority_order(at)
    UNION ALL
    SELECT * FROM moderation.review_authority_target_notice(at)
    UNION ALL
    SELECT * FROM moderation.review_measure_appeal(at)
    UNION ALL
    SELECT * FROM moderation.review_hide_appeal(at)
    UNION ALL
    SELECT * FROM moderation.review_measure_lift_request(at)
    UNION ALL
    SELECT * FROM moderation.review_measure_review(at)
    UNION ALL
    SELECT * FROM moderation.review_content_match(at);
END;