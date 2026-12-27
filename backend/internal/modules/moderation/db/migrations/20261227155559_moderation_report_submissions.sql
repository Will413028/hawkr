DELETE FROM "moderation"."case_measures";
DELETE FROM "moderation"."report_requests";
DELETE FROM "moderation"."finding_moderation_reports";
UPDATE "moderation"."violations" SET "case_id" = NULL WHERE "case_id" IS NOT NULL;
DELETE FROM "moderation"."reports";
DELETE FROM "moderation"."cases";
DROP INDEX "moderation"."cases_one_open_buyer";
ALTER TABLE "moderation"."cases" DROP CONSTRAINT "cases_target_check", ADD CONSTRAINT "cases_target_check" CHECK (((target_kind = 'BUYER'::text) AND (content_id IS NULL) AND (subject_buyer_id IS NOT NULL)) OR ((target_kind = 'REVIEW'::text) AND (content_id IS NOT NULL) AND (subject_buyer_id IS NOT NULL)) OR ((target_kind = 'REVIEW_REPLY'::text) AND (content_id IS NOT NULL) AND (subject_store_id IS NOT NULL)) OR ((target_kind = ANY (ARRAY['POST'::text, 'COMMENT'::text, 'FORUM_ENTRY'::text, 'CHAT_MESSAGE'::text])) AND (content_id IS NOT NULL))), ADD CONSTRAINT "cases_paused_check" CHECK ((paused_at IS NULL) OR ((closed_at IS NULL) AND (subject_store_id IS NOT NULL))), ADD CONSTRAINT "cases_severity_check" CHECK (severity = ANY (ARRAY['LOW'::text, 'MEDIUM'::text, 'HIGH'::text, 'CRITICAL'::text])), ADD CONSTRAINT "cases_subject_check" CHECK ((num_nonnulls(subject_buyer_id, subject_store_id) = 1) AND (subject_buyer_id > 0) AND (subject_store_id > 0)), DROP COLUMN "buyer_id", ADD COLUMN "subject_buyer_id" bigint NULL, ADD COLUMN "subject_store_id" bigint NULL, ADD COLUMN "severity" text NOT NULL, ADD COLUMN "severity_set_at" timestamptz NULL, ADD COLUMN "due_at" timestamptz NOT NULL, ADD COLUMN "paused_at" timestamptz NULL;
CREATE UNIQUE INDEX "cases_one_open_buyer" ON "moderation"."cases" ("subject_buyer_id") WHERE ((closed_at IS NULL) AND (target_kind = 'BUYER'::text));
CREATE INDEX "cases_due" ON "moderation"."cases" ("due_at", "id") WHERE ((closed_at IS NULL) AND (paused_at IS NULL));
CREATE INDEX "cases_subject_buyer" ON "moderation"."cases" ("subject_buyer_id", "opened_at" DESC, "id" DESC) WHERE (subject_buyer_id IS NOT NULL);
CREATE INDEX "cases_subject_store" ON "moderation"."cases" ("subject_store_id", "opened_at" DESC, "id" DESC) WHERE (subject_store_id IS NOT NULL);
ALTER TABLE "moderation"."reports" DROP CONSTRAINT "reports_category_check", DROP CONSTRAINT "reports_description_check", DROP CONSTRAINT "reports_evidence_owner_kind_check", DROP COLUMN "category", DROP COLUMN "description", DROP COLUMN "evidence_owner_kind", DROP COLUMN "evidence_snapshot_id";
CREATE TABLE "moderation"."report_submissions" (
  "report_id" uuid NOT NULL,
  "seq" smallint NOT NULL,
  "category" text NOT NULL,
  "description" text NULL,
  "order_no" text NULL,
  "evidence_owner_kind" text NULL,
  "evidence_snapshot_id" uuid NULL,
  "created_at" timestamptz NOT NULL,
  "cleared_at" timestamptz NULL,
  PRIMARY KEY ("report_id", "seq"),
  CONSTRAINT "report_submissions_report_id_fkey" FOREIGN KEY ("report_id") REFERENCES "moderation"."reports" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "report_submissions_category_check" CHECK (category = ANY (ARRAY['FOOD_SAFETY'::text, 'PROHIBITED_GOODS'::text, 'UNLICENSED_SALE'::text, 'MISLEADING_INFO'::text, 'FAKE_CERTIFICATION'::text, 'COUNTERFEIT'::text, 'IP_INFRINGEMENT'::text, 'FRAUD'::text, 'OFF_PLATFORM_TRADE'::text, 'PRIVACY'::text, 'IMPERSONATION'::text, 'SPAM'::text, 'HARASSMENT'::text, 'HATE'::text, 'SEXUAL_CONTENT'::text, 'OTHER'::text])),
  CONSTRAINT "report_submissions_cleared_check" CHECK ((cleared_at IS NULL) OR ((description IS NULL) AND (order_no IS NULL))),
  CONSTRAINT "report_submissions_description_check" CHECK ((description IS NULL) OR ((char_length(description) >= 1) AND (char_length(description) <= 2000) AND (description !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'::text))),
  CONSTRAINT "report_submissions_evidence_check" CHECK ((evidence_owner_kind IS NULL) = (evidence_snapshot_id IS NULL)),
  CONSTRAINT "report_submissions_evidence_owner_kind_check" CHECK (evidence_owner_kind = ANY (ARRAY['SOCIAL'::text, 'IM'::text, 'REVIEW'::text, 'BUYER'::text, 'CATALOG'::text, 'SELLER'::text])),
  CONSTRAINT "report_submissions_first_evidence_check" CHECK ((seq > 0) OR (evidence_snapshot_id IS NOT NULL)),
  CONSTRAINT "report_submissions_order_no_check" CHECK ((order_no IS NULL) OR ((char_length(order_no) >= 1) AND (char_length(order_no) <= 64) AND (order_no !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'::text))),
  CONSTRAINT "report_submissions_seq_check" CHECK ((seq >= 0) AND (seq <= 10))
);
CREATE INDEX "report_submissions_evidence" ON "moderation"."report_submissions" ("evidence_owner_kind", "evidence_snapshot_id");
CREATE INDEX "report_submissions_uncleared" ON "moderation"."report_submissions" ("report_id") WHERE (cleared_at IS NULL);
ALTER TABLE "moderation"."report_requests" DROP CONSTRAINT "report_requests_report_id_fkey", ADD COLUMN "submission_seq" smallint NOT NULL, ADD CONSTRAINT "report_requests_submission_fkey" FOREIGN KEY ("report_id", "submission_seq") REFERENCES "moderation"."report_submissions" ("report_id", "seq") ON UPDATE NO ACTION ON DELETE NO ACTION;
