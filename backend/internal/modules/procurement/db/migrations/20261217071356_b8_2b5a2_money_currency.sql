ALTER TABLE "procurement"."request_revisions" ADD COLUMN "currency" text NULL;
UPDATE "procurement"."request_revisions" SET "currency" = 'TWD' WHERE "budget_per_unit" IS NOT NULL;
ALTER TABLE "procurement"."request_revisions" ADD CONSTRAINT "request_revisions_currency_check" CHECK (currency = 'TWD'::text), ADD CONSTRAINT "request_revisions_currency_budget_check" CHECK ((currency IS NOT NULL) = (budget_per_unit IS NOT NULL));
ALTER TABLE "procurement"."rfq_publication_approvals" ADD COLUMN "currency" text NOT NULL DEFAULT 'TWD', ADD CONSTRAINT "rfq_publication_approvals_currency_check" CHECK (currency = 'TWD'::text);
ALTER TABLE "procurement"."rfq_publication_approvals" ALTER COLUMN "currency" DROP DEFAULT;
ALTER TABLE "procurement"."seller_response_versions" ADD CONSTRAINT "seller_response_versions_currency_check" CHECK (currency = 'TWD'::text);
ALTER TABLE "procurement"."buyer_quote_acceptances" ADD CONSTRAINT "buyer_quote_acceptances_currency_check" CHECK (currency = 'TWD'::text);
