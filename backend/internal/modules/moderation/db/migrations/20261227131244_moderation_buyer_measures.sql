DELETE FROM "moderation"."report_requests" WHERE "report_id" IN (SELECT r."id" FROM "moderation"."reports" r JOIN "moderation"."cases" c ON c."id" = r."case_id" WHERE c."decision_action" IN ('WARN', 'BAN'));
DELETE FROM "moderation"."reports" WHERE "case_id" IN (SELECT "id" FROM "moderation"."cases" WHERE "decision_action" IN ('WARN', 'BAN'));
DELETE FROM "moderation"."cases" WHERE "decision_action" IN ('WARN', 'BAN');
ALTER TABLE "moderation"."cases" DROP CONSTRAINT "cases_measure_check", ADD CONSTRAINT "cases_measure_check" CHECK (COALESCE((decision_action = ANY (ARRAY['WARN'::text, 'BAN'::text, 'TAKEDOWN'::text])), false) = (measure_id IS NOT NULL));
ALTER TABLE "moderation"."measures" ADD CONSTRAINT "measures_end_notified_check" CHECK ((end_notified_at IS NULL) OR ((buyer_id IS NOT NULL) AND (kind = ANY (ARRAY['BUYER_RESTRICTION'::text, 'ACCOUNT_SUSPENSION'::text])))), ADD COLUMN "end_notified_at" timestamptz NULL;
ALTER TABLE "moderation"."measures" RENAME CONSTRAINT "measures_statement_to_seller_not_null" TO "measures_statement_not_null";
ALTER TABLE "moderation"."measure_revisions" RENAME CONSTRAINT "measure_revisions_statement_to_seller_not_null" TO "measure_revisions_statement_not_null";
