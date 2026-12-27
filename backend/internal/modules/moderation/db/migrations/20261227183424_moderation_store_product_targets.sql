ALTER TABLE "moderation"."cases" DROP CONSTRAINT "cases_target_check", ADD CONSTRAINT "cases_target_check" CHECK (((target_kind = 'BUYER'::text) AND (content_id IS NULL) AND (subject_buyer_id IS NOT NULL)) OR ((target_kind = 'REVIEW'::text) AND (content_id IS NOT NULL) AND (subject_buyer_id IS NOT NULL)) OR ((target_kind = 'REVIEW_REPLY'::text) AND (content_id IS NOT NULL) AND (subject_store_id IS NOT NULL)) OR ((target_kind = 'PRODUCT'::text) AND (content_id IS NOT NULL) AND (subject_store_id IS NOT NULL)) OR ((target_kind = 'STORE'::text) AND (content_id IS NULL) AND (subject_store_id IS NOT NULL)) OR ((target_kind = ANY (ARRAY['POST'::text, 'COMMENT'::text, 'FORUM_ENTRY'::text, 'CHAT_MESSAGE'::text])) AND (content_id IS NOT NULL))), DROP CONSTRAINT "cases_target_kind_check", ADD CONSTRAINT "cases_target_kind_check" CHECK (target_kind = ANY (ARRAY['POST'::text, 'COMMENT'::text, 'FORUM_ENTRY'::text, 'BUYER'::text, 'REVIEW'::text, 'CHAT_MESSAGE'::text, 'REVIEW_REPLY'::text, 'PRODUCT'::text, 'STORE'::text]));
CREATE UNIQUE INDEX "cases_one_open_store" ON "moderation"."cases" ("subject_store_id") WHERE ((closed_at IS NULL) AND (target_kind = 'STORE'::text));
CREATE TABLE "moderation"."submission_evidence" (
  "report_id" uuid NOT NULL,
  "submission_seq" smallint NOT NULL,
  "position" smallint NOT NULL,
  "asset_id" uuid NULL,
  "object_key" text NULL,
  "cleared_at" timestamptz NULL,
  PRIMARY KEY ("report_id", "submission_seq", "position"),
  CONSTRAINT "submission_evidence_submission_fk" FOREIGN KEY ("report_id", "submission_seq") REFERENCES "moderation"."report_submissions" ("report_id", "seq") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "submission_evidence_file_check" CHECK (((cleared_at IS NULL) AND (asset_id IS NOT NULL) AND (object_key IS NOT NULL) AND (object_key <> ''::text)) OR ((cleared_at IS NOT NULL) AND (asset_id IS NULL) AND (object_key IS NULL))),
  CONSTRAINT "submission_evidence_position_check" CHECK (("position" >= 0) AND ("position" <= 4))
);
