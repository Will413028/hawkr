ALTER TABLE "procurement"."buyer_quote_acceptances" ADD COLUMN "shipped_at" timestamptz NULL;
UPDATE "procurement"."rfq_publication_approvals" SET "response_deadline" = ("created_at" AT TIME ZONE 'Asia/Taipei')::date + 30 WHERE "response_deadline" IS NULL;
ALTER TABLE "procurement"."rfq_publication_approvals" ALTER COLUMN "response_deadline" SET NOT NULL;
