DROP FUNCTION moderation.pub_review_items(timestamptz);
DROP FUNCTION moderation.review_moderation_case(timestamptz);
DROP TYPE moderation.pub_review_item;


CREATE TYPE moderation.pub_review_item AS (
    kind TEXT,
    item_id TEXT,
    report_id UUID,
    case_id UUID,
    inquiry_id UUID,
    authority_order_id UUID,
    target_position SMALLINT,
    account_id BIGINT,
    measure_id UUID,
    request_id UUID,
    match_review_id UUID,
    store_id BIGINT,
    start_at TIMESTAMPTZ,
    due_at TIMESTAMPTZ
);

CREATE FUNCTION moderation.review_moderation_case(at TIMESTAMPTZ) RETURNS SETOF moderation.pub_review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT 'MODERATION_CASE'::text, c.id::text, NULL::uuid, c.id, NULL::uuid, NULL::uuid, NULL::smallint, NULL::bigint,
           NULL::uuid, NULL::uuid, NULL::uuid, NULL::bigint,
           c.opened_at + INTERVAL '72 hours' - INTERVAL '24 hours', c.opened_at + INTERVAL '72 hours'
    FROM moderation.cases c
    WHERE c.closed_at IS NULL;
END;

CREATE TYPE moderation.active_measure AS (id UUID, account_id BIGINT);

CREATE FUNCTION moderation.active_measures(at TIMESTAMPTZ) RETURNS SETOF moderation.active_measure
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT m.id, m.account_id
    FROM moderation.measures m
    WHERE m.status = 'ENFORCED' AND m.kind IN ('SUSPENSION', 'TERMINATION') AND m.starts_at <= at AND (m.ends_at IS NULL OR m.ends_at > at);
END;

CREATE FUNCTION moderation.review_report_triage(at TIMESTAMPTZ) RETURNS SETOF moderation.pub_review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT 'REPORT_TRIAGE'::text, r.id::text, r.id, NULL::uuid, NULL::uuid, NULL::uuid, NULL::smallint, NULL::bigint, NULL::uuid, NULL::uuid, NULL::uuid, r.store_id, r.created_at, r.created_at + CASE WHEN r.category = 'FOOD_SAFETY' THEN INTERVAL '4 hours' ELSE INTERVAL '72 hours' END
    FROM moderation.store_reports r
    JOIN seller.pub_store_standings() s ON s.store_id = r.store_id
    WHERE r.case_id IS NULL AND r.outcome IS NULL;
END;

CREATE FUNCTION moderation.review_case_decision(at TIMESTAMPTZ) RETURNS SETOF moderation.pub_review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT 'CASE_DECISION'::text, c.id::text, NULL::uuid, c.id, NULL::uuid, NULL::uuid, NULL::smallint, NULL::bigint, NULL::uuid, NULL::uuid, NULL::uuid, c.store_id, k.start_at, k.start_at + CASE c.severity
               WHEN 'CRITICAL' THEN INTERVAL '24 hours'
               WHEN 'HIGH' THEN INTERVAL '72 hours'
               WHEN 'MEDIUM' THEN INTERVAL '168 hours'
               WHEN 'LOW' THEN INTERVAL '336 hours'
           END
    FROM moderation.store_cases c
    JOIN seller.pub_store_standings() s ON s.store_id = c.store_id
    CROSS JOIN LATERAL (
        SELECT greatest(c.opened_at, max(i.reply_received_at), max(i.withdrawn_at) FILTER (WHERE i.withdraw_cause = 'ADMIN')) AS start_at
        FROM moderation.case_inquiries i
        WHERE i.case_id = c.id
    ) k
    WHERE c.closed_at IS NULL
      AND NOT EXISTS (SELECT 1 FROM moderation.case_inquiries o WHERE o.case_id = c.id AND o.reply_received_at IS NULL AND o.withdrawn_at IS NULL);
END;

CREATE FUNCTION moderation.review_case_inquiry_overdue(at TIMESTAMPTZ) RETURNS SETOF moderation.pub_review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT 'CASE_INQUIRY_OVERDUE'::text, i.id::text, NULL::uuid, i.case_id, i.id, NULL::uuid, NULL::smallint, NULL::bigint, NULL::uuid, NULL::uuid, NULL::uuid, i.store_id, i.due_at, i.due_at + INTERVAL '24 hours'
    FROM moderation.case_inquiries i
    JOIN seller.pub_store_standings() s ON s.store_id = i.store_id
    WHERE i.reply_received_at IS NULL AND i.withdrawn_at IS NULL AND i.due_at <= at;
END;

CREATE FUNCTION moderation.review_authority_order(at TIMESTAMPTZ) RETURNS SETOF moderation.pub_review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT 'AUTHORITY_ORDER'::text, o.id::text, NULL::uuid, NULL::uuid, NULL::uuid, o.id, NULL::smallint, NULL::bigint, NULL::uuid, NULL::uuid, NULL::uuid, NULL::bigint, o.received_at, o.due_at
    FROM moderation.authority_orders o
    WHERE o.completed_at IS NULL AND o.revoked_at IS NULL;
END;

CREATE FUNCTION moderation.review_authority_target_notice(at TIMESTAMPTZ) RETURNS SETOF moderation.pub_review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT 'AUTHORITY_TARGET_NOTICE'::text, t.order_id::text || '/' || lpad(t.position::text, 5, '0'), NULL::uuid, NULL::uuid, NULL::uuid, t.order_id, t.position, t.account_id, NULL::uuid, NULL::uuid, NULL::uuid, t.store_id, t.recheck_on::timestamp AT TIME ZONE 'Asia/Taipei', (t.recheck_on::timestamp AT TIME ZONE 'Asia/Taipei') + INTERVAL '72 hours'
    FROM moderation.authority_order_targets t
    LEFT JOIN seller.pub_store_standings() s ON s.store_id = t.store_id
    WHERE t.notice = 'WITHHELD' AND t.recheck_on <= (at AT TIME ZONE 'Asia/Taipei')::date;
