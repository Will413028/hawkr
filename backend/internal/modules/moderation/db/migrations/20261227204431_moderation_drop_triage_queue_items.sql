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
    SELECT * FROM moderation.review_measure_lift_request(at)
    UNION ALL
    SELECT * FROM moderation.review_measure_review(at)
    UNION ALL
    SELECT * FROM moderation.review_content_match(at);
END;

DROP FUNCTION moderation.review_report_triage(TIMESTAMPTZ);

DROP FUNCTION moderation.review_case_decision(TIMESTAMPTZ);
