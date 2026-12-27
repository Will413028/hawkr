DELETE FROM "moderation"."evidence_accesses" WHERE "report_id" IS NOT NULL OR "inquiry_id" IS NOT NULL;
DELETE FROM "moderation"."case_inquiry_reply_evidence";
DELETE FROM "moderation"."case_inquiries";
DELETE FROM "moderation"."governance_notes" WHERE "case_id" IS NOT NULL;
ALTER TABLE "moderation"."cases" ADD CONSTRAINT "cases_id_subject_store_key" UNIQUE ("id", "subject_store_id");
ALTER TABLE "moderation"."reports" ADD CONSTRAINT "reports_mark_check" CHECK (mark = ANY (ARRAY['DUPLICATE'::text, 'INSUFFICIENT'::text, 'ABUSIVE'::text])), ADD CONSTRAINT "reports_marked_by_check" CHECK (marked_by_admin_id > 0), ADD CONSTRAINT "reports_marked_together_check" CHECK (num_nonnulls(mark, marked_at, marked_by_admin_id) = ANY (ARRAY[0, 3])), ADD COLUMN "mark" text NULL, ADD COLUMN "marked_at" timestamptz NULL, ADD COLUMN "marked_by_admin_id" bigint NULL, ADD COLUMN "product_name" text NULL, ADD COLUMN "store_name" text NULL;
ALTER TABLE "moderation"."case_inquiries" DROP CONSTRAINT "case_inquiries_case_fkey", ADD CONSTRAINT "case_inquiries_case_fkey" FOREIGN KEY ("case_id", "store_id") REFERENCES "moderation"."cases" ("id", "subject_store_id") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "moderation"."evidence_accesses" DROP CONSTRAINT "evidence_accesses_report_fkey", ADD CONSTRAINT "evidence_accesses_report_fkey" FOREIGN KEY ("report_id", "submission_seq", "position") REFERENCES "moderation"."submission_evidence" ("report_id", "submission_seq", "position") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "moderation"."governance_notes" DROP CONSTRAINT "governance_notes_case_id_fkey", ADD CONSTRAINT "governance_notes_case_id_fkey" FOREIGN KEY ("case_id") REFERENCES "moderation"."cases" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
