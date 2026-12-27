DELETE FROM "moderation"."report_requests" WHERE "report_id" IN (SELECT r."id" FROM "moderation"."reports" r JOIN "moderation"."cases" c ON c."id" = r."case_id" WHERE c."decision" = 'VIOLATION');
DELETE FROM "moderation"."finding_moderation_reports" WHERE "report_id" IN (SELECT r."id" FROM "moderation"."reports" r JOIN "moderation"."cases" c ON c."id" = r."case_id" WHERE c."decision" = 'VIOLATION');
UPDATE "moderation"."violations" SET "case_id" = NULL WHERE "case_id" IN (SELECT "id" FROM "moderation"."cases" WHERE "decision" = 'VIOLATION');
DELETE FROM "moderation"."reports" WHERE "case_id" IN (SELECT "id" FROM "moderation"."cases" WHERE "decision" = 'VIOLATION');
DELETE FROM "moderation"."cases" WHERE "decision" = 'VIOLATION';
ALTER TABLE "moderation"."cases" DROP CONSTRAINT "cases_action_target_check", DROP CONSTRAINT "cases_decision_action_check", DROP CONSTRAINT "cases_decision_category_check", DROP CONSTRAINT "cases_decision_shape_check", DROP CONSTRAINT "cases_measure_check", DROP CONSTRAINT "cases_reverse_reason_check", DROP CONSTRAINT "cases_reversed_by_check", DROP CONSTRAINT "cases_reversed_hide_check", DROP CONSTRAINT "cases_reversed_together_check", ADD CONSTRAINT "cases_decision_note_check" CHECK ((decision_note IS NULL) OR ((decision IS NOT NULL) AND (char_length(decision_note) >= 1) AND (char_length(decision_note) <= 2000) AND (decision_note !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'::text))), DROP COLUMN "decision_category", DROP COLUMN "decision_action", DROP COLUMN "measure_id", DROP COLUMN "reversed_at", DROP COLUMN "reversed_by_admin_id", DROP COLUMN "reverse_reason", ADD COLUMN "decision_note" text NULL;
CREATE INDEX "violations_case" ON "moderation"."violations" ("case_id") WHERE (case_id IS NOT NULL);
CREATE TABLE "moderation"."case_measures" (
  "case_id" uuid NOT NULL,
  "measure_id" uuid NOT NULL,
  "relation" text NOT NULL,
  "linked_by_admin_id" bigint NOT NULL,
  "linked_at" timestamptz NOT NULL,
  PRIMARY KEY ("case_id", "measure_id"),
  CONSTRAINT "case_measures_case_id_fkey" FOREIGN KEY ("case_id") REFERENCES "moderation"."cases" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "case_measures_measure_id_fkey" FOREIGN KEY ("measure_id") REFERENCES "moderation"."measures" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "case_measures_admin_check" CHECK (linked_by_admin_id > 0),
  CONSTRAINT "case_measures_relation_check" CHECK (relation = ANY (ARRAY['CREATED'::text, 'REUSED'::text, 'LINKED'::text]))
);
CREATE INDEX "case_measures_measure" ON "moderation"."case_measures" ("measure_id");
CREATE UNIQUE INDEX "case_measures_one_creator" ON "moderation"."case_measures" ("measure_id") WHERE (relation = 'CREATED'::text);
ALTER TABLE "moderation"."violations" ADD CONSTRAINT "violations_revoke_note_check" CHECK ((revoke_note IS NULL) OR ((status = 'REVOKED'::text) AND ((char_length(revoke_note) >= 1) AND (char_length(revoke_note) <= 500)) AND (revoke_note !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'::text))), ADD COLUMN "revoke_note" text NULL;
