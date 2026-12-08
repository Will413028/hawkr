DELETE FROM "seller"."evidence_accesses" WHERE report_id IN (SELECT id FROM "seller"."reports" WHERE reporter_buyer_id IS NULL);
DELETE FROM "seller"."report_evidence" WHERE report_id IN (SELECT id FROM "seller"."reports" WHERE reporter_buyer_id IS NULL);
DELETE FROM "seller"."report_supplements" WHERE report_id IN (SELECT id FROM "seller"."reports" WHERE reporter_buyer_id IS NULL);
DELETE FROM "seller"."report_case_moves" WHERE report_id IN (SELECT id FROM "seller"."reports" WHERE reporter_buyer_id IS NULL);
DELETE FROM "seller"."finding_reports" WHERE report_id IN (SELECT id FROM "seller"."reports" WHERE reporter_buyer_id IS NULL);
DELETE FROM "seller"."reports" WHERE reporter_buyer_id IS NULL;
DO $$
BEGIN
  IF to_regclass('river.river_job') IS NOT NULL THEN
    DELETE FROM river.river_job WHERE kind = 'seller.erase_report_contacts';
  END IF;
END
$$;
ALTER TABLE "seller"."report_supplements" DROP CONSTRAINT "report_supplements_matched_by_check", DROP COLUMN "matched_by";
DROP INDEX "seller"."reports_buyer_daily";
DROP INDEX "seller"."reports_contact_cap";
DROP INDEX "seller"."reports_reporter";
ALTER TABLE "seller"."reports" DROP CONSTRAINT "reports_reporter_email_check", DROP CONSTRAINT "reports_reporter_name_check", DROP CONSTRAINT "reports_reporter_phone_check", DROP CONSTRAINT "reports_counts_check", ADD CONSTRAINT "reports_counts_check" CHECK (version >= 1), DROP CONSTRAINT "reports_reporter_check", ADD CONSTRAINT "reports_reporter_check" CHECK (reporter_buyer_id > 0), ALTER COLUMN "reporter_buyer_id" SET NOT NULL, DROP COLUMN "reporter_phone", DROP COLUMN "reporter_email", DROP COLUMN "reporter_name", DROP COLUMN "contact_erased_at", DROP COLUMN "discarded_submissions";
CREATE UNIQUE INDEX "reports_buyer_daily" ON "seller"."reports" ("reporter_buyer_id", "store_id", "category", (((created_at AT TIME ZONE 'Asia/Taipei'::text))::date)) WHERE (outcome IS NULL);
CREATE INDEX "reports_reporter" ON "seller"."reports" ("reporter_buyer_id", "created_at" DESC, "id" DESC);
