DROP FUNCTION seller.pub_review_items(timestamptz);
DROP FUNCTION seller.review_content_match(timestamptz);
DROP FUNCTION seller.review_shared_bank_account(timestamptz);
DROP FUNCTION seller.review_measure_review(timestamptz);
DROP FUNCTION seller.review_measure_lift_request(timestamptz);
DROP FUNCTION seller.review_measure_appeal(timestamptz);
DROP FUNCTION seller.review_authority_target_notice(timestamptz);
DROP FUNCTION seller.review_authority_order(timestamptz);
DROP FUNCTION seller.review_case_inquiry_overdue(timestamptz);
DROP FUNCTION seller.review_case_decision(timestamptz);
DROP FUNCTION seller.review_report_triage(timestamptz);
DROP FUNCTION seller.active_measures(timestamptz);
DROP TYPE seller.active_measure;

CREATE FUNCTION seller.pub_review_items(at TIMESTAMPTZ) RETURNS SETOF seller.pub_review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT * FROM seller.review_kyc_application(at);
END;
