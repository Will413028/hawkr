ALTER TABLE "moderation"."measures" DROP CONSTRAINT "measures_subject_check", ADD CONSTRAINT "measures_subject_check" CHECK ((num_nonnulls(store_id, buyer_id) = 1) AND (((store_id IS NOT NULL) AND (kind = ANY (ARRAY['WARNING'::text, 'SUSPENSION'::text, 'TERMINATION'::text, 'CONTENT_TAKEDOWN'::text]))) OR ((buyer_id IS NOT NULL) AND (kind = ANY (ARRAY['WARNING'::text, 'BUYER_RESTRICTION'::text, 'ACCOUNT_SUSPENSION'::text])) AND (basis = 'VIOLATION'::text) AND (NOT cancel_unshipped_orders) AND (num_nonnulls(termination_ground, risk_ground, review_by, derived_from_measure_id, derivation, system_cause, revoked_cascade_from_measure_id) = 0)))), DROP COLUMN "source_case_id";
DROP TABLE "moderation"."finding_moderation_reports";
DROP TABLE "moderation"."report_evidence";
DROP TABLE "moderation"."report_supplements";
DROP TABLE "moderation"."report_case_moves";
DROP TABLE "moderation"."finding_reports";
DROP TABLE "moderation"."store_reports";
DROP TABLE "moderation"."store_cases";
