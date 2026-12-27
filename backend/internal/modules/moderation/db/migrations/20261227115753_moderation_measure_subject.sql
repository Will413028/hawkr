ALTER TABLE "moderation"."measure_revisions" RENAME COLUMN "statement_to_seller" TO "statement";
ALTER TABLE "moderation"."measures" RENAME COLUMN "statement_to_seller" TO "statement";
ALTER TABLE "moderation"."measure_revisions" DROP CONSTRAINT "measure_revisions_statement_check", ADD CONSTRAINT "measure_revisions_statement_check" CHECK ((char_length(statement) >= 1) AND (char_length(statement) <= 2000) AND (statement !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'::text)), DROP CONSTRAINT "measure_revisions_system_cause_check", ADD CONSTRAINT "measure_revisions_system_cause_check" CHECK (system_cause = ANY (ARRAY['STORE_CLOSED'::text, 'CONTENT_MATCH'::text, 'ACCOUNT_DELETED'::text]));
ALTER TABLE "moderation"."measures" DROP CONSTRAINT "measures_kind_check", ADD CONSTRAINT "measures_kind_check" CHECK (kind = ANY (ARRAY['WARNING'::text, 'SUSPENSION'::text, 'TERMINATION'::text, 'CONTENT_TAKEDOWN'::text, 'BUYER_RESTRICTION'::text, 'ACCOUNT_SUSPENSION'::text])), DROP CONSTRAINT "measures_statement_check", ADD CONSTRAINT "measures_statement_check" CHECK ((char_length(statement) >= 1) AND (char_length(statement) <= 2000) AND (statement !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'::text)), ADD CONSTRAINT "measures_subject_check" CHECK ((num_nonnulls(store_id, buyer_id) = 1) AND (((store_id IS NOT NULL) AND (kind = ANY (ARRAY['WARNING'::text, 'SUSPENSION'::text, 'TERMINATION'::text, 'CONTENT_TAKEDOWN'::text]))) OR ((buyer_id IS NOT NULL) AND (kind = ANY (ARRAY['WARNING'::text, 'BUYER_RESTRICTION'::text, 'ACCOUNT_SUSPENSION'::text])) AND (basis = 'VIOLATION'::text) AND (NOT cancel_unshipped_orders) AND (num_nonnulls(termination_ground, risk_ground, review_by, derived_from_measure_id, derivation, system_cause, source_case_id, revoked_cascade_from_measure_id) = 0)))), ALTER COLUMN "store_id" DROP NOT NULL, ADD COLUMN "buyer_id" bigint NULL;
CREATE INDEX "measures_buyer" ON "moderation"."measures" ("buyer_id", "created_at" DESC, "id" DESC);
DROP INDEX "moderation"."violations_escalation";
ALTER TABLE "moderation"."violations" ADD CONSTRAINT "violations_buyer_check" CHECK ((buyer_id IS NULL) OR (num_nonnulls(escalated_from, revoked_cascade_from_measure_id) = 0)), ADD CONSTRAINT "violations_hide_check" CHECK (((hide_owner_kind IS NULL) = (hide_id IS NULL)) AND (hide_owner_kind = ANY (ARRAY['SOCIAL'::text, 'REVIEW'::text, 'IM'::text])) AND ((hide_id IS NULL) OR (buyer_id IS NOT NULL))), ADD CONSTRAINT "violations_origin_check" CHECK (num_nonnulls(origin_measure_id, hide_id) = 1), ADD CONSTRAINT "violations_subject_check" CHECK (num_nonnulls(store_id, buyer_id) = 1), ALTER COLUMN "store_id" DROP NOT NULL, ALTER COLUMN "origin_measure_id" DROP NOT NULL, ADD COLUMN "buyer_id" bigint NULL, ADD COLUMN "case_id" uuid NULL, ADD COLUMN "hide_owner_kind" text NULL, ADD COLUMN "hide_id" uuid NULL, ADD CONSTRAINT "violations_hide_key" UNIQUE ("hide_owner_kind", "hide_id"), ADD CONSTRAINT "violations_case_id_fkey" FOREIGN KEY ("case_id") REFERENCES "moderation"."cases" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
CREATE INDEX "violations_escalation" ON "moderation"."violations" ("account_id", "created_at") WHERE ((store_id IS NOT NULL) AND (status = 'ENFORCED'::text) AND (COALESCE(escalated_from, severity) = 'MEDIUM'::text));
CREATE OR REPLACE FUNCTION moderation.review_measure_appeal(at TIMESTAMPTZ) RETURNS SETOF moderation.pub_review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT 'MEASURE_APPEAL'::text, q.id::text, NULL::uuid, NULL::uuid, NULL::uuid, NULL::uuid, NULL::smallint, NULL::bigint, q.measure_id, q.id, NULL::uuid, m.store_id, q.submitted_at, q.submitted_at + INTERVAL '168 hours'
    FROM moderation.measure_requests q
    JOIN moderation.measures m ON m.id = q.measure_id
    WHERE q.state = 'PENDING' AND q.kind = 'APPEAL' AND m.store_id IS NOT NULL;
END;
CREATE OR REPLACE FUNCTION moderation.pub_measure_parties() RETURNS SETOF moderation.pub_measure_party
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT m.id, m.account_id, m.created_at
    FROM moderation.measures m
    WHERE m.store_id IS NOT NULL;
END;