END;

CREATE FUNCTION moderation.review_measure_appeal(at TIMESTAMPTZ) RETURNS SETOF moderation.pub_review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT 'MEASURE_APPEAL'::text, q.id::text, NULL::uuid, NULL::uuid, NULL::uuid, NULL::uuid, NULL::smallint, NULL::bigint, q.measure_id, q.id, NULL::uuid, m.store_id, q.submitted_at, q.submitted_at + INTERVAL '168 hours'
    FROM moderation.measure_requests q
    JOIN moderation.measures m ON m.id = q.measure_id
    JOIN seller.pub_store_standings() s ON s.store_id = m.store_id
    WHERE q.state = 'PENDING' AND q.kind = 'APPEAL';
END;

CREATE FUNCTION moderation.review_measure_lift_request(at TIMESTAMPTZ) RETURNS SETOF moderation.pub_review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT 'MEASURE_LIFT_REQUEST'::text, q.id::text, NULL::uuid, NULL::uuid, NULL::uuid, NULL::uuid, NULL::smallint, NULL::bigint, q.measure_id, q.id, NULL::uuid, m.store_id, q.submitted_at, q.submitted_at + INTERVAL '168 hours'
    FROM moderation.measure_requests q
    JOIN moderation.measures m ON m.id = q.measure_id
    JOIN seller.pub_store_standings() s ON s.store_id = m.store_id
    WHERE q.state = 'PENDING' AND q.kind = 'REMEDIATION'
      AND EXISTS (SELECT 1 FROM moderation.active_measures(at) e WHERE e.id = m.id);
END;

CREATE FUNCTION moderation.review_measure_review(at TIMESTAMPTZ) RETURNS SETOF moderation.pub_review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT 'MEASURE_REVIEW'::text, m.id::text, NULL::uuid, NULL::uuid, NULL::uuid, NULL::uuid, NULL::smallint, NULL::bigint, m.id, NULL::uuid, NULL::uuid, m.store_id, m.review_by - INTERVAL '24 hours', m.review_by
    FROM moderation.measures m
    JOIN seller.pub_store_standings() s ON s.store_id = m.store_id
    WHERE m.basis = 'RISK' AND m.review_by IS NOT NULL AND m.review_by - INTERVAL '24 hours' <= at
      AND EXISTS (SELECT 1 FROM moderation.active_measures(at) e WHERE e.id = m.id);
END;

CREATE FUNCTION moderation.review_shared_bank_account(at TIMESTAMPTZ) RETURNS SETOF moderation.pub_review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT 'SHARED_BANK_ACCOUNT'::text, p.measure_id::text || '/' || p.account_id::text, NULL::uuid, NULL::uuid, NULL::uuid, NULL::uuid, NULL::smallint, p.account_id, p.measure_id, NULL::uuid, NULL::uuid, st.store_id, p.start_at, p.start_at + INTERVAL '168 hours'
    FROM (
        SELECT m.id AS measure_id, h.account_id, min(h.created_at) AS start_at
        FROM seller.pub_identity_hits(at) h
        JOIN moderation.measures m ON m.id = h.restriction_id
        WHERE h.field = 'BANK_FINGERPRINT' AND h.account_id <> m.account_id
          AND NOT h.restricted
          AND NOT EXISTS (SELECT 1 FROM moderation.measure_linked_reviews r WHERE r.measure_id = m.id AND r.account_id = h.account_id)
        GROUP BY m.id, m.created_at, h.account_id
        HAVING min(h.created_at) > m.created_at
    ) p
    CROSS JOIN LATERAL (
        SELECT s.store_id, s.store_name
        FROM seller.pub_store_standings() s
        WHERE s.account_id = p.account_id
        ORDER BY s.store_id DESC
        LIMIT 1
    ) st;
END;

CREATE FUNCTION moderation.review_content_match(at TIMESTAMPTZ) RETURNS SETOF moderation.pub_review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT 'CONTENT_MATCH'::text, r.id::text, NULL::uuid, NULL::uuid, NULL::uuid, NULL::uuid, NULL::smallint, r.account_id, r.measure_id, NULL::uuid, r.id, r.store_id, r.opened_at, r.due_at
    FROM moderation.match_reviews r
    JOIN seller.pub_store_standings() s ON s.store_id = r.store_id
    WHERE r.status = 'OPEN' AND r.opened_at <= at;
END;

CREATE FUNCTION moderation.pub_review_items(at TIMESTAMPTZ) RETURNS SETOF moderation.pub_review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT * FROM moderation.review_moderation_case(at)
    UNION ALL
    SELECT * FROM moderation.review_report_triage(at)
    UNION ALL
    SELECT * FROM moderation.review_case_decision(at)
    UNION ALL
    SELECT * FROM moderation.review_case_inquiry_overdue(at)
    UNION ALL
    SELECT * FROM moderation.review_authority_order(at)
    UNION ALL
    SELECT * FROM moderation.review_authority_target_notice(at)
    UNION ALL
    SELECT * FROM moderation.review_measure_appeal(at)
    UNION ALL
    SELECT * FROM moderation.review_measure_lift_request(at)
    UNION ALL
    SELECT * FROM moderation.review_measure_review(at)
    UNION ALL
    SELECT * FROM moderation.review_shared_bank_account(at)
    UNION ALL
    SELECT * FROM moderation.review_content_match(at);
END;
